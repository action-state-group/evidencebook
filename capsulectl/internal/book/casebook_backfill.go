package book

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/action-state-group/capsule-cli/cli"
	"github.com/action-state-group/evidencebook"
	"github.com/spf13/cobra"
)

// `backfill run --case-books` (evidencebook#1209, docs/design/1209-case-books.md
// §3): each source case is its own book on the case shelf, with its own
// import record (its rows' Tier A, its window and the gaps declared for its
// sources) and its own Tier B Capsules. The pass's source-wide import record,
// whose Tier A holds every row of every case, goes to the shelf's pass book:
// it carries the watermark across cases, so a late row or a horizon gap is
// seen whichever case it belongs to. Every record is plain backfill-import/v0.
//
// Order, all under the case shelf's one writer lock: for each case its root
// (the first time), its Tier B Capsules and its import record; the pass
// record last. The watermark moves only with the pass record, so a pass
// interrupted before it is read again in full by the next: rows a case book
// already pins are re-read there, not digested twice, and a case with
// nothing new keeps its earlier import record.

// caseImport is one case's part of a case-books pass.
type caseImport struct {
	Case  string `json:"case"`
	LogID string `json:"log_id"`
	// ImportRecordID is the case's import record for this pass, or its
	// latest one when the pass found nothing new for it (Written false).
	ImportRecordID string `json:"import_record_id"`
	Written        bool   `json:"written"`
	Summary        string `json:"summary"`
	// Person says whether the source names the person the case is about;
	// the id itself is committed on the case's root, never printed here.
	PersonNamed bool `json:"person_named"`
	backfillImport
}

type caseBackfillResult struct {
	Summary        string       `json:"summary"`
	ImportRecordID string       `json:"import_record_id"`
	PassLogID      string       `json:"pass_log_id"`
	Cases          []caseImport `json:"cases"`
	backfillImport
}

// partial reports whether the pass, or any case's part, declares a gap, a
// refused row or an anomaly.
func (r caseBackfillResult) partial() bool {
	if len(r.Gaps) > 0 || len(r.Refused) > 0 || len(r.Anomalies) > 0 {
		return true
	}
	for _, c := range r.Cases {
		if len(c.Gaps) > 0 || len(c.Refused) > 0 || len(c.Anomalies) > 0 {
			return true
		}
	}
	return false
}

// ensureCaseShelf creates the profile's case shelf file when it has none. It
// writes no record and needs no signing key.
func ensureCaseShelf(ctx context.Context, p cli.Profile) error {
	if exists, err := hasCaseShelf(p); err != nil || exists {
		return err
	}
	signer, key, err := scratchSigner()
	if err != nil {
		return err
	}
	opened, err := openCaseShelfBook(ctx, caseProfile(p, passLogID(p)), signer, key, noOriginals{profile: p.Name}, true, true)
	if err != nil {
		return err
	}
	return opened.release()
}

func runCaseBackfillCommand(c *cobra.Command, src backfillSource, opt backfillOptions) (err error) {
	p, err := cli.Selected(c)
	if err != nil {
		return err
	}
	if p.Type != "jsonl" || !isBook(p) {
		return cli.InputError("backfill --case-books needs a book profile: its case books live on the profile's case shelf")
	}
	if err = caseBase(p); err != nil {
		return err
	}
	for _, caseID := range src.caseOrder {
		if _, err = caseLogID(p, caseID); err != nil {
			return err
		}
	}
	if err = ensureCaseShelf(c.Context(), p); err != nil {
		return err
	}
	t, err := openBackfillTargetFor(c, caseProfile(p, passLogID(p)), cli.UsePublication)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, t.Close()) }()
	result, err := runCaseBackfill(c.Context(), t, p, src, opt)
	if err != nil {
		return err
	}
	if err = cli.Output(c, result); err != nil {
		return err
	}
	if result.partial() {
		// Exit 3: every record is committed, and one declares a gap, a
		// refused row or an anomaly.
		return cli.ErrPartial
	}
	return nil
}

