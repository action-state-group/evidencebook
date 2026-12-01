// SPDX-License-Identifier: Apache-2.0

package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	htmlstd "html"
	"io"
	"math"
	"sort"
	"strings"

	"github.com/action-state-group/agent-action-capsule/go/evidenceresult"
	"github.com/action-state-group/checkpointed-local-log/go/mmr"
	"github.com/action-state-group/evidencebook"
)

// A report over a set of case books (evidencebook#1210,
// docs/design/1210-case-set-result.md): #689's report over windows with the
// case books of a shelf for the windows. The holder's own book holds one
// case_bundle record per case, whose payload is an Evidence Bundle v2 of
// that case book at a checkpoint, and one case_set record listing them; the
// Result cites those in-book records, so its bundle stays an ordinary
// one-book bundle whose every citation the page resolves. VerifyCaseSet
// checks from that bundle alone that every listed case is carried whole at
// the tree the set lists, under the holder's key, and cited, and names every
// gap.

// Record types and statement versions of a case set.
const (
	RecordTypeCaseBundle = "case_bundle"
	CaseBundleVersion    = "case_bundle/v1"
	RecordTypeCaseSet    = "case_set"
	CaseSetVersion       = "case_set/v1"
)

// The payloads a case bundle carries: CasePayloadsNone carries every
// record's Capsule and header and withholds every payload with its digest;
// CasePayloadsSelected carries every payload too, none missing.
const (
	CasePayloadsNone     = "none"
	CasePayloadsSelected = "selected"
)

// A case book (evidencebook#1209) is rooted at a subject_root of kind case;
// the person it is about is that root's salted field commitment
// PersonField, opening held by the holder, absent when the source names no
// person. A person's case set commits its person the same way.
const (
	PersonField     = "counterparty_ref"
	caseSubjectKind = "case"
	caseLogInfix    = "/case/"
)

// The record types a book publishes an action as (capsulectl's booklog.go,
// capsuleIDOf): an own_capsule is the published Capsule itself, a
// published_capsule wraps one sealed elsewhere. Every other record of a case
// book is the book's bookkeeping.
const (
	recordTypeOwnCapsule       = "own_capsule"
	recordTypePublishedCapsule = "published_capsule"
	recordTypeBackfilledEntry  = "backfilled_entry"
	provenanceBackfilled       = "backfilled"
)

// CaseSetLimit is what no report over a case set shows, stated once per
// report beside its case lines (as evidencebook.ReportLimit is for windows).
const CaseSetLimit = "Each case is the holder's signed snapshot of its book at the tree listed: it does not show that the holder never signed another tree for the same case, nor that this is the case's latest state. The records' field values are the holder's word. The set lists the case books the shelf held when it was sealed; no proof shows that none was left out."

// CaseBundleStatement is the statement of a case_bundle record.
// BundleDigest is the case bundle's own digest (evidencebook.VerifyBundle's
// Digest); the record's payload commitment is the SHA-256 of the bytes held,
// a different digest, as a held_bundle keeps them apart.
type CaseBundleStatement struct {
	RecordVersion string `json:"record_version"`
	Case          string `json:"case"`
	LogID         string `json:"log_id"`
	Entries       uint64 `json:"entries"`
	Root          string `json:"root"`
	Payloads      string `json:"payloads"`
	BundleDigest  string `json:"bundle_digest"`
}

// CaseSetEntry is one case of a set: the placed shape of window_close/v2
// ({log_id, entries, root}) with the case id and its case_bundle record.
type CaseSetEntry struct {
	Case    string `json:"case"`
	LogID   string `json:"log_id"`
	Entries uint64 `json:"entries"`
	Root    string `json:"root"`
	Record  string `json:"record"`
}

// CaseSetStatement is the statement of a case_set record; Cases are sorted
// by log id.
type CaseSetStatement struct {
	RecordVersion string           `json:"record_version"`
	Base          string           `json:"base"`
	Selection     CaseSetSelection `json:"selection"`
	Cases         []CaseSetEntry   `json:"cases"`
}

// CaseSetSelection is which case books of the shelf a set holds: every one
// (all), or one person's (person). A person's set never carries the
// person's id in clear text (Sherlock2 on evidencebook#1210): the case_set
// record commits it as its own PersonField, and a case's commitment uses a
// fresh nonce, so their equality is checked by the holder with its openings
// when the set is sealed and is the holder's word to anyone else. It is an
// object so a later kind needs no new version.
type CaseSetSelection struct {
	Kind string `json:"kind"`
}

