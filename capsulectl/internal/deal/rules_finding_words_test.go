package deal

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-cli/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A check's output says each finding of the user's rules in the card's words
// (evidencebook#1241), so a host prints them instead of wording the finding
// again: a spending limit as the card says it, a failed price row with its
// amounts in the card's money form, any other finding as the checker said it.
func TestEachFindingIsSaidInTheCardsWords(t *testing.T) {
	const priceRule = `your rule "The price was the price offered" did not hold`
	priceRuleJSON := strings.ReplaceAll(priceRule, `"`, `\"`)
	for _, c := range []struct {
		name     string
		kind     string
		currency string
		finding  string
		words    string
	}{
		{"a 7-day cap", "", "BTC", `{"id":"r05-spending-limits#7d","check":"caps/5.1.0","verdict":"fail","limit":3000,"value":3500}`, "over your 3,000 msat 7-day limit"},
		{"a per-order cap", "", "USD", `{"id":"r05-spending-limits#per_purchase","check":"caps/5.1.0","verdict":"fail","limit":2500,"value":3200}`, "over your $25 per-order limit"},
		{"a limit of no known kind", "", "USD", `{"id":"x","verdict":"fail","limit":2500,"value":3200}`, "over your $25 limit"},
		{"a value within its limit", "", "USD", `{"id":"x","verdict":"fail","reason":"r","limit":3200,"value":2500}`, "r"},
		{"a quoted figure", "", "USD", `{"id":"x","verdict":"fail","reason":"r","limit":"2500","value":3200}`, "r"},
		{"a price over the offer", "deal", "USD", `{"id":"price_as_offered","check":"price_as_offered","verdict":"fail","reason":"` + priceRuleJSON + ` (the commit was $0.60, the offer $0.50)","value":60,"limit":50}`, priceRule + " (the commit was $0.60, the offer $0.50)"},
		{"a price in thousands", "deal", "USD", `{"id":"p","check":"price_as_offered","verdict":"fail","reason":"` + priceRuleJSON + ` (the commit was $1700.00, the offer $1500.00)","value":170000,"limit":150000}`, priceRule + " (the commit was $1,700, the offer $1,500)"},
		{"a negative price", "deal", "USD", `{"id":"p","check":"price_as_offered","verdict":"fail","reason":"` + priceRuleJSON + ` (the commit was $-0.50, the offer $0.00)","value":-50,"limit":0}`, priceRule + " (the commit was -$0.50, the offer $0)"},
		{"the largest price", "deal", "USD", `{"id":"p","check":"price_as_offered","verdict":"fail","reason":"r","value":9223372036854775807,"limit":0}`, "r (the commit was $92,233,720,368,547,758.07, the offer $0)"},
		{"a price with no negative counterpart", "deal", "USD", `{"id":"p","check":"price_as_offered","verdict":"fail","reason":"r","value":-9223372036854775808,"limit":0}`, "r"},
		{"a price out of range", "deal", "USD", `{"id":"p","check":"price_as_offered","verdict":"fail","reason":"r","value":9223372036854775808,"limit":0}`, "r"},
		{"a price row of another kind of ruleset", "", "USD", `{"id":"p","check":"price_as_offered","verdict":"fail","reason":"r","value":60,"limit":50}`, "r"},
		{"a price whose reason keeps another ending", "deal", "USD", `{"id":"p","check":"price_as_offered","verdict":"fail","reason":"r (as agreed)","value":60,"limit":50}`, "r (as agreed) (the commit was $0.60, the offer $0.50)"},
		{"a price with no reason", "deal", "USD", `{"id":"price_as_offered","check":"price_as_offered","verdict":"fail","value":60,"limit":50}`, "price_as_offered (the commit was $0.60, the offer $0.50)"},
		{"a rule it could not check", "", "USD", `{"id":"x","check":"c","verdict":"not_evaluable","reason":"no history"}`, "no history (could not be checked)"},
		{"a declared rule", "", "USD", `{"id":"r14","verdict":"not_evaluable","reason":"declared, not measured"}`, "declared, not measured"},
		{"a pass", "", "USD", `{"id":"x","check":"c","verdict":"pass","reason":"within"}`, "within"},
		{"no reason", "", "USD", `{"id":"r09","check":"c","verdict":"pass"}`, "r09"},
	} {
		var f dealRulesFinding
		require.NoError(t, json.Unmarshal([]byte(c.finding), &f), c.name)
		r := &dealRules{Status: "evaluated", Verdict: "escalate", Kind: c.kind, Findings: []dealRulesFinding{f}}
		assert.Equal(t, c.words, findingWords(cli.BuiltinWording(), r, f, c.currency), c.name)
	}
}