// caseOwners is, for every row a case book's import record digested, the
// case it belongs to, read from the case books' own import records.
func caseOwners(ctx context.Context, shelf *evidencebook.Shelf, base string) (map[string]string, error) {
	held, err := shelf.Records(ctx)
	if err != nil {
		return nil, err
	}
	owners := map[string]string{}
	for _, r := range held.Records {
		caseID, ok := caseIDOf(base, r.BookID)
		if !ok || r.Header.RecordType != recordTypeBackfillImport {
			continue
		}
		var st backfillImport
		if err = json.Unmarshal(r.Header.Statement, &st); err != nil {
			return nil, fmt.Errorf("backfill import record %s: %w", r.RecordID, err)
		}
		for _, e := range st.TierA {
			owners[backfillKey(e.Source, e.ID)] = caseID
		}
	}
	return owners, nil
}

// runCaseBackfill commits one case-books pass. t is open on the pass book;
// base is the profile itself.
func runCaseBackfill(ctx context.Context, t *cli.Target, base cli.Profile, src backfillSource, opt backfillOptions) (caseBackfillResult, error) {
	opened := bookOf(t).opened
	importedAt := opt.now.UTC().Truncate(time.Second)
	owners, err := caseOwners(ctx, opened.caseShelf, base.LogID)
	if err != nil {
		return caseBackfillResult{}, err
	}
	// A row belongs to the first case that digested it, for good.
	var kept []backfillSourceRecord
	var moved []backfillRefused
	for _, r := range src.rows {
		if owner, ok := owners[backfillKey(r.Source, r.ID)]; ok && owner != r.Case {
			digest, err := r.sourceDigest()
			if err != nil {
				return caseBackfillResult{}, err
			}
			moved = append(moved, backfillRefused{Source: r.Source, ID: r.ID, Digest: digest,
				Reason: fmt.Sprintf("this row belongs to case %s, whose book digested it first; it is not placed in case %s", owner, r.Case)})
			continue
		}
		kept = append(kept, r)
	}

	passImports, err := backfillImports(ctx, opened.book)
	if err != nil {
		return caseBackfillResult{}, err
	}
	pass, _, err := planBackfill(loadBackfillState(passImports), len(passImports), kept, src.gaps, src.horizons, opt, importedAt)
	if err != nil {
		return caseBackfillResult{}, err
	}
	pass.Refused = append(pass.Refused, moved...)

	result := caseBackfillResult{PassLogID: passLogID(base), Cases: []caseImport{}}
	for _, caseID := range src.caseOrder {
		part, err := importCase(ctx, t, base, src, caseID, kept, opt, importedAt)
		if err != nil {
			return caseBackfillResult{}, fmt.Errorf("case %s: %w", caseID, err)
		}
		pass.Notes = append(pass.Notes, fmt.Sprintf("case %s: book %s, import record %s", caseID, part.LogID, part.ImportRecordID))
		result.Cases = append(result.Cases, part)
	}
	committed, err := appendBackfillImport(ctx, opened.book, pass)
	if err != nil {
		return caseBackfillResult{}, err
	}
	result.ImportRecordID, result.backfillImport = committed.ImportRecordID, committed.backfillImport
	written := 0
	for _, c := range result.Cases {
		if c.Written {
			written++
		}
	}
	result.Summary = fmt.Sprintf("%d cases, %d with a new import record in their own book. Pass: %s", len(result.Cases), written, committed.Summary)
	return result, nil
}

