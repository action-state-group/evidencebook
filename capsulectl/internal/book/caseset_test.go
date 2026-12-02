package book

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-cli/cli"
	"github.com/action-state-group/evidencebook"
	"github.com/action-state-group/evidencebook/report"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// caseSetProfile is a profile whose two tickets (caseA names its person,
// caseB names none) each hold their imported rows and their conversation
// Capsule, all backfilled.
func caseSetProfile(t *testing.T) cli.Profile {
	t.Helper()
	p := backfillProfile(t)
	backfillPinClock(t, "2026-09-27T19:05:00Z")
	pass, err := runCaseBackfillCmd(t, p, twoTickets(t))
	require.NoError(t, err)
	for _, caseID := range []string{caseA, caseB} {
		c := caseOf(t, pass, caseID)
		out, err := invoke(t, "", "case", "publish", "--profile", p.Name, "--case", caseID, "--request", caseConversationRequest(t, c.ImportBatch, c.ImportedAt))
		require.NoError(t, err, out)
	}
	return p
}

func sealSet(t *testing.T, p cli.Profile, args ...string) (caseSetSealResult, error) {
	t.Helper()
	out, err := invoke(t, "", append([]string{"case", "set", "seal", "--profile", p.Name}, args...)...)
	var result caseSetSealResult
	if strings.HasPrefix(out, "{") {
		require.NoError(t, json.Unmarshal([]byte(out), &result), out)
	}
	return result, err
}

// caseSetResult is a Result with one claim per case, each citing its
// case_bundle record and the set, and a coverage_report counting the cases
// as backfilled (or, with contemporaneous, not).
func caseSetResult(t *testing.T, sealed caseSetSealResult, cases []caseSetSealed, contemporaneous bool) map[string]any {
	t.Helper()
	var claims []map[string]any
	var digests []string
	var ids []any
	for i, c := range cases {
		id := []string{"claim-1", "claim-2", "claim-3"}[i]
		claim := testClaim(id, "met", c.Record, sealed.Set)
		claim["requirement_ref"] = "req-claim-1"
		claims = append(claims, claim)
		digests = append(digests, c.Record)
		ids = append(ids, id)
	}
	doc := resultDoc(claims...)
	coverage := backfillOnlyCoverage("req-claim-1", "claim-1", digests[0])
	requirement := coverage["requirements"].([]any)[0].(map[string]any)
	requirement["claim_ids"] = ids
	source := requirement["sources"].([]any)[0].(map[string]any)
	source["record_count"], source["backfilled_count"], source["evidence"] = len(digests), len(digests), digestRefs(digests...)
	if contemporaneous {
		source["backfilled_count"], source["contemporaneous_count"] = 0, len(digests)
	}
	requirement["independence"].(map[string]any)["unattributed_records"] = len(digests)
	doc["coverage_report"] = coverage
	return doc
}

// TestACaseSetResultIsOneBundleAndOnePage: the shelf's case books are sealed
// into a set in the profile's own book; a Result citing each case's
// case_bundle and the set is checked and sealed there; its one bundle
// verifies; and the page states the set, says the conversation text is not
// in this copy, and draws the Imported stamp (headless Chrome,
// EVIDENCEBOOK_CHROME).
func TestACaseSetResultIsOneBundleAndOnePage(t *testing.T) {
	p := caseSetProfile(t)
	sealed, err := sealSet(t, p)
	require.NoError(t, err)
	require.Len(t, sealed.Cases, 2)
	assert.Equal(t, report.CaseSetSelectionAll, sealed.Selection)
	assert.Equal(t, report.CasePayloadsNone, sealed.Payloads)

	again, err := sealSet(t, p)
	require.NoError(t, err)
	assert.Equal(t, sealed.Set, again.Set, "a repeat over unchanged books seals nothing new")
	assert.True(t, again.Reused)

	built, _, err := runResultBuild(t, p, caseSetResult(t, sealed, sealed.Cases, false))
	require.NoError(t, err)
	assert.Contains(t, built.Cites, sealed.Set)

	bundlePath := filepath.Join(t.TempDir(), "bundle.json")
	out, err := invoke(t, "", "disclose", "--profile", p.Name, "--root", built.RecordID, "--payloads", "all", "--out", bundlePath)
	require.NoError(t, err, out)
	verified, err := verifyBundleOutput(t, bundlePath)
	require.NoError(t, err)
	require.Equal(t, "VALID", verified["verdict"], "the one bundle verifies as any book bundle does")
	raw, err := os.ReadFile(bundlePath)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "mia_li_3668", "the person never travels in clear")

	holderKey, err := holderCheckpointKey(p)
	require.NoError(t, err)
	_, _, err = runReportBuild(t, bundlePath, "--card", "outcome")
	require.ErrorContains(t, err, "--holder-checkpoint-key is required")

	result, page, err := runReportBuild(t, bundlePath, "--card", "outcome", "--holder-checkpoint-key", holderKey)
	require.NoError(t, err)
	assert.Equal(t, "written", result.Page)
	assert.Zero(t, result.UnsupportedClaims, "every citation is a record of the one bundle")
	html, err := os.ReadFile(page)
	require.NoError(t, err)
	assert.Contains(t, string(html), "Covers the 2 case books the holder")
	assert.Contains(t, string(html), "The conversation text the cases were judged on is not in this copy")
	text := reasonPageText(t, html)
	assert.Contains(t, text, "Imported: the records behind this result were all backfilled", "the page draws the Imported stamp")
}

