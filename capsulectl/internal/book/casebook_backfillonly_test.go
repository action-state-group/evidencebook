package book

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/action-state-group/capsule-cli/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBackfillOnlyResultNeedsAnImportedRecord (evidencebook#1519): a Result
// over one case book may read backfill-only only when the book holds a
// published Capsule marked backfilled, whatever else it holds; a refusal
// seals nothing.
func TestBackfillOnlyResultNeedsAnImportedRecord(t *testing.T) {
	const refusal = "holds no record marked as imported"
	// setup publishes into case caseA's book and returns a Capsule to cite.
	for name, tc := range map[string]struct {
		imported, live bool
	}{
		"all imported":  {imported: true},
		"none imported": {live: true},
		"mixed":         {imported: true, live: true},
	} {
		t.Run(name, func(t *testing.T) {
			p := backfillProfile(t)
			backfillPinClock(t, "2026-09-27T19:05:00Z")
			var cited cli.Publication
			if tc.imported {
				pass, err := runCaseBackfillCmd(t, p, twoTickets(t))
				require.NoError(t, err)
				a := caseOf(t, pass, caseA)
				cited, err = publishCase(t, p, caseA, caseConversationRequest(t, a.ImportBatch, a.ImportedAt))
				require.NoError(t, err)
			}
			if tc.live {
				args := []string{}
				if !tc.imported {
					args = []string{"--person", "mia_li_3668"}
				}
				live, err := publishCase(t, p, caseA, publishRequest(t, "judgment", nil), args...)
				require.NoError(t, err)
				if !tc.imported {
					cited = live
				}
			}
			logID := logIDOf(t, p, caseA)
			doc := resultDoc(testClaim("claim-1", "met", cited.CapsuleID))
			doc["coverage_report"] = backfillOnlyCoverage("req-claim-1", "claim-1", cited.CapsuleID)
			size := len(caseRecords(t, p, logID))
			_, out, err := runResultBuild(t, p, doc, "--case", caseA)
			derivedOut := filepath.Join(t.TempDir(), "bundle.json")
			raw, marshalErr := json.Marshal(doc)
			require.NoError(t, marshalErr)
			resultPath := filepath.Join(t.TempDir(), "evaluated.json")
			require.NoError(t, os.WriteFile(resultPath, raw, 0o600))
			// report derive checks the Result before it reads the response, so
			// a response the book does not hold shows which Results get past.
			_, deriveErr := invoke(t, "", "report", "derive", "--profile", p.Name, "--case", caseA, "--response", cited.CapsuleID,
				"--pack", rawDigest("pack"), "--result", resultPath, "--out", derivedOut)
			require.Error(t, deriveErr)
			assert.NoFileExists(t, derivedOut)
			if tc.imported {
				require.NoError(t, err)
				assert.NotContains(t, deriveErr.Error(), refusal)
				return
			}
			require.ErrorContains(t, err, refusal)
			require.ErrorContains(t, deriveErr, refusal)
			assert.NoFileExists(t, out)
			assert.Len(t, caseRecords(t, p, logID), size, "nothing was sealed")

			// A plan's records are not sealed ahead of the refusal either.
			plan := writeTestJSON(t, "plan.json", testPlan(logID, uint64(size)))
			_, _, err = runResultBuild(t, p, doc, "--case", caseA, "--plan", plan)
			require.ErrorContains(t, err, refusal)
			assert.Len(t, caseRecords(t, p, logID), size)

			// Counted as contemporaneous, the same Result is sealed.
			source := doc["coverage_report"].(map[string]any)["requirements"].([]any)[0].(map[string]any)["sources"].([]any)[0].(map[string]any)
			source["contemporaneous_count"], source["backfilled_count"] = 1, 0
			_, _, err = runResultBuild(t, p, doc, "--case", caseA)
			require.NoError(t, err)
		})
	}
}
