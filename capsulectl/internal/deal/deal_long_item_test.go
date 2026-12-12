package deal

import (
	"strings"
	"testing"

	"github.com/action-state-group/capsule-cli/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 24 characters or more: long enough that every committed text is kept out of
// every record (dealLocalValues).
const (
	longChosen = "Sleepy Fox vinyl sticker"
	longOther  = "Dancing Otter vinyl sticker"
)

// longItemDeal is an errand that hands the agent the choice of item, with two
// options shown and the first chosen.
func longItemDeal(t *testing.T, chosen string) string {
	t.Helper()
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"any fox sticker, you choose","max_total_minor":200,"allowed":["pay"],"delegated":["item"],"delegated_said":"you choose"},
		"who":{},"terms":{"currency":"USD"},"recourse":{}}`))["deal_id"].(string)
	note(t, id, "options", `{"options":[{"item":"`+chosen+`","price_minor":80,"who":{"name":"Stickershop","domain":"stickershop.example"}},{"item":"`+longOther+`","price_minor":90,"who":{"name":"Stickershop","domain":"stickershop.example"}}]}`)
	note(t, id, "chose", `{"item":"`+chosen+`","price_minor":80,"who":{"name":"Stickershop","domain":"stickershop.example"}}`)
	return id
}

func longPayInput(item string) string {
	return `{"action":"pay","amount_minor":80,"authorized_max_minor":80,"terms":{"item":"` + item + `","price_minor":80},"recourse":{"rail":"card","refundable":true}}`
}

func payRefused(t *testing.T, id, input string) {
	t.Helper()
	out, err := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", id, "--input", writeJSON(t, input))
	require.ErrorIs(t, err, cli.ErrInput, out)
	assert.Contains(t, out+err.Error(), "refusing to seal")
}

// A pay check does not refuse because the item the agent chose has a long
// name (evidencebook#1067).
func TestAPayCheckTakesTheLongItemNameTheAgentChose(t *testing.T) {
	dealFixture(t)
	id := longItemDeal(t, longChosen)
	pay := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, longPayInput(longChosen)))
	bodies := checkBodies(t, id)
	require.Len(t, bodies, 1)
	assert.Equal(t, longChosen, bodies[0]["terms"].(map[string]any)["item"])
	if pay["verdict"] == "pause" {
		_, err := answer(t, id, pay["check_id"].(string), "ok", shownCard(t, pay["card"].(string)))
		require.NoError(t, err)
	}
	note(t, id, "act", `{"action":"pay","amount_minor":80,"payee":"Stickershop","rail":"card","reference":"S-1"}`)
	dealRun(t, "report", "--deal", id)
}

// Every record that states the chosen thing in terms.item takes its long
// name: whoever bought it can confirm it, cancel it (a refund rests on the
// cancel check) and note a changed detail of it.
func TestEveryRecordOfTheChosenThingTakesItsLongName(t *testing.T) {
	check := func(action string) func(t *testing.T, id string) {
		return func(t *testing.T, id string) {
			got := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"`+action+`","terms":{"item":"`+longChosen+`"},"recourse":{"rail":"card","refundable":true}}`))
			assert.NotEmpty(t, got["check_id"])
		}
	}
	for name, step := range map[string]func(t *testing.T, id string){
		"confirm": check("commit"),
		"cancel":  check("cancel"),
		"cancel, the name as the shop's page writes it": func(t *testing.T, id string) {
			got := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"cancel","terms":{"item":"`+strings.ToUpper(longChosen)+`"},"recourse":{"rail":"card","refundable":true}}`))
			assert.NotEmpty(t, got["check_id"])
		},
		"close as received": func(t *testing.T, id string) {
			dealRun(t, "close", "--deal", id, "--input", writeJSON(t, `{"status":"received","delivered":{"item":"`+longChosen+`"}}`))
		},
		"a changed detail": func(t *testing.T, id string) {
			note(t, id, "change", `{"source":"counterparty_message","terms":{"item":"`+longChosen+`"}}`)
		},
	} {
		t.Run(name, func(t *testing.T) {
			dealFixture(t)
			id := longItemDeal(t, longChosen)
			pay := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, longPayInput(longChosen)))
			if pay["verdict"] == "pause" {
				_, err := answer(t, id, pay["check_id"].(string), "ok", shownCard(t, pay["card"].(string)))
				require.NoError(t, err)
			}
			note(t, id, "act", `{"action":"pay","amount_minor":80,"payee":"Stickershop","rail":"card","reference":"S-1"}`)
			step(t, id)
		})
	}
}

// The user picking one of the options by its long name is recorded: the pick
// is the selection from then on.
func TestAUsersPickOfALongOptionIsRecorded(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"show me fox stickers under $2","max_total_minor":200,"allowed":[]},
		"who":{},"terms":{"currency":"USD"},"recourse":{}}`))["deal_id"].(string)
	shop := `{"name":"Stickershop","domain":"stickershop.example"}`
	note(t, id, "options", `{"options":[{"item":"`+longChosen+`","price_minor":80,"who":`+shop+`},{"item":"`+longOther+`","price_minor":90,"who":`+shop+`}]}`)
	note(t, id, "intent", `{"verbatim":"get the first one","asked":{"item":"`+longChosen+`"},"who":`+shop+`,"allowed":["pay"]}`)
}

