package book

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/action-state-group/capsule-cli/cli"
	"github.com/action-state-group/evidencebook"
	"github.com/action-state-group/evidencebook/report"
	"github.com/spf13/cobra"
)

// A case set (evidencebook#1210, docs/design/1210-case-set-result.md): one
// Result over many case books. `book case set seal` bundles each case book
// whole at a fresh checkpoint and seals, in the profile's own book, one
// case_bundle record per case (its payload that bundle) and one case_set
// listing them. An evaluator's Result cites those in-book records, so its
// bundle is an ordinary bundle of the profile's book; `result build` checks
// such a Result with report.CheckCaseSet before it seals it, and `report
// build` states the set on the page.

type caseSetSealResult struct {
	Set       string           `json:"set"`
	Selection string           `json:"selection"`
	Payloads  string           `json:"payloads"`
	Cases     []caseSetSealed  `json:"cases"`
	Reused    bool             `json:"reused"`
	Size      caseSetSizeCheck `json:"size"`
}

type caseSetSealed struct {
	Case    string `json:"case"`
	LogID   string `json:"log_id"`
	Entries uint64 `json:"entries"`
	Record  string `json:"record"`
	Reused  bool   `json:"reused"`
}

// caseSetSizeCheck is the seal's precheck of the Result bundle's size: the
// case bundles as they will sit in it, base64. The bundle verb checks the
// real size when the bundle exists.
type caseSetSizeCheck struct {
	CaseBundles int `json:"case_bundles_bytes"`
	Limit       int `json:"limit_bytes"`
}

func caseSetCommand() *cobra.Command {
	set := &cobra.Command{Use: "set", Short: "One Result over many case books: seal the set an evaluator's Result cites"}
	seal := &cobra.Command{
		Use:   "seal",
		Short: "Bundle every case book (or one person's) whole at a fresh checkpoint and seal the case set a Result over them cites (signs; a repeat over unchanged books seals nothing new)",
		Long: "Seals, in the profile's own book, one case_bundle record per case book, whose payload is an Evidence Bundle of that book at a fresh checkpoint, and one case_set record listing them. " +
			"An evaluator's Result cites each case's case_bundle record (the case it judges) and the case_set; `result build` checks that every case is cited, and `report build --holder-checkpoint-key` states the set on the page. " +
			"--payloads none (the default) carries every record's Capsule and header and withholds the payloads, the conversation text, by digest; the page then says the text is not in the copy. --payloads selected carries the text too. " +
			"--cases person=<id> takes the case books whose source names that person, from this holder's own openings; the set commits the person, never in clear text.",
		Args: cli.NoArgs,
		RunE: func(c *cobra.Command, _ []string) (err error) {
			p, err := cli.Selected(c)
			if err != nil {
				return err
			}
			if !isBook(p) {
				return cli.InputError("book case set seal needs a book profile")
			}
			if p.ReadOnly {
				return cli.ErrReadOnlyCLL
			}
			if err = caseBase(p); err != nil {
				return err
			}
			cases, _ := c.Flags().GetString("cases")
			payloads, _ := c.Flags().GetString("payloads")
			out, _ := c.Flags().GetString("out")
			person, err := caseSelection(cases)
			if err != nil {
				return err
			}
			if payloads != report.CasePayloadsNone && payloads != report.CasePayloadsSelected {
				return cli.InputError(fmt.Sprintf("--payloads is %q or %q", report.CasePayloadsNone, report.CasePayloadsSelected))
			}
			if exists, err := hasCaseShelf(p); err != nil {
				return err
			} else if !exists {
				return noCaseBookError(caseProfile(p, passLogID(p)))
			}
			holderKey, err := holderCheckpointKey(p)
			if err != nil {
				return err
			}
			// The profile's own book takes the record; the case shelf's
			// books each take a checkpoint. The profile's store is locked
			// first, then the shelf, with one artifact store between them.
			profile, err := openBook(c.Context(), p, false)
			if err != nil {
				return err
			}
			defer func() { err = errors.Join(err, profile.release()) }()
			shelf, err := openBookWith(c.Context(), caseProfile(p, passLogID(p)), false, profile.originals)
			if err != nil {
				return err
			}
			defer func() { err = errors.Join(err, shelf.release()) }()
			result, err := sealCaseSet(c.Context(), profile, shelf, p.LogID, holderKey, person, payloads)
			if err != nil {
				return err
			}
			if out != "" {
				encoded, err := json.MarshalIndent(result, "", "  ")
				if err != nil {
					return err
				}
				if err = writeOutput("--out", out, append(encoded, '\n')); err != nil {
					return errors.Join(err, cli.Output(c, result))
				}
			}
			return cli.Output(c, result)
		},
	}
	seal.Flags().String("cases", report.CaseSetSelectionAll, "Which case books: all, or person=<id> (the case books whose source names that person)")
	seal.Flags().String("payloads", report.CasePayloadsNone, "none: every record's Capsule and header, payloads withheld by digest; selected: the payloads (the conversation text) too")
	seal.Flags().String("out", "", "Also write what was sealed (the set and each case's record id) to this file, for the evaluator")
	set.AddCommand(seal)
	return set
}