// importCase places one case's book (its root, the first time), seals its
// Tier B Capsules and its import record.
func importCase(ctx context.Context, t *cli.Target, base cli.Profile, src backfillSource, caseID string, rows []backfillSourceRecord, opt backfillOptions, importedAt time.Time) (caseImport, error) {
	opened := bookOf(t).opened
	logID, err := caseLogID(base, caseID)
	if err != nil {
		return caseImport{}, err
	}
	book, err := opened.caseBook(ctx, logID)
	if err != nil {
		return caseImport{}, err
	}
	declared := src.cases[caseID]
	if err = placeCase(ctx, book, caseID, declared); err != nil {
		return caseImport{}, err
	}
	var caseRows []backfillSourceRecord
	sources := map[string]bool{}
	for _, r := range rows {
		if r.Case == caseID {
			caseRows = append(caseRows, r)
			sources[r.Source] = true
		}
	}
	var gaps []backfillSourceRecord
	for _, g := range src.gaps {
		if sources[g.Source] {
			gaps = append(gaps, g)
		}
	}
	imports, err := backfillImports(ctx, book)
	if err != nil {
		return caseImport{}, err
	}
	st, candidates, err := planBackfill(loadBackfillState(imports), len(imports), caseRows, gaps, nil, opt, importedAt)
	if err != nil {
		return caseImport{}, err
	}
	if declared.Person != "" {
		st.Notes = append(st.Notes, "the source names the person this case is about: the case book's first record commits the id (field "+caseCounterpartyField+"), whose opening only the holder keeps")
	} else {
		st.Notes = append(st.Notes, "the source names no person for this case: "+declared.NoPerson)
	}
	if err = retainBackfill(ctx, t, book, candidates, &st, opt, importedAt); err != nil {
		return caseImport{}, err
	}
	part := caseImport{Case: caseID, LogID: logID, PersonNamed: declared.Person != ""}
	if len(imports) > 0 && len(st.TierA) == 0 && len(st.Retained) == 0 && len(st.Refused) == 0 && len(st.Anomalies) == 0 && len(st.Gaps) == 0 {
		// Nothing new for this case (a pass read again after an
		// interruption, or one that found no row of it): its latest import
		// record stands.
		records, err := book.Query(ctx, evidencebook.Filter{RecordType: recordTypeBackfillImport})
		if err != nil {
			return caseImport{}, err
		}
		latest := imports[len(imports)-1]
		part.ImportRecordID, part.backfillImport = records[len(records)-1].RecordID, latest
		part.Summary = "nothing new for this case: its latest import record stands"
		return part, nil
	}
	committed, err := appendBackfillImport(ctx, book, st)
	if err != nil {
		return caseImport{}, err
	}
	part.ImportRecordID, part.Written, part.Summary, part.backfillImport = committed.ImportRecordID, true, committed.Summary, committed.backfillImport
	return part, nil
}

// placeCase seals a new case book's root, or checks an existing one against
// the case line: the same case, and the same person, or none.
func placeCase(ctx context.Context, book *evidencebook.Book, caseID string, declared backfillSourceRecord) error {
	if book.Size() == 0 {
		entry := evidencebook.Entry{}
		if declared.Person != "" {
			entry.Fields = map[string]string{caseCounterpartyField: declared.Person}
		}
		_, err := book.SealSubjectRoot(ctx, evidencebook.SubjectRootStatement{SubjectKind: caseSubjectKind, SubjectID: caseID, Membership: evidencebook.MembershipLog}, entry)
		return bookError(err)
	}
	first, err := book.Query(ctx, evidencebook.Filter{FromSeq: 1, ToSeq: 1})
	if err != nil {
		return err
	}
	var root evidencebook.SubjectRootStatement
	if len(first) != 1 || first[0].Header.RecordType != evidencebook.RecordTypeSubjectRoot || json.Unmarshal(first[0].Header.Statement, &root) != nil ||
		root.SubjectKind != caseSubjectKind || root.SubjectID != caseID {
		return cli.InputError(fmt.Sprintf("the case book of %s does not begin with its root", caseID))
	}
	_, committed := first[0].Header.FieldCommitments[caseCounterpartyField]
	switch {
	case declared.Person == "" && committed:
		return cli.InputError("the source now names no person for this case, but its book commits one: a case's person is fixed once written")
	case declared.Person != "" && !committed:
		return cli.InputError("the source now names a person for this case, but its book was placed naming none: a case's person is fixed once written")
	case declared.Person != "":
		opening, err := book.Opening(ctx, first[0].RecordID, caseCounterpartyField)
		var unavailable *evidencebook.UnavailableError
		if errors.As(err, &unavailable) {
			return cli.InputError("this case's person was purged from the holder's store, so the source's person cannot be checked against it: the case takes no further rows")
		}
		if err != nil {
			return err
		}
		if opening.Text != declared.Person {
			return cli.InputError("the source names another person for this case than its book commits: a case's person is fixed once written")
		}
	}
	return nil
}
