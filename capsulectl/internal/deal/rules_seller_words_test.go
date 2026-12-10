package deal

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/action-state-group/capsule-cli/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The engine's per-deal r02 and r06 reason is said with "seller", in the shown
// words and in a pack's card line, keeping what it looked through; the finding
// itself keeps the checker's words (evidencebook#1447).
func TestThePerDealReasonSaysSeller(t *testing.T) {
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "github.com/action-state-group/capsule-engine/go").Output()
	require.NoError(t, err)
	in, err := os.ReadFile(filepath.Join(string(bytes.TrimSpace(out)), "guard", "testdata", "emit", "pay-history-empty-complete.json"))
	require.NoError(t, err)
	check := exec.CommandContext(t.Context(), everydayEngine(t), "guard", "check")
	check.Stdin = bytes.NewReader(in)
	raw, err := check.Output()
	require.NoError(t, err)
	var rules dealRules
	require.NoError(t, json.Unmarshal(raw, &rules))

	const said = "no earlier payment to this seller in this deal (a seller paid in an earlier deal is not recognised)"
	words := cli.BuiltinWording()
	var seen []string
	for _, f := range rules.Findings {
		if f.ID != "r02-ordinary-purchase" && f.ID != "r06-new-merchant" {
			continue
		}
		seen = append(seen, f.ID)
		require.Equal(t, "fail", f.Verdict, f.ID)
		assert.Equal(t, said, findingWords(words, &rules, f, findingMoney{}), f.ID)
		assert.Contains(t, f.Reason, "merchant", f.ID)
		pack := &dealRules{Status: "evaluated", Kind: "deal", Findings: []dealRulesFinding{f}}
		assert.Equal(t, []string{said}, packRuleWords(pack, f.Verdict), f.ID)
	}
	assert.ElementsMatch(t, []string{"r02-ordinary-purchase", "r06-new-merchant"}, seen)

	// A payment refused on its recheck says the same words.
	_, _, why := rulesChange(nil, rules)
	assert.Contains(t, why, "r02-ordinary-purchase: "+said)
	assert.Contains(t, why, "r06-new-merchant: "+said)
}
