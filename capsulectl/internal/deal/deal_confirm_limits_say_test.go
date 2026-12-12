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
	const repeated = "already said before this pause"
	require.ErrorContains(t, answer(id, check, "actually, cancel the order"), repeated, "the proposal's own words, in any case and without the stop")
	require.ErrorContains(t, answer(id, check, "buy a fawn sticker, up to a dollar"), repeated, "the opening words")
	assert.NoError(t, answer(id, check, "yes"), "a refusal sealed nothing, and new words confirm")
}

// The words that delegated a choice are words the user already said too.
func TestTheWordsThatDelegatedAChoiceAreNotAPausesAnswer(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"any fox sticker, you choose","max_total_minor":200,"allowed":["pay"],"delegated":["item"],"delegated_said":"you choose"},
		"who":{},"terms":{"currency":"USD"},"recourse":{}}`))["deal_id"].(string)
	asked := note(t, id, "intent", `{"verbatim":"also cancel if needed","allowed":["pay","cancel"]}`)
	err := dealRunErr(t, "note", "--deal", id, "--kind", "approval", "--check", asked["capsule_id"].(string), "--choice", "confirm_limits", "--said", "You choose")
	require.ErrorContains(t, err, "already said before this pause")
}

// Every kind of the user's words sealed so far counts as already said.
func TestWordsAlreadySaidReadsEveryKindOfTheUsersWords(t *testing.T) {
	ev := func(e dealEvent) []sealedEvent { return []sealedEvent{{Event: e}} }
	for name, tc := range map[string][]sealedEvent{
		"the opening words":                   ev(dealEvent{Open: &dealOpen{Intent: dealIntent{Verbatim: "Buy the fox sticker."}}}),
		"the authority line answer":           ev(dealEvent{Open: &dealOpen{Intent: dealIntent{Confirmed: "Buy the fox sticker"}}}),
		"an intent note's reason":             ev(dealEvent{Intent: &dealIntent{Why: "buy the fox sticker"}}),
		"a platform's reply":                  ev(dealEvent{Platform: &dealPlatformApproval{UserText: "Buy the fox sticker"}}),
		"an earlier answer":                   ev(dealEvent{Approval: &dealApproval{Said: "buy the fox sticker!"}}),
		"a platform's reply, full-width stop": ev(dealEvent{Platform: &dealPlatformApproval{UserText: "Buy the fox sticker。"}}),
		"a user message":                      ev(dealEvent{Message: &dealMessage{From: "user", Text: "BUY the fox   sticker"}}),
	} {
		t.Run(name, func(t *testing.T) {
			assert.True(t, wordsAlreadySaid(tc, "buy the fox sticker"), name)
			assert.False(t, wordsAlreadySaid(tc, "something else"))
			assert.False(t, wordsAlreadySaid(tc, ""))
		})
	}
}

// Marks that carry meaning (a currency, an emoji) are part of the words.
func TestWordsAlreadySaidKeepsSymbolsThatMean(t *testing.T) {
	said := []sealedEvent{{Event: dealEvent{Intent: &dealIntent{Verbatim: "$50"}}}, {Event: dealEvent{Intent: &dealIntent{Verbatim: "👍"}}}}
	assert.True(t, wordsAlreadySaid(said, "$50"))
	assert.False(t, wordsAlreadySaid(said, "€50"), "another currency is other words")
	assert.True(t, wordsAlreadySaid(said, "👍"), "a lone emoji is words")
}

// Only sentence marks and quotes are ignored: a sign or a percent is other words.
func TestWordsAlreadySaidIgnoresOnlySentenceMarks(t *testing.T) {
	said := []sealedEvent{{Event: dealEvent{Intent: &dealIntent{Verbatim: "“Pay 5.”"}}}}
	assert.True(t, wordsAlreadySaid(said, "pay 5"))
	assert.False(t, wordsAlreadySaid(said, "pay -5"))
	assert.False(t, wordsAlreadySaid(said, "pay 5%"))
	other := []sealedEvent{{Event: dealEvent{Intent: &dealIntent{Verbatim: "5"}}}}
	assert.False(t, wordsAlreadySaid(other, "-5"))
	assert.False(t, wordsAlreadySaid(other, "5%"))
}

// A decimal point or a unit is part of the words; a wrapping pair of quotes is not.
func TestWordsAlreadySaidKeepsPointsAndUnits(t *testing.T) {
	five := []sealedEvent{{Event: dealEvent{Intent: &dealIntent{Verbatim: "5"}}}}
	assert.False(t, wordsAlreadySaid(five, ".5"))
	assert.False(t, wordsAlreadySaid(five, `5"`))
	quoted := []sealedEvent{{Event: dealEvent{Intent: &dealIntent{Verbatim: `"Pay 5"`}}}}
	assert.True(t, wordsAlreadySaid(quoted, "pay 5."))
}

// A one-word answer is the normal answer to a pause: an earlier "yes" does not
// make a fresh "yes" a repeat, but one-word words of a request still do.
func TestAFreshYesAnswersAPauseAfterAnEarlierYes(t *testing.T) {
	earlier := []sealedEvent{
		{Event: dealEvent{Open: &dealOpen{Intent: dealIntent{Verbatim: "buy a sticker", Confirmed: "yes"}}}},
		{Event: dealEvent{Approval: &dealApproval{Said: "Yes."}}},
		{Event: dealEvent{Platform: &dealPlatformApproval{UserText: "yes"}}},
		{Event: dealEvent{Message: &dealMessage{From: "user", Text: "yes"}}},
	}
	assert.False(t, wordsAlreadySaid(earlier, "yes"))
	assert.True(t, wordsAlreadySaid(append(earlier, sealedEvent{Event: dealEvent{Intent: &dealIntent{Verbatim: "Cancel"}}}), "cancel"), "a one-word request that caused the pause")
}
