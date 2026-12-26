package deal

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A seller's deal holds an ordered_representations list, empty when the user
// orders nothing: confirming a lower floor still records.
func TestASellerConfirmsALowerFloor(t *testing.T) {
	seller, buyer := newV1Side(t), newV1Side(t)
	file := filepath.Join(t.TempDir(), "offer.json")
	id := dealRun(t, "offer", "--input", writeJSON(t, offerTo(seller.party.signer)), "--out", file)["deal_id"].(string)
	buyer.act(t)
	seller.act(t)
	dealRun(t, "receive", file)
	note := func(input string, more ...string) map[string]any {
		return dealRun(t, append([]string{"note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, input)}, more...)...)
	}
	note(`{"verbatim":"sell the lamp, not under 80","party_role":"seller","min_total_minor":8000}`, "--opening", writeJSON(t, v1Opening))
	asked := note(`{"verbatim":"70 is fine too","min_total_minor":7000}`)
	require.NotNil(t, asked["ask"], "a lower floor is a proposal: %v", asked)
	confirmed := dealRun(t, "note", "--deal", id, "--kind", "approval", "--check", asked["capsule_id"].(string), "--choice", "confirm_limits", "--said", "yes, 70")
	assert.NotEmpty(t, confirmed["capsule_id"])
}