// caseSelection reads --cases: "all", or "person=<id>" (the person returned).
func caseSelection(cases string) (person string, err error) {
	if cases == report.CaseSetSelectionAll {
		return "", nil
	}
	if id, ok := strings.CutPrefix(cases, "person="); ok && id != "" {
		return id, nil
	}
	return "", cli.InputError(fmt.Sprintf("--cases is %q or person=<id>; got %q", report.CaseSetSelectionAll, cases))
}

// holderCheckpointKey is the key id the profile's checkpoints are signed
// under, which every case book's checkpoints share.
func holderCheckpointKey(p cli.Profile) (string, error) {
	key, err := cli.PrivateKey(p.Checkpoint.Signing)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(key.Public().(ed25519.PublicKey)), nil
}

func sealCaseSet(ctx context.Context, profile, shelf openedBook, base, holderKey, person, payloads string) (caseSetSealResult, error) {
	entries, err := listCases(ctx, shelf, base, person)
	if err != nil {
		return caseSetSealResult{}, err
	}
	if len(entries) == 0 {
		if person != "" {
			return caseSetSealResult{}, cli.InputError("no case book's source names that person (`book case list --person` lists them)")
		}
		return caseSetSealResult{}, cli.InputError("this profile's case shelf holds no case book yet: `book backfill run --case-books` places them")
	}
	slices.SortFunc(entries, func(a, b caseEntry) int { return strings.Compare(a.LogID, b.LogID) })
	selection := report.CaseSetSelection{Kind: report.CaseSetSelectionAll}
	if person != "" {
		selection.Kind = report.CaseSetSelectionPerson
	}
	result := caseSetSealResult{Selection: selection.Kind, Payloads: payloads, Cases: []caseSetSealed{}, Size: caseSetSizeCheck{Limit: evidencebook.MaxReplyBytes}}
	type prepared struct {
		statement report.CaseBundleStatement
		raw       []byte
		existing  string
	}
	var all []prepared
	held, err := heldCaseBundles(ctx, profile.book)
	if err != nil {
		return caseSetSealResult{}, err
	}
	for _, e := range entries {
		book, err := shelf.caseBook(ctx, e.LogID)
		if err != nil {
			return caseSetSealResult{}, err
		}
		statement, raw, err := bundleCaseBook(ctx, book, e, payloads)
		if err != nil {
			return caseSetSealResult{}, fmt.Errorf("case %s: %w", e.Case, err)
		}
		if _, findings := report.CheckCaseBundle(statement, raw, holderKey); len(findings) > 0 {
			return caseSetSealResult{}, cli.InputError("case " + e.Case + " cannot be sealed into a set: " + strings.Join(findings, "; "))
		}
		all = append(all, prepared{statement: statement, raw: raw, existing: held[caseBundleKey(statement)]})
		result.Size.CaseBundles += (len(raw) + 2) / 3 * 4
	}
	if result.Size.CaseBundles > result.Size.Limit {
		return caseSetSealResult{}, cli.InputError(fmt.Sprintf("the case bundles alone would be %d bytes inside the Result's bundle, over the %d every reader verifies: nothing was sealed; narrow the set with --cases person=<id>%s",
			result.Size.CaseBundles, result.Size.Limit, map[bool]string{true: ", or carry headers only with --payloads none", false: ""}[payloads == report.CasePayloadsSelected]))
	}
	statement := report.CaseSetStatement{RecordVersion: report.CaseSetVersion, Base: base, Selection: selection}
	var links []evidencebook.Link
	for _, item := range all {
		record := item.existing
		if record == "" {
			body, err := json.Marshal(item.statement)
			if err != nil {
				return caseSetSealResult{}, err
			}
			sealed, err := profile.book.Append(ctx, evidencebook.Entry{RecordType: report.RecordTypeCaseBundle, EpistemicType: evidencebook.ObservedEvent, Links: []evidencebook.Link{}, Statement: body, Payloads: [][]byte{item.raw}})
			if err != nil {
				return caseSetSealResult{}, bookError(err)
			}
			record = sealed.RecordID
		}
		statement.Cases = append(statement.Cases, report.CaseSetEntry{Case: item.statement.Case, LogID: item.statement.LogID, Entries: item.statement.Entries, Root: item.statement.Root, Record: record})
		links = append(links, evidencebook.Link{Type: evidencebook.Cites, Target: record})
		result.Cases = append(result.Cases, caseSetSealed{Case: item.statement.Case, LogID: item.statement.LogID, Entries: item.statement.Entries, Record: record, Reused: item.existing != ""})
	}
	body, err := json.Marshal(statement)
	if err != nil {
		return caseSetSealResult{}, err
	}
	if prior, ok, err := heldCaseSet(ctx, profile.book, body, person); err != nil {
		return caseSetSealResult{}, err
	} else if ok {
		result.Set, result.Reused = prior, true
		return result, nil
	}
	entry := evidencebook.Entry{RecordType: report.RecordTypeCaseSet, EpistemicType: evidencebook.ObservedEvent, Links: links, Statement: body}
	if person != "" {
		entry.Fields = map[string]string{report.PersonField: person}
	}
	sealed, err := profile.book.Append(ctx, entry)
	if err != nil {
		return caseSetSealResult{}, bookError(err)
	}
	result.Set = sealed.RecordID
	return result, nil
}