// The selection kinds.
const (
	CaseSetSelectionAll    = "all"
	CaseSetSelectionPerson = "person"
)

// CaseLogID is the log id of case caseID's book under the profile's base log id.
func CaseLogID(base, caseID string) string { return base + caseLogInfix + caseID }

// CaseLine is what a set's check read of one case.
type CaseLine struct {
	Case    string `json:"case"`
	LogID   string `json:"log_id"`
	Entries uint64 `json:"entries"`
	// Person says the case's root commits the person it is about.
	Person bool `json:"person"`
	// Payloads is the case bundle's payloads mode: under CasePayloadsNone
	// the conversation text the case was judged on is not in the copy.
	Payloads string `json:"payloads"`
	// Capsules is how many published Capsules the case holds (its
	// bookkeeping aside), and BackfillOnly whether every one was imported.
	Capsules     int    `json:"capsules"`
	BackfillOnly bool   `json:"backfill_only"`
	Line         string `json:"line"`
}

// CaseSetCoverage is what a case set's check found. A set passes only when
// Findings is empty.
type CaseSetCoverage struct {
	Selection string     `json:"selection"`
	Cases     []CaseLine `json:"cases"`
	// TextWithheld is true when any case's payloads are withheld: the page
	// must then say the conversation text is not in this copy (Sherlock2
	// on evidencebook#1210, rule R13).
	TextWithheld bool `json:"text_withheld"`
	// BackfillOnly is true when every case is (and there is at least one).
	BackfillOnly bool     `json:"backfill_only"`
	Findings     []string `json:"findings"`
	Limit        string   `json:"limit"`
}

// CaseSetOptions is what a verifier of a case set brings: the holder's
// checkpoint key id, obtained independently of the bundle (a key read from
// it would let whoever built it stand in for the holder).
type CaseSetOptions struct {
	CheckpointKey string
}

// CaseBundleRecord is a case_bundle record as a checker reads it: its id,
// its statement and the bytes of its payload, nil when not carried.
type CaseBundleRecord struct {
	RecordID  string
	Statement []byte
	Payload   []byte
}

// CaseSetRecord is a case_set record as a checker reads it: its statement
// and its field commitments.
type CaseSetRecord struct {
	Statement        []byte
	FieldCommitments map[string]string
}

// CaseSetInput is everything a case set's check reads: the Result document,
// the case_set records it cites (by id), and the case_bundle records it or
// the set names. capsulectl fills it from the book before sealing a Result;
// VerifyCaseSet fills it from a bundle.
type CaseSetInput struct {
	Result  []byte
	Sets    map[string]CaseSetRecord
	Bundles map[string]CaseBundleRecord
}

// decodeStrictJSON decodes raw into v, refusing an unknown member and
// trailing data.
func decodeStrictJSON(raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("trailing data")
	}
	return nil
}

// CitesCaseRecords reports whether a Result's claims cite any case_set or
// case_bundle record among records (the record types by id). Such a Result
// is checked as a report over a case set.
func CitesCaseRecords(result []byte, recordTypes map[string]string) bool {
	cited, err := resultEvidence(result)
	if err != nil {
		return false
	}
	for id := range cited {
		if t := recordTypes[id]; t == RecordTypeCaseSet || t == RecordTypeCaseBundle {
			return true
		}
	}
	return false
}

// resultEvidence is every digest any claim of result cites, with the number
// of claims citing it.
func resultEvidence(result []byte) (map[string]int, error) {
	doc, err := evidenceresult.Decode(result)
	if err != nil {
		return nil, err
	}
	claims, err := evidenceresult.Check(doc, nil)
	if err != nil {
		return nil, err
	}
	cited := make(map[string]int)
	for _, claim := range claims {
		seen := make(map[string]bool)
		for _, digest := range claim.Evidence {
			if !seen[digest] {
				seen[digest] = true
				cited[digest]++
			}
		}
	}
	return cited, nil
}

