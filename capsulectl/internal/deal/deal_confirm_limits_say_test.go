package deal

import (
	"testing"

	"github.com/action-state-group/capsule-cli/cli"

	"github.com/stretchr/testify/assert"
)

// What the user hears after confirming names only what their answer changed
// (evidencebook#1068).
func TestAConfirmationSaysOnlyWhatChanged(t *testing.T) {
	dealFixture(t)
	for name, tc := range map[string]struct{ asks, want string }{
		"only a new action": {`,"allowed":["pay","cancel"]`, "Got it: I can now also cancel on this errand."},
		"only the money":    {`,"max_total_minor":500`, "Got it: your limit is now $5."},
		"both":              {`,"max_total_minor":500,"allowed":["pay","cancel","commit"]`, "Got it: your limit is now $5.\nGot it: I can now also cancel and confirm on this errand."},
	} {
		t.Run(name, func(t *testing.T) {
			id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
				"intent":{"verbatim":"buy a fawn sticker, up to a dollar","max_total_minor":100,"allowed":["pay"]},
				"who":{"name":"eBay","domain":"ebay.com"},"terms":{"currency":"USD"},"recourse":{}}`))["deal_id"].(string)
			asked := note(t, id, "intent", `{"verbatim":"yes, do that"`+tc.asks+`}`)
			confirmed := dealRun(t, "note", "--deal", id, "--kind", "approval", "--check", asked["capsule_id"].(string), "--choice", "confirm_limits", "--said", "yes")
			assert.Equal(t, tc.want, confirmed["say"])
		})
	}
}

// A seller who confirms a lower floor hears the new lowest price.
func TestAConfirmationSaysTheNewLowestPrice(t *testing.T) {
	was, now := int64(10000), int64(8000)
	got := confirmedLimitsLine(cli.BuiltinWording(), &dealLimits{Previous: dealLimitSet{MinTotalMinor: &was}, New: dealLimitSet{MinTotalMinor: &now}}, "USD")
	assert.Equal(t, "Got it: the lowest price you'll take is now $80.", got.Say)
}