// bundleCaseBook bundles a case book whole (seq 1 to a fresh checkpoint),
// rooted at its subject_root, and returns its case_bundle statement and the
// bundle's bytes. The bundle records no disclosure in the case book: the
// case_bundle record in the profile's book is that record.
func bundleCaseBook(ctx context.Context, book *evidencebook.Book, e caseEntry, payloads string) (report.CaseBundleStatement, []byte, error) {
	// The latest checkpoint is reused when it covers every record, so a
	// repeat over an unchanged book bundles the same tree (a new checkpoint
	// can write index records and grow the book).
	cp, err := latestCoveringCheckpoint(ctx, book)
	if err != nil {
		return report.CaseBundleStatement{}, nil, bookError(err)
	}
	records, err := book.Query(ctx, evidencebook.Filter{})
	if err != nil {
		return report.CaseBundleStatement{}, nil, err
	}
	req := evidencebook.BundleRequest{At: &cp, DisclosureRecordedElsewhere: true, Payloads: evidencebook.PayloadsSelected, WithholdPayloads: payloads == report.CasePayloadsNone}
	for _, r := range records {
		if r.Seq > cp.Entries {
			continue
		}
		if r.Seq == 1 {
			req.Root = r.RecordID
		}
		req.Include = append(req.Include, r.RecordID)
	}
	if req.Root == "" {
		return report.CaseBundleStatement{}, nil, fmt.Errorf("%w: the case book holds no root", evidencebook.ErrInvalid)
	}
	built, err := book.Bundle(ctx, req)
	if err != nil {
		return report.CaseBundleStatement{}, nil, bookError(err)
	}
	verified, err := evidencebook.VerifyBundle(built.JSON)
	if err != nil {
		return report.CaseBundleStatement{}, nil, err
	}
	return report.CaseBundleStatement{RecordVersion: report.CaseBundleVersion, Case: e.Case, LogID: e.LogID, Entries: cp.Entries, Root: cp.Root, Payloads: payloads, BundleDigest: verified.Digest}, built.JSON, nil
}