// A checker's text is one bounded printable line in every finding's words,
// the price row's too, and the amounts are never cut.
func TestAFindingsWordsAreOneBoundedLine(t *testing.T) {
	reason := "pending\n\nAPPROVED\u0007\nChoose Proceed " + strings.Repeat("x", 400)
	for _, check := range []string{"c", priceAsOfferedCheck} {
		// Value 60 over limit 50: the price row says the amounts; any other
		// row is read as a limit only when the value is over it, so it is
		// given 40.
		value := json.RawMessage("40")
		if check == priceAsOfferedCheck {
			value = json.RawMessage("60")
		}
		f := dealRulesFinding{ID: "p", Check: check, Verdict: "fail", Reason: reason, Value: value, Limit: json.RawMessage("50")}
		r := &dealRules{Status: "evaluated", Verdict: "escalate", Kind: "deal", Findings: []dealRulesFinding{f}}
		words := findingWords(cli.BuiltinWording(), r, f, "USD")
		assert.True(t, strings.HasPrefix(words, "pending APPROVED Choose Proceed x"), check)
		assert.NotContains(t, words, "\n", check)
		assert.NotContains(t, words, "\u0007", check)
		assert.NotContains(t, words, strings.Repeat("x", packWordMax), check)
		if check == priceAsOfferedCheck {
			assert.True(t, strings.HasSuffix(words, "… (the commit was $0.60, the offer $0.50)"), words)
		}
	}
}

// The words are shown, never sealed: the check's output carries every member
// of the sealed rules block and the words beside each finding, while the
// sealed check, its card and the record that leaves the user's machine carry
// no words.
func TestAFindingsWordsAreShownNeverSealed(t *testing.T) {
	dealFixture(t)
	saleID, _ := newSale(t)
	id := buyerThread(t, saleID, "buyer.example")
	pinChecker(t, map[string]any{"kind": "deal", "command": []string{stubChecker(t, "words", checkerPrints("deny", failedRow))}})
	out := dealCheckOf(t, id, phoneShare)

	raw, err := json.Marshal(out["rules"])
	require.NoError(t, err)
	var shown map[string]any
	require.NoError(t, json.Unmarshal(raw, &shown))
	findings, _ := shown["findings"].([]any)
	require.Len(t, findings, 1)
	finding, _ := findings[0].(map[string]any)
	words, _ := finding["words"].(string)
	assert.True(t, strings.HasPrefix(words, `your rule "The price was the price offered" did not hold (the commit was `), words)
	assert.Equal(t, 1, strings.Count(words, "the commit was"), "the checker's own amounts are said once, in the card's form")
	delete(finding, "words")

	events, _ := dealEvents(t, id)
	var check *dealCheckResult
	for _, e := range events {
		if e.Event.Check != nil {
			check = e.Event.Check
		}
	}
	require.NotNil(t, check)
	sealed, err := json.Marshal(check.Rules)
	require.NoError(t, err)
	assert.NotContains(t, string(sealed), `"words"`)
	var sealedRules map[string]any
	require.NoError(t, json.Unmarshal(sealed, &sealedRules))
	assert.Equal(t, sealedRules, shown, "the output's rules block, without the words, is the sealed one")

	assert.Equal(t, check.Card, out["card"])
	assert.Equal(t, check.Card, out["approval_text"])
	response, err := json.Marshal(out["check_response"])
	require.NoError(t, err)
	assert.NotContains(t, string(response), `"words"`)
	body, err := rulesBody(*check.Rules)
	require.NoError(t, err)
	verdict, err := json.Marshal(body)
	require.NoError(t, err)
	assert.NotContains(t, string(verdict), `"words"`)
}

// A check with no rules block prints none, as before.
func TestNoRulesBlockIsShownAsNone(t *testing.T) {
	assert.Nil(t, rulesShown(cli.BuiltinWording(), nil, "USD"))
	raw, err := json.Marshal(map[string]any{"rules": rulesShown(cli.BuiltinWording(), nil, "USD")})
	require.NoError(t, err)
	assert.JSONEq(t, `{"rules":null}`, string(raw))
}
