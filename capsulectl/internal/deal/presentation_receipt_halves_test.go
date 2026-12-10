package deal

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/action-state-group/capsule-cli/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// recordedAbsence records a request no one answered, its window closed.
func recordedAbsence(t *testing.T, asker dealParty, dealID string) askedCopy {
	t.Helper()
	party(t, asker.config)
	path := filepath.Join(t.TempDir(), "request.json")
	sent := runJSON(t, "deal", "request", "--request", writeJSONFile(t, "ask.json", map[string]any{
		"subject": map[string]any{"kind": "correlation", "value": dealID}, "coverage": map[string]any{"min_freshness": map[string]any{"size": 1}},
	}), "--responder", "the other party", "--output", path)
	asked := cli.Clock()
	old := cli.Clock
	cli.Clock = func() time.Time { return asked.Add(time.Hour) }
	defer func() { cli.Clock = old }()
	runJSON(t, "deal", "request", "--absent-until", asked.Add(2*time.Minute).Format(time.RFC3339), "--for", sent["record_id"].(string))
	return askedCopy{recordID: sent["record_id"].(string), requestPath: path, outcome: "recorded_absence"}
}

// underAnotherKey asks for the seller's copy and records the answer as
// signed by a fresh key K, pinned as the responder key: the copy is the
// seller's own, under the seller's checkpoint key, but its root is not
// sealed under K.
func underAnotherKey(t *testing.T, pair reconcilePair, coverage map[string]any) askedCopy {
	t.Helper()
	dir := t.TempDir()
	got := askedCopy{requestPath: filepath.Join(dir, "request.json"), responsePath: filepath.Join(dir, "response.json")}
	party(t, pair.buyer.config)
	sent := runJSON(t, "deal", "request", "--request", writeJSONFile(t, "ask.json", map[string]any{
		"subject": map[string]any{"kind": "correlation", "value": pair.id}, "coverage": coverage,
	}), "--responder", "the other party", "--output", got.requestPath)
	got.recordID = sent["record_id"].(string)
	party(t, pair.seller.config)
	runJSON(t, "deal", "respond", "--request", got.requestPath, "--requester", "the asking party", "--output", got.responsePath)
	var response dealResponse
	require.NoError(t, json.Unmarshal(mustRead(t, got.responsePath), &response))
	public, private, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	a := response.Artifact
	a.KeyID = hex.EncodeToString(public)
	body, err := a.SigningBody()
	require.NoError(t, err)
	a.Sig = hex.EncodeToString(ed25519.Sign(private, body))
	encoded, err := json.Marshal(dealResponse{Artifact: a})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(got.responsePath, encoded, 0o600))
	party(t, pair.buyer.config)
	recorded := runJSON(t, "deal", "request", "--response", got.responsePath, "--for", got.recordID,
		"--responder-key", a.KeyID, "--responder-checkpoint-key", pair.seller.checkpoint)
	got.outcome = recorded["outcome"].(string)
	require.Equal(t, "artifact", got.outcome)
	return got
}

// A bundle with two rounds (#81, PROFILE rule 7 and "Later bundles"): the
// deal closes pending, a first report is sealed, then a later outcome and
// close and a second report. The later bundle carries the first report's
// Capsule with its payload withheld; the page reads the latest round, and
// the earlier report shows neither as missing evidence nor as a refusal.
func TestPresentationReceiptReadsTheLatestRound(t *testing.T) {
	binary := os.Getenv("CAPSULECTL_CHROME")
	if binary == "" {
		t.Skip("CAPSULECTL_CHROME is not set")
	}
	chrome := startHeadlessChrome(t, binary)
	inLogReports(t)
	dealFixture(t)
	id := retailDeal(t)
	dealRun(t, "close", "--deal", id, "--input", writeJSON(t, `{"status":"pending"}`))
	dir := t.TempDir()
	dealRun(t, "report", "--deal", id, "--bundle", filepath.Join(dir, "first.json"))
	dealRun(t, "close", "--deal", id, "--input", writeJSON(t, received))
	later := filepath.Join(dir, "later.json")
	dealRun(t, "report", "--deal", id, "--bundle", later)
	bundle := exactBundle(t, string(mustRead(t, later)))
	reports := 0
	for _, raw := range bundle["records"].([]any) {
		if r := raw.(map[string]any); r["action_id"] == "capsulectl-deal-report" {
			reports++
		}
	}
	require.Equal(t, 2, reports, "the later bundle carries both rounds' reports")

	page := filepath.Join(dir, "page.html")
	dealRun(t, "report", "--deal", id, "--html", page)
	got := readV0Page(t, chrome, page)
	require.Empty(t, got.Errors)
	assert.Equal(t, "capsuleviewer.receipt.unilateral/v0", got.Module)
	assert.NotContains(t, got.Text, " refused ", "the earlier report is not a refusal")
	assert.Contains(t, got.Text, "Where it standsClosed", "the latest round is closed")
	assert.NotContains(t, got.Text, "Open", "not the first round's open state")
}