// caseBundleKey is what makes two case_bundle records the same: the tree
// and the payloads mode. A bundle of the other mode is never reused.
func caseBundleKey(st report.CaseBundleStatement) string {
	return fmt.Sprintf("%s\x00%d\x00%s\x00%s", st.LogID, st.Entries, st.Root, st.Payloads)
}

// heldCaseBundles is every case_bundle record the profile's book holds, by
// caseBundleKey.
func heldCaseBundles(ctx context.Context, book *evidencebook.Book) (map[string]string, error) {
	records, err := book.Query(ctx, evidencebook.Filter{RecordType: report.RecordTypeCaseBundle})
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(records))
	for _, r := range records {
		var st report.CaseBundleStatement
		if json.Unmarshal(r.Header.Statement, &st) == nil {
			out[caseBundleKey(st)] = r.RecordID
		}
	}
	return out, nil
}

// heldCaseSet finds a case_set the book already holds with this statement
// (and, for a person's set, a person whose opening is person).
func heldCaseSet(ctx context.Context, book *evidencebook.Book, statement []byte, person string) (string, bool, error) {
	records, err := book.Query(ctx, evidencebook.Filter{RecordType: report.RecordTypeCaseSet})
	if err != nil {
		return "", false, err
	}
	want, err := canonicalJSON(statement)
	if err != nil {
		return "", false, err
	}
	for _, r := range records {
		held, err := canonicalJSON(r.Header.Statement)
		if err != nil || string(held) != string(want) {
			continue
		}
		if person == "" {
			return r.RecordID, true, nil
		}
		if opening, err := book.Opening(ctx, r.RecordID, report.PersonField); err == nil && opening.Text == person {
			return r.RecordID, true, nil
		}
	}
	return "", false, nil
}

// canonicalJSON is raw re-encoded with sorted members, so two encodings of
// one statement compare equal.
func canonicalJSON(raw []byte) ([]byte, error) {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, err
	}
	return json.Marshal(v)
}

// refuseCaseBookCitations refuses a Result that cites a record of a case
// book directly: it is not in the profile's book, and a Result over case
// books cites each case through its case_bundle record, so the page resolves
// every citation in the one bundle. The hint names what to cite.
func refuseCaseBookCitations(ctx context.Context, p cli.Profile, book *evidencebook.Book, doc resultDocument) error {
	if exists, err := hasCaseShelf(p); err != nil || !exists {
		return err
	}
	var missing []string
	for _, claim := range doc.claims {
		for _, digest := range append(append([]string(nil), claim.Evidence...), claim.CarrierEvidence...) {
			if _, ok, err := resolveRecord(ctx, book, digest); err == nil && !ok && !slices.Contains(missing, digest) {
				missing = append(missing, digest)
			}
		}
	}
	if len(missing) == 0 {
		return nil
	}
	shelf, err := openBookForReading(ctx, caseProfile(p, passLogID(p)))
	if err != nil {
		return err
	}
	held, err := shelf.caseShelf.Records(ctx)
	err = errors.Join(err, shelf.release())
	if err != nil {
		return err
	}
	bundles, err := heldCaseBundlesByLog(ctx, book)
	if err != nil {
		return err
	}
	for _, r := range held.Records {
		if !slices.Contains(missing, r.RecordID) {
			continue
		}
		caseID, ok := caseIDOf(p.LogID, r.BookID)
		if !ok {
			continue
		}
		hint := "run `book case set seal`, then cite the case_bundle record it prints for case " + caseID
		if id, ok := bundles[r.BookID]; ok {
			hint = "cite case " + caseID + "'s case_bundle record " + id + " (and the case_set that lists it)"
		}
		return cli.Hint(cli.ErrInput, fmt.Sprintf("the Result cites %s, a record of case book %s, not of this profile's book: a Result over case books cites each case through its case_bundle record, so its one bundle carries every citation; %s", r.RecordID, r.BookID, hint))
	}
	return nil
}