// The user's exact words never enter a record in the clear, even when they are
// only the item's name (evidencebook#1573): where options were shown the
// record carries the picked option's place, and where none were, a commitment
// to the name.
func TestAPickInOnlyTheItemsNameIsRecorded(t *testing.T) {
	shop := `{"name":"Stickershop","domain":"stickershop.example"}`
	open := func(t *testing.T) string {
		dealFixture(t)
		return dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
			"intent":{"verbatim":"show me fox stickers under $2","max_total_minor":200,"allowed":[]},
			"who":{},"terms":{"currency":"USD"},"recourse":{}}`))["deal_id"].(string)
	}
	intents := func(t *testing.T, id string) []map[string]any {
		var out []map[string]any
		for _, b := range recordBodies(t, id, "intent") {
			out = append(out, b)
		}
		return out
	}
	t.Run("an option shown: its place", func(t *testing.T) {
		id := open(t)
		note(t, id, "options", `{"options":[{"item":"`+longOther+`","price_minor":90,"who":`+shop+`},{"item":"`+longChosen+`","price_minor":80,"who":`+shop+`}]}`)
		note(t, id, "intent", `{"verbatim":"`+longChosen+`","asked":{"item":"`+longChosen+`"},"who":`+shop+`,"allowed":["pay"]}`)
		got := intents(t, id)
		require.NotEmpty(t, got)
		last := got[len(got)-1]
		assert.EqualValues(t, 2, last["asked_option"], "the second option shown")
		assert.NotContains(t, last, "asked_item_commitment")
		assert.Nil(t, last["asked"], "no item text in the clear")
	})
	t.Run("no list: a commitment", func(t *testing.T) {
		id := open(t)
		note(t, id, "intent", `{"verbatim":"`+longChosen+`","asked":{"item":"`+longChosen+`"},"allowed":["pay"]}`)
		got := intents(t, id)
		last := got[len(got)-1]
		assert.Regexp(t, `^[0-9a-f]{64}$`, last["asked_item_commitment"])
		assert.NotContains(t, last, "asked_option")
		assert.Nil(t, last["asked"], "no item text in the clear")
	})
	t.Run("the place is the tool's, never the input's", func(t *testing.T) {
		id := open(t)
		note(t, id, "intent", `{"verbatim":"`+longChosen+`","asked":{"item":"`+longChosen+`"},"asked_option":7,"allowed":["pay"]}`)
		last := intents(t, id)
		assert.NotContains(t, last[len(last)-1], "asked_option")
	})
}

// The opening words of a deal that are only an item's name: the baseline
// carries a commitment to the name, never the name (evidencebook#1573).
func TestAnOpeningInOnlyTheItemsNameIsRecorded(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"`+longChosen+`","asked":{"item":"`+longChosen+`"},"max_total_minor":200,"allowed":[]},
		"who":{},"terms":{"currency":"USD"},"recourse":{}}`))["deal_id"].(string)
	bodies := recordBodies(t, id, "baseline")
	require.Len(t, bodies, 1)
	intent := bodies[0]["intent"].(map[string]any)
	assert.Regexp(t, `^[0-9a-f]{64}$`, intent["asked_item_commitment"])
	assert.NotContains(t, intent, "asked_option", "no list was shown before the opening")
	assert.Nil(t, intent["asked"], "no item text in the clear")
}