// CheckCaseSet checks a Result over a case set: it cites exactly one
// case_set, every case_bundle it cites is listed there, and every listed
// case is cited; each listed case's bundle is checked by CheckCaseBundle
// under key; the set's identities and selection hold; and the Result's
// coverage_report reads backfill-only exactly when the cases are. Every gap
// is a finding; err is for input that cannot be read at all.
func CheckCaseSet(in CaseSetInput, key string) (CaseSetCoverage, error) {
	out := CaseSetCoverage{Cases: []CaseLine{}, Findings: []string{}, Limit: CaseSetLimit}
	if key == "" {
		return out, errors.New("the holder's checkpoint key is required, obtained independently of the bundle")
	}
	cited, err := resultEvidence(in.Result)
	if err != nil {
		return out, fmt.Errorf("the Result is not a valid Evidence Result v0: %w", err)
	}
	var setIDs []string
	for id := range in.Sets {
		if cited[id] > 0 {
			setIDs = append(setIDs, id)
		}
	}
	sort.Strings(setIDs)
	citedBundles := make([]string, 0)
	for id := range in.Bundles {
		if cited[id] > 0 {
			citedBundles = append(citedBundles, id)
		}
	}
	sort.Strings(citedBundles)
	finding := func(format string, args ...any) { out.Findings = append(out.Findings, fmt.Sprintf(format, args...)) }
	switch len(setIDs) {
	case 0:
		finding("the Result cites %d case bundle(s) but no case set: a report over case books cites exactly one case_set", len(citedBundles))
		return out, nil
	case 1:
	default:
		finding("the Result cites %d case sets (%s), not one", len(setIDs), strings.Join(setIDs, ", "))
		return out, nil
	}
	var set CaseSetStatement
	setRecord := in.Sets[setIDs[0]]
	if err := decodeStrictJSON(setRecord.Statement, &set); err != nil || set.RecordVersion != CaseSetVersion {
		finding("case set %s does not carry a %s statement", setIDs[0], CaseSetVersion)
		return out, nil
	}
	out.Selection = set.Selection.Kind
	byPerson := set.Selection.Kind == CaseSetSelectionPerson
	switch {
	case set.Selection.Kind != CaseSetSelectionAll && !byPerson:
		finding("case set selection %q is neither %q nor %q", set.Selection.Kind, CaseSetSelectionAll, CaseSetSelectionPerson)
	case byPerson && setRecord.FieldCommitments[PersonField] == "":
		finding("case set selects one person's cases but commits no person")
	}
	if set.Base == "" {
		finding("case set names no base log id")
	}
	if len(set.Cases) == 0 {
		finding("the case set lists no case")
	}
	listed := make(map[string]bool, len(set.Cases))
	seenCase := make(map[string]bool, len(set.Cases))
	seenLog := make(map[string]bool, len(set.Cases))
	for i, entry := range set.Cases {
		if i > 0 && set.Cases[i-1].LogID >= entry.LogID {
			finding("case set is not sorted by log id with each once: %s follows %s", entry.LogID, set.Cases[i-1].LogID)
		}
		if seenCase[entry.Case] {
			finding("case %s is listed twice", entry.Case)
		}
		if seenLog[entry.LogID] {
			finding("log %s is listed twice", entry.LogID)
		}
		seenCase[entry.Case], seenLog[entry.LogID], listed[entry.Record] = true, true, true
		if want := CaseLogID(set.Base, entry.Case); entry.LogID != want {
			finding("case %s is listed in log %s, not %s", entry.Case, entry.LogID, want)
		}
		record, ok := in.Bundles[entry.Record]
		if !ok {
			finding("case %s's case_bundle %s is not carried", entry.Case, entry.Record)
			continue
		}
		if cited[entry.Record] == 0 {
			finding("case %s is not cited by any claim", entry.Case)
		}
		line, caseFindings := checkCaseBundleRecord(entry, record, key)
		out.Findings = append(out.Findings, caseFindings...)
		if byPerson && !line.Person {
			finding("case %s names no person, so it cannot be in one person's set", entry.Case)
		}
		out.TextWithheld = out.TextWithheld || line.Payloads != CasePayloadsSelected
		out.Cases = append(out.Cases, line)
	}
	for _, id := range citedBundles {
		if !listed[id] {
			finding("the Result cites case_bundle %s, which case set %s does not list", id, setIDs[0])
		}
	}
	out.BackfillOnly = len(out.Cases) > 0
	for _, line := range out.Cases {
		out.BackfillOnly = out.BackfillOnly && line.BackfillOnly
	}
	if stated := ResultBackfillOnly(in.Result); stated != out.BackfillOnly {
		if stated {
			finding("the Result's coverage_report reads backfill-only, but the case set holds records that were not imported")
		} else {
			finding("every record of the case set was imported, but the Result's coverage_report does not read backfill-only")
		}
	}
	return out, nil
}