// TestACaseSetResultCoversItsSet: result build refuses a Result over case
// books that leaves a case uncited, cites a case book's own record, or
// reads backfill-only over records that are not.
func TestACaseSetResultCoversItsSet(t *testing.T) {
	p := caseSetProfile(t)
	sealed, err := sealSet(t, p)
	require.NoError(t, err)

	_, _, err = runResultBuild(t, p, caseSetResult(t, sealed, sealed.Cases[:1], false))
	require.ErrorContains(t, err, "is not cited by any claim")

	_, _, err = runResultBuild(t, p, caseSetResult(t, sealed, sealed.Cases, true))
	require.ErrorContains(t, err, "every record of the case set was imported, but the Result's coverage_report does not read backfill-only")

	// A record of the case book itself, cited directly.
	opened, err := openBook(t.Context(), caseProfile(p, sealed.Cases[0].LogID), false)
	require.NoError(t, err)
	first, err := opened.book.Query(t.Context(), evidencebook.Filter{FromSeq: 1, ToSeq: 1})
	require.NoError(t, err)
	require.NoError(t, opened.release())
	doc := resultDoc(testClaim("claim-1", "met", first[0].RecordID))
	_, _, err = runResultBuild(t, p, doc)
	require.ErrorContains(t, err, "cite case "+sealed.Cases[0].Case+"'s case_bundle record "+sealed.Cases[0].Record)
}

// TestACaseSetOfOnePerson: --cases person=<id> takes that person's case
// books only and commits the person, never in clear; a person with none is
// refused.
func TestACaseSetOfOnePerson(t *testing.T) {
	p := caseSetProfile(t)
	sealed, err := sealSet(t, p, "--cases", "person=mia_li_3668")
	require.NoError(t, err)
	require.Len(t, sealed.Cases, 1)
	assert.Equal(t, caseA, sealed.Cases[0].Case)
	assert.Equal(t, report.CaseSetSelectionPerson, sealed.Selection)

	opened, err := openBook(t.Context(), p, false)
	require.NoError(t, err)
	set, err := opened.book.Get(t.Context(), sealed.Set)
	require.NoError(t, err)
	assert.Contains(t, set.Header.FieldCommitments, report.PersonField)
	assert.NotContains(t, string(set.Header.Statement), "mia_li_3668")
	require.NoError(t, opened.release())

	again, err := sealSet(t, p, "--cases", "person=mia_li_3668")
	require.NoError(t, err)
	assert.Equal(t, sealed.Set, again.Set)

	_, err = sealSet(t, p, "--cases", "person=someone_else")
	require.ErrorContains(t, err, "no case book's source names that person")
	_, err = sealSet(t, p, "--cases", "everyone")
	require.ErrorContains(t, err, "--cases is")
}

// TestACaseSetSealsAgainForAnotherModeOrAGrownBook: a case_bundle is reused
// only for the same tree and payloads mode.
func TestACaseSetSealsAgainForAnotherModeOrAGrownBook(t *testing.T) {
	p := caseSetProfile(t)
	none, err := sealSet(t, p)
	require.NoError(t, err)
	selected, err := sealSet(t, p, "--payloads", "selected")
	require.NoError(t, err)
	assert.NotEqual(t, none.Set, selected.Set)
	for i := range none.Cases {
		assert.NotEqual(t, none.Cases[i].Record, selected.Cases[i].Record, "a bundle of the other mode is never reused")
		assert.False(t, selected.Cases[i].Reused)
	}
	back, err := sealSet(t, p)
	require.NoError(t, err)
	assert.True(t, back.Reused, "back to none finds the none set")
	assert.Equal(t, none.Set, back.Set)
}

// TestReportCoveragePrintsACaseSet: `report coverage` checks a report over
// case books as a case set and prints each case's line.
func TestReportCoveragePrintsACaseSet(t *testing.T) {
	p := caseSetProfile(t)
	sealed, err := sealSet(t, p)
	require.NoError(t, err)
	built, _, err := runResultBuild(t, p, caseSetResult(t, sealed, sealed.Cases, false))
	require.NoError(t, err)
	bundlePath := filepath.Join(t.TempDir(), "bundle.json")
	out, err := invoke(t, "", "disclose", "--profile", p.Name, "--root", built.RecordID, "--payloads", "all", "--out", bundlePath)
	require.NoError(t, err, out)
	holderKey, err := holderCheckpointKey(p)
	require.NoError(t, err)
	out, err = invoke(t, "", "report", "coverage", "--bundle", bundlePath, "--holder-checkpoint-key", holderKey)
	require.NoError(t, err, out)
	var printed caseSetCoverageResult
	require.NoError(t, json.Unmarshal([]byte(out), &printed), out)
	assert.True(t, printed.Covered)
	assert.True(t, printed.BackfillOnly)
	assert.True(t, printed.TextWithheld)
	require.Len(t, printed.Cases, 2)
	assert.Contains(t, printed.Cases[0], "its conversation text is not in this copy")
	assert.Equal(t, []string{report.CaseSetLimit}, printed.Limits)

	_, err = invoke(t, "", "report", "coverage", "--bundle", bundlePath, "--holder-checkpoint-key", strings.Repeat("ab", 32))
	require.ErrorContains(t, err, "not the holder's")
}
