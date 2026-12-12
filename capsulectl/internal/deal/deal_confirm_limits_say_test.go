package deal

import (
	"testing"

	"github.com/action-state-group/capsule-cli/cli"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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

// The words that caused a pause cannot be sealed as the answer to it
// (evidencebook#1572); new words, a fresh "yes" included, can.
func TestTheWordsThatCausedAPauseAreNotItsAnswer(t *testing.T) {
	dealFixture(t)
	open := func() string {
		return dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
			"intent":{"verbatim":"buy a fawn sticker, up to a dollar","max_total_minor":100,"allowed":["pay"]},
			"who":{"name":"eBay","domain":"ebay.com"},"terms":{"currency":"USD"},"recourse":{}}`))["deal_id"].(string)
	}
	answer := func(id, check, said string) error {
		return dealRunErr(t, "note", "--deal", id, "--kind", "approval", "--check", check, "--choice", "confirm_limits", "--said", said)
	}
	id := open()
	asked := note(t, id, "intent", `{"verbatim":"Actually, cancel the order.","allowed":["pay","cancel"]}`)
	check := asked["capsule_id"].(string)
	require.Error(t, answer(id, check, "actually, cancel the order"), "the proposal's own words, in any case and without the stop")
	require.Error(t, answer(id, check, "buy a fawn sticker, up to a dollar"), "the opening words")
	assert.NoError(t, answer(id, check, "yes"), "a refusal sealed nothing, and new words confirm")
}