// checkCaseBundleRecord checks one case_bundle record against its set
// entry, then its bundle.
func checkCaseBundleRecord(entry CaseSetEntry, record CaseBundleRecord, key string) (CaseLine, []string) {
	line := CaseLine{Case: entry.Case, LogID: entry.LogID, Entries: entry.Entries}
	var st CaseBundleStatement
	if err := decodeStrictJSON(record.Statement, &st); err != nil || st.RecordVersion != CaseBundleVersion {
		return line, []string{fmt.Sprintf("case %s's record %s does not carry a %s statement", entry.Case, record.RecordID, CaseBundleVersion)}
	}
	var findings []string
	if st.Case != entry.Case || st.LogID != entry.LogID || st.Entries != entry.Entries || st.Root != entry.Root {
		findings = append(findings, fmt.Sprintf("case %s's case_bundle states %s at %d records, not the %s at %d the set lists", entry.Case, st.LogID, st.Entries, entry.LogID, entry.Entries))
	}
	if record.Payload == nil {
		return line, append(findings, fmt.Sprintf("case %s's bundle is not carried", entry.Case))
	}
	checked, more := CheckCaseBundle(st, record.Payload, key)
	checked.Case, checked.LogID, checked.Entries = entry.Case, entry.LogID, entry.Entries
	return checked, append(findings, more...)
}

// CheckCaseBundle checks a case bundle (the payload of a case_bundle record)
// against the record's statement: it verifies in full; its anchor is signed
// under key at exactly the stated {log_id, entries, root}; it carries every
// record seq 1..entries with its header verified; seq 1 is the case's
// subject_root (kind case, membership log, subject id the case); its payloads are all carried (selected) or all
// withheld (none). It returns the case's line and every finding.
func CheckCaseBundle(st CaseBundleStatement, payload []byte, key string) (CaseLine, []string) {
	line := CaseLine{Case: st.Case, LogID: st.LogID, Entries: st.Entries, Payloads: st.Payloads}
	fail := func(format string, args ...any) (CaseLine, []string) {
		return line, []string{fmt.Sprintf("case %s: ", st.Case) + fmt.Sprintf(format, args...)}
	}
	verified, err := evidencebook.VerifyBundle(payload)
	if err != nil {
		return fail("its bundle does not verify: %v", err)
	}
	if verified.Digest != st.BundleDigest {
		return fail("its bundle is %s, not the %s its case_bundle names", verified.Digest, st.BundleDigest)
	}
	if err := verified.FullyVerified(); err != nil {
		return fail("its bundle does not verify in full: %v", err)
	}
	var findings []string
	finding := func(format string, args ...any) {
		findings = append(findings, fmt.Sprintf("case %s: ", st.Case)+fmt.Sprintf(format, args...))
	}
	entries, ok := mmr.LeafCount(verified.Anchor.MMRSize)
	switch {
	case !verified.AnchorAuthenticated:
		finding("its bundle's anchor is not signed")
	case verified.AnchorKeyID != key:
		finding("its bundle is anchored under key %s, not the holder's %s", verified.AnchorKeyID, key)
	case verified.LogID != st.LogID || !ok || entries != st.Entries || verified.Anchor.Root != st.Root:
		finding("its bundle is anchored at log %s, a tree of %d records, not the %s at %d records the set lists", verified.LogID, entries, st.LogID, st.Entries)
	}
	if verified.IntervalFirst != 1 || verified.IntervalLast != st.Entries {
		finding("its bundle covers records %d..%d, not 1..%d", verified.IntervalFirst, verified.IntervalLast, st.Entries)
	}
	bySeq := make(map[uint64]evidencebook.PeerRecord, len(verified.Records))
	for _, r := range verified.Records {
		bySeq[r.Seq] = r
	}
	if st.Entries > math.MaxInt32 {
		finding("its book states %d records", st.Entries)
		return line, findings
	}
	capsules := capsulesByID(payload)
	backfill := true
	for seq := uint64(1); seq <= st.Entries; seq++ {
		r, ok := bySeq[seq]
		if !ok || r.Header == nil || !r.HeaderVerified || !r.CapsuleOK {
			finding("record %d is not carried with its header and Capsule verified", seq)
			continue
		}
		h := *r.Header
		switch st.Payloads {
		case CasePayloadsSelected:
			for _, c := range h.PayloadCommitments {
				if _, carried := verified.Payloads[c]; !carried {
					finding("record %d's payload %s is not carried, under payloads %s", seq, c, st.Payloads)
				}
			}
		case CasePayloadsNone:
			for _, c := range h.PayloadCommitments {
				if _, carried := verified.Payloads[c]; carried {
					finding("record %d's payload %s is carried, under payloads %s", seq, c, st.Payloads)
				}
			}
		}
		switch seq {
		case 1:
			var root evidencebook.SubjectRootStatement
			if h.RecordType != evidencebook.RecordTypeSubjectRoot || decodeStrictJSON(h.Statement, &root) != nil ||
				root.SubjectKind != caseSubjectKind || root.SubjectID != st.Case || root.Membership != evidencebook.MembershipLog {
				finding("record 1 is not the subject_root of case %s (kind %s, membership %s)", st.Case, caseSubjectKind, evidencebook.MembershipLog)
			}
			line.Person = h.FieldCommitments[PersonField] != ""
			continue
		}
		imported, publishes, readable := publishedProvenance(r, capsules)
		if !publishes {
			continue
		}
		line.Capsules++
		if !readable {
			finding("record %d publishes a Capsule whose provenance mode its bundle does not carry", seq)
		}
		backfill = backfill && imported
	}
	if st.Payloads != CasePayloadsNone && st.Payloads != CasePayloadsSelected {
		finding("its case_bundle states payloads %q, neither %q nor %q", st.Payloads, CasePayloadsNone, CasePayloadsSelected)
	}
	line.BackfillOnly = backfill && line.Capsules > 0
	how := "not all imported"
	if line.BackfillOnly {
		how = "all imported"
	}
	text := ""
	if st.Payloads != CasePayloadsSelected {
		text = "; its conversation text is not in this copy"
	}
	line.Line = fmt.Sprintf("case %s: %d records at its signed checkpoint, %d published Capsules, %s%s", st.Case, st.Entries, line.Capsules, how, text)
	return line, findings
}

