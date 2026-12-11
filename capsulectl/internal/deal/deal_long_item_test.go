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

// An option listed in capitals and then chosen as normally written is the
// same name: the scan reads it in any letter case.
func TestAPayCheckTakesTheChosenNameListedInCapitals(t *testing.T) {
	for listed, chosen := range map[string]string{
		strings.ToUpper(longChosen):       longChosen,
		"STRASSE FOX VINYL STICKER SHEET": "Straße Fox vinyl sticker sheet",
	} {
		t.Run(chosen, func(t *testing.T) { takesListedName(t, listed, chosen) })
	}
}

func takesListedName(t *testing.T, listed, chosen string) {
	t.Helper()
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"any fox sticker, you choose","max_total_minor":200,"allowed":["pay"],"delegated":["item"],"delegated_said":"you choose"},
		"who":{},"terms":{"currency":"USD"},"recourse":{}}`))["deal_id"].(string)
	note(t, id, "options", `{"options":[{"item":"`+listed+`","price_minor":80,"who":{"name":"Stickershop","domain":"stickershop.example"}}]}`)
	note(t, id, "chose", `{"item":"`+chosen+`","price_minor":80,"who":{"name":"Stickershop","domain":"stickershop.example"}}`)
	dealRun(t, "check", "--deal", id, "--input", writeJSON(t, longPayInput(chosen)))
}

// The exemption is one name in one place: nothing else gets looser.
func TestALongItemNameIsStillRefusedEverywhereElse(t *testing.T) {
	t.Run("an option that was not chosen", func(t *testing.T) {
		dealFixture(t)
		payRefused(t, longItemDeal(t, longChosen), longPayInput(longOther))
	})
	t.Run("the chosen name in another field", func(t *testing.T) {
		dealFixture(t)
		payRefused(t, longItemDeal(t, longChosen), `{"action":"pay","amount_minor":80,"authorized_max_minor":80,"terms":{"item":"`+longChosen+`","price_minor":80,"conditions":{"note":"`+longChosen+`"}},"recourse":{"rail":"card","refundable":true}}`)
	})
	t.Run("the chosen name in a record that is not a payment", func(t *testing.T) {
		dealFixture(t)
		noteRefused(t, longItemDeal(t, longChosen), "change", `{"source":"counterparty_message","terms":{"item":"`+longChosen+`"}}`, "refusing to seal")
	})
	t.Run("a name that holds the shop's domain", func(t *testing.T) {
		dealFixture(t)
		name := "Sleepy Fox from stickershop.example"
		payRefused(t, longItemDeal(t, name), longPayInput(name))
	})
	t.Run("a name that holds a phone number", func(t *testing.T) {
		dealFixture(t)
		name := "Sleepy Fox sticker call +1 415 555 0134"
		payRefused(t, longItemDeal(t, name), longPayInput(name))
	})
}