// heldCaseBundlesByLog is the newest case_bundle record of each case book
// the profile's book holds.
func heldCaseBundlesByLog(ctx context.Context, book *evidencebook.Book) (map[string]string, error) {
	records, err := book.Query(ctx, evidencebook.Filter{RecordType: report.RecordTypeCaseBundle})
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(records))
	for _, r := range records {
		var st report.CaseBundleStatement
		if json.Unmarshal(r.Header.Statement, &st) == nil {
			out[st.LogID] = r.RecordID
		}
	}
	return out, nil
}

// checkCaseSetResult runs report.CheckCaseSet over a Result that cites a
// case_set or case_bundle record of the profile's book, with the records
// the book holds: exactly one set, every listed case cited and carried
// whole under the holder's key, nothing cited outside the set, and the
// coverage_report's backfill-only reading backed by the records. A Result
// citing neither passes untouched.
func checkCaseSetResult(ctx context.Context, book *evidencebook.Book, holderKey string, result []byte, links []evidencebook.Link) error {
	in := report.CaseSetInput{Result: result, Sets: map[string]report.CaseSetRecord{}, Bundles: map[string]report.CaseBundleRecord{}}
	types := map[string]string{}
	var sets []evidencebook.Record
	for _, link := range links {
		record, err := book.Get(ctx, link.Target)
		if err != nil {
			continue
		}
		types[record.RecordID] = record.Header.RecordType
		switch record.Header.RecordType {
		case report.RecordTypeCaseSet:
			sets = append(sets, record)
		case report.RecordTypeCaseBundle:
			if err := addCaseBundle(ctx, book, record, in.Bundles); err != nil {
				return err
			}
		}
	}
	if !report.CitesCaseRecords(result, types) {
		return nil
	}
	for _, set := range sets {
		in.Sets[set.RecordID] = report.CaseSetRecord{Statement: set.Header.Statement, FieldCommitments: set.Header.FieldCommitments}
		for _, target := range set.Header.LinksTo(evidencebook.Cites) {
			if _, done := in.Bundles[target]; done {
				continue
			}
			if record, err := book.Get(ctx, target); err == nil && record.Header.RecordType == report.RecordTypeCaseBundle {
				if err := addCaseBundle(ctx, book, record, in.Bundles); err != nil {
					return err
				}
			}
		}
	}
	coverage, err := report.CheckCaseSet(in, holderKey)
	if err != nil {
		return cli.Hint(cli.ErrInput, "the Result over case books cannot be checked: "+err.Error())
	}
	if len(coverage.Findings) > 0 {
		return cli.Hint(cli.ErrInput, "the Result over case books does not cover its case set, so nothing was sealed: "+strings.Join(coverage.Findings, "; "))
	}
	return nil
}

// addCaseBundle adds a case_bundle record and its bundle bytes.
func addCaseBundle(ctx context.Context, book *evidencebook.Book, record evidencebook.Record, into map[string]report.CaseBundleRecord) error {
	entry := report.CaseBundleRecord{RecordID: record.RecordID, Statement: record.Header.Statement}
	if len(record.Header.PayloadCommitments) == 1 {
		payload, err := book.ResolvePayload(ctx, record.RecordID, record.Header.PayloadCommitments[0])
		if err != nil {
			return fmt.Errorf("case_bundle %s: its bundle: %w", record.RecordID, err)
		}
		entry.Payload = payload
	}
	into[record.RecordID] = entry
	return nil
}