// publishedProvenance reads whether a case book record publishes a Capsule,
// by capsulectl's rule (booklog.go, capsuleIDOf and backfilledCapsule), and
// whether it was imported: an own_capsule or published_capsule by its
// Capsule's provenance_mode.mode, a backfilled_entry (a retired entry `book
// migrate` carried over) by its own statement's. readable is false when the
// mode cannot be read.
func publishedProvenance(r evidencebook.PeerRecord, capsules map[string]bundleCapsule) (imported, publishes, readable bool) {
	h := *r.Header
	switch h.RecordType {
	case recordTypeOwnCapsule, recordTypePublishedCapsule:
		id := r.RecordID
		if h.RecordType == recordTypePublishedCapsule {
			id = h.SubjectRef
			if id == "" {
				return false, false, true
			}
		}
		capsule, ok := capsules[id]
		if !ok {
			return false, true, false
		}
		return capsule.ProvenanceMode != nil && capsule.ProvenanceMode.Mode == provenanceBackfilled, true, true
	case recordTypeBackfilledEntry:
		var st struct {
			ProvenanceMode struct {
				Mode string `json:"mode"`
			} `json:"provenance_mode"`
			Capsule bool `json:"capsule"`
		}
		if err := json.Unmarshal(h.Statement, &st); err != nil {
			return false, true, false
		}
		if len(h.PayloadCommitments) == 0 && !st.Capsule {
			return false, false, true
		}
		return st.ProvenanceMode.Mode == provenanceBackfilled, true, true
	}
	return false, false, true
}

// bundleCapsule is the part of a carried record (a Capsule) a case set
// reads: its id and provenance mode.
type bundleCapsule struct {
	CapsuleID      string `json:"capsule_id"`
	ProvenanceMode *struct {
		Mode string `json:"mode"`
	} `json:"provenance_mode"`
}

// capsulesByID is every Capsule a bundle carries in its records, by id. The
// bundle has verified; a record that does not decode is left out and read
// as not carried.
func capsulesByID(bundle []byte) map[string]bundleCapsule {
	var wire struct {
		Records []json.RawMessage `json:"records"`
	}
	out := make(map[string]bundleCapsule)
	if json.Unmarshal(bundle, &wire) != nil {
		return out
	}
	for _, raw := range wire.Records {
		var c bundleCapsule
		if json.Unmarshal(raw, &c) == nil && c.CapsuleID != "" {
			out[c.CapsuleID] = c
		}
	}
	return out
}

// ResultBackfillOnly is capsule-viewer's reading of a Result as based only
// on backfill (ts/src/core-strip.ts, backfillOnly; capsule-viewer#303): every
// source of every requirement of coverage_report has contemporaneous_count
// 0 and backfilled_count equal to its record_count, a whole number, and the
// sources hold at least one record. The viewer draws the Imported line from
// it, so a case set checks it against the records.
func ResultBackfillOnly(result []byte) bool {
	var doc struct {
		CoverageReport *struct {
			Requirements []map[string]json.RawMessage `json:"requirements"`
		} `json:"coverage_report"`
	}
	if json.Unmarshal(result, &doc) != nil || doc.CoverageReport == nil || doc.CoverageReport.Requirements == nil {
		return false
	}
	records := 0.0
	for _, requirement := range doc.CoverageReport.Requirements {
		raw, ok := requirement["sources"]
		if !ok {
			continue
		}
		var sources []map[string]any
		if json.Unmarshal(raw, &sources) != nil || sources == nil {
			return false
		}
		for _, source := range sources {
			if source == nil {
				return false
			}
			count, ok := source["record_count"].(float64)
			if !ok || count < 0 || count != math.Trunc(count) || count > 1<<53-1 {
				return false
			}
			contemporaneous, ok := source["contemporaneous_count"].(float64)
			if !ok || contemporaneous != 0 {
				return false
			}
			backfilled, ok := source["backfilled_count"].(float64)
			if !ok || backfilled != count {
				return false
			}
			records += count
		}
	}
	return records > 0
}

// VerifyCaseSet checks a report bundle over a case set from the bundle
// alone: it verifies the bundle in full, finds its one Result, and runs
// CheckCaseSet over the case_set and case_bundle records it carries, under
// the holder's checkpoint key obtained independently. An error is for a
// bundle that does not verify, holds no single Result, or is not a report
// over a case set; every gap in one is a finding.
func VerifyCaseSet(bundle []byte, opts CaseSetOptions) (CaseSetCoverage, error) {
	if opts.CheckpointKey == "" {
		return CaseSetCoverage{}, errors.New("the holder's checkpoint key is required, obtained independently of the bundle")
	}
	verified, err := evidencebook.VerifyBundle(bundle)
	if err != nil {
		return CaseSetCoverage{}, err
	}
	if err := verified.FullyVerified(); err != nil {
		return CaseSetCoverage{}, fmt.Errorf("the bundle does not verify in full: %w", err)
	}
	in := CaseSetInput{Sets: map[string]CaseSetRecord{}, Bundles: map[string]CaseBundleRecord{}}
	var results []evidencebook.PeerRecord
	for _, r := range verified.Records {
		if r.Header == nil || !r.HeaderVerified {
			continue
		}
		switch r.Header.RecordType {
		case evidencebook.RecordTypeEvidenceResult:
			results = append(results, r)
		case RecordTypeCaseSet:
			in.Sets[r.RecordID] = CaseSetRecord{Statement: r.Header.Statement, FieldCommitments: r.Header.FieldCommitments}
		case RecordTypeCaseBundle:
			record := CaseBundleRecord{RecordID: r.RecordID, Statement: r.Header.Statement}
			if len(r.Header.PayloadCommitments) == 1 {
				record.Payload = verified.Payloads[r.Header.PayloadCommitments[0]]
			}
			in.Bundles[r.RecordID] = record
		}
	}
	if len(results) != 1 {
		return CaseSetCoverage{}, fmt.Errorf("the bundle holds %d Evidence Results, not one", len(results))
	}
	in.Result = results[0].Header.Statement
	if _, err := resultEvidence(in.Result); err != nil {
		return CaseSetCoverage{}, fmt.Errorf("the Result is not a valid Evidence Result v0: %w", err)
	}
	types := make(map[string]string, len(in.Sets)+len(in.Bundles))
	for id := range in.Sets {
		types[id] = RecordTypeCaseSet
	}
	for id := range in.Bundles {
		types[id] = RecordTypeCaseBundle
	}
	if !CitesCaseRecords(in.Result, types) {
		return CaseSetCoverage{}, errors.New("the Result cites no case set or case bundle: it is not a report over case books")
	}
	return CheckCaseSet(in, opts.CheckpointKey)
}