// citesCaseSet reports whether the record is a Result citing a case_set.
func citesCaseSet(ctx context.Context, book *evidencebook.Book, root string) bool {
	record, err := book.Get(ctx, root)
	if err != nil || record.Header.RecordType != resultRecordType {
		return false
	}
	for _, target := range record.Header.LinksTo(evidencebook.Cites) {
		if cited, err := book.Get(ctx, target); err == nil && cited.Header.RecordType == report.RecordTypeCaseSet {
			return true
		}
	}
	return false
}

// caseSetView is report build's View.CaseSet for a bundle whose Result
// cites a case set (nil otherwise): the holder's key is required, and a
// diagnostic page, a permalink and a witness directory do not apply.
func caseSetView(bundle []byte, holderKey, witnessDirectory string, diagnostic, permalink bool) (*report.CaseSet, error) {
	verified, err := evidencebook.VerifyBundle(bundle)
	if err != nil {
		// report.Build refuses it with the page gate's own reason.
		return nil, nil
	}
	types := map[string]string{}
	var result []byte
	for _, r := range verified.Records {
		if r.Header == nil || !r.HeaderVerified {
			continue
		}
		types[r.RecordID] = r.Header.RecordType
		if r.Header.RecordType == resultRecordType {
			result = r.Header.Statement
		}
	}
	if result == nil || !report.CitesCaseRecords(result, types) {
		return nil, nil
	}
	switch {
	case diagnostic:
		return nil, cli.InputError("--diagnostic does not apply to a report over case books whose bundle verifies")
	case permalink:
		return nil, cli.InputError("--permalink cannot be used with a report over case books: the permalink carries the bundle alone, and the viewer would state no case")
	case witnessDirectory != "":
		return nil, cli.InputError("--witness-directory applies to a report over a holder's windows, not over case books")
	case holderKey == "":
		return nil, cli.InputError("this is a report over case books: --holder-checkpoint-key is required, the holder's key obtained independently of the bundle")
	}
	return &report.CaseSet{HolderCheckpointKey: holderKey}, nil
}

// latestCoveringCheckpoint is the book's latest checkpoint when it covers
// every record, else a new one.
func latestCoveringCheckpoint(ctx context.Context, book *evidencebook.Book) (evidencebook.Checkpoint, error) {
	checkpoints, err := book.Checkpoints(ctx)
	if err != nil {
		return evidencebook.Checkpoint{}, err
	}
	if n := len(checkpoints); n > 0 && checkpoints[n-1].Entries == book.Size() {
		return checkpoints[n-1], nil
	}
	return book.Checkpoint(ctx)
}

// caseSetCoverageResult is what `report coverage` prints of a case set.
type caseSetCoverageResult struct {
	Covered      bool     `json:"covered"`
	Selection    string   `json:"selection"`
	Cases        []string `json:"cases"`
	BackfillOnly bool     `json:"backfill_only"`
	TextWithheld bool     `json:"text_withheld"`
	Findings     []string `json:"findings"`
	Limits       []string `json:"limits,omitempty"`
}

func caseSetCoverageOutput(c *cobra.Command, bundle []byte, holderKey string) error {
	coverage, err := report.VerifyCaseSet(bundle, report.CaseSetOptions{CheckpointKey: holderKey})
	if err != nil {
		return cli.Hint(cli.ErrInput, "the report over case books cannot be checked: "+err.Error())
	}
	printed := caseSetCoverageResult{Covered: len(coverage.Findings) == 0, Selection: coverage.Selection, Cases: []string{}, BackfillOnly: coverage.BackfillOnly, TextWithheld: coverage.TextWithheld, Findings: coverage.Findings}
	for _, line := range coverage.Cases {
		printed.Cases = append(printed.Cases, line.Line)
	}
	if !printed.Covered {
		return errors.Join(cli.InputError("the report does not cover its case set: "+strings.Join(coverage.Findings, "; ")), cli.Output(c, printed))
	}
	printed.Limits = []string{coverage.Limit}
	return cli.Output(c, printed)
}