// citesCaseRecordsInBundle reports whether the bundle's Result cites a
// case_set or case_bundle record the bundle carries. A bundle the book's
// verifier refuses cites none here; its own checks name that.
func citesCaseRecordsInBundle(bundle []byte, result []byte) bool {
	verified, err := evidencebook.VerifyBundle(bundle)
	if err != nil {
		return false
	}
	types := make(map[string]string, len(verified.Records))
	for _, r := range verified.Records {
		if r.Header != nil && r.HeaderVerified {
			types[r.RecordID] = r.Header.RecordType
		}
	}
	return CitesCaseRecords(result, types)
}

// checkCaseSetView runs View.CaseSet's check for Build: a Result that cites
// a case set or case bundle needs it, any other refuses it, and a set with
// any finding renders no page.
func checkCaseSetView(bundle []byte, view View, page *Page) error {
	if view.Diagnostic {
		return nil
	}
	var result []byte
	if page.bundle != nil {
		if root, err := resultRootOf(page.bundle); err == nil {
			result, _ = json.Marshal(root.document)
		}
	}
	cites := result != nil && citesCaseRecordsInBundle(bundle, result)
	switch {
	case cites && view.CaseSet == nil:
		return refusal("the Result cites case books (a case set): a report over case books needs the holder's checkpoint key, obtained independently of the bundle (View.CaseSet)")
	case !cites && view.CaseSet != nil:
		return refusal("a case set was asked for, but the Result cites no case set or case bundle: it is not a report over case books")
	case !cites:
		return nil
	}
	// Checked here, from the bundle the page embeds, as the verdict is:
	// the banner is never the caller's word.
	coverage, err := VerifyCaseSet(bundle, CaseSetOptions{CheckpointKey: view.CaseSet.HolderCheckpointKey})
	if err != nil {
		return refusal("case set: " + err.Error())
	}
	if len(coverage.Findings) > 0 {
		return refusal("the report does not cover its case set, so no page was rendered: " + strings.Join(coverage.Findings, "; "))
	}
	page.CaseSet = &coverage
	return nil
}

// markCaseSet states a checked case set in a banner above the report: how
// many cases, that each is carried whole at its signed tree and cited, that
// the conversation text is not in this copy when it is withheld (Sherlock2
// on evidencebook#1210), the limit, and each case's line.
func markCaseSet(page string, c CaseSetCoverage) (string, error) {
	if strings.Count(page, appElement) != 1 {
		return "", fmt.Errorf("the page shell has no single %s to mark with its case set", appElement)
	}
	which := "every case book of the holder's shelf when the set was sealed"
	if c.Selection == CaseSetSelectionPerson {
		which = "the case books whose source names one person, a person the holder committed and does not show; that every case is that person's is the holder's word"
	}
	text := ""
	if c.TextWithheld {
		text = " The conversation text the cases were judged on is not in this copy: each case carries its records' Capsules and headers, with their payloads withheld by digest."
	}
	imported := ""
	if c.BackfillOnly {
		imported = " Every record of every case was imported after the fact; none was recorded at the time."
	}
	var items strings.Builder
	for _, line := range c.Cases {
		items.WriteString("<li>" + htmlstd.EscapeString(line.Line) + "</li>")
	}
	list := fmt.Sprintf(`<details><summary>%s</summary><ul>%s</ul></details>`, plural(len(c.Cases), "The case and what it carries", fmt.Sprintf("The %d cases and what each carries", len(c.Cases))), items.String())
	banner := fmt.Sprintf(`<div class="aac-banner" data-state="verified" data-case-set="%d" role="status"><strong>Covers %s.</strong> Each of the %d cases is carried whole from its own book, at a tree the holder signed, and cited by the Result.%s%s The page's builder checked this from this page's bundle, under the holder checkpoint key the builder obtained, when the page was built; the page does not check it again when opened. %s %s</div>`,
		len(c.Cases), htmlstd.EscapeString(which), len(c.Cases), text, imported, htmlstd.EscapeString(c.Limit), list)
	return strings.Replace(page, appElement, banner+appElement, 1), nil
}
