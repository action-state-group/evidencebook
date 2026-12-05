package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/action-state-group/capsule-cli/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Steven's ruling (evidencebook#677, ops 6c976eb5 [muse-receipt-261]): the
// counterparty copy keeps item, amount and order number; everything else
// stays withheld. The three are sealed members of the copy's report.

// sharedReport writes a copy for audience and returns its sealed report and
// the page, after checking the copy verifies from the file alone.
func sharedReport(t *testing.T, dealID, audience string) (map[string]any, string) {
	t.Helper()
	page := filepath.Join(t.TempDir(), audience+".html")
	shareRun(t, dealID, audience, page)
	raw, err := os.ReadFile(page)
	require.NoError(t, err)
	out, err := invoke(t, "", "verify", "--bundle", page)
	require.NoError(t, err, out)
	assert.Contains(t, out, `"verdict":"VALID"`)
	return dealReportOf(embeddedBundle(t, string(raw))), string(raw)
}

func TestACounterpartyCopyOfABuyCarriesItemAndAmountPaid(t *testing.T) {
	dealFixture(t)
	dealID := openPrivateDeal(t)
	ext, html := sharedReport(t, dealID, "counterparty")
	assert.Equal(t, "sticker", ext["item"])
	assert.Equal(t, map[string]any{"minor": json.Number("627"), "currency": "USD", "kind": "paid"}, ext["amount"])
	assert.NotContains(t, ext, "order_id", "no merchant email confirms an order number")
	assertCarriesNone(t, html)
	assert.Contains(t, ext["withheld"], "place and condition details")
	assert.NotContains(t, ext["withheld"], "item, place and condition details")
	assert.Contains(t, ext["withheld"], "card and payment identifiers")
	assert.Contains(t, ext["withheld"], "home address")
	records, _ := sharedRecords(t, dealID)
	require.Len(t, records, 1)
	assert.Contains(t, records[0]["suppressed_receipt_fields"], "place and condition details")

	// The adjudicator's copy is unchanged: none of the three.
	adj, _ := sharedReport(t, dealID, "adjudicator")
	for _, k := range []string{"item", "amount", "order_id"} {
		assert.NotContains(t, adj, k)
	}
	assert.Contains(t, adj["withheld"], "item, place and condition details")
}

func TestACounterpartyCopyOfASaleCarriesTheAcceptedOffer(t *testing.T) {
	dealFixture(t)
	id := openTyped(t, sellerTyped)
	// An offer below the opening price: the copy's amount is the accepted
	// offer's, never the asking price.
	check := makeOffer(t, id, "175000")
	_, err := acceptOffer(t, id, check)
	require.NoError(t, err)
	ext, _ := sharedReport(t, id, "counterparty")
	assert.Equal(t, "example bicycle", ext["item"])
	assert.Equal(t, map[string]any{"minor": json.Number("175000"), "currency": "USD", "kind": "agreed"}, ext["amount"])
	assert.NotContains(t, ext, "order_id")
}

func TestACounterpartyCopyOfAnUnacceptedSaleNamesNoAmount(t *testing.T) {
	dealFixture(t)
	id := openTyped(t, sellerTyped)
	makeOffer(t, id, "175000")
	ext, _ := sharedReport(t, id, "counterparty")
	assert.Equal(t, "example bicycle", ext["item"], "the listing's item")
	assert.NotContains(t, ext, "amount", "nothing was agreed yet")
}

func TestACounterpartyCopyCarriesTheMerchantConfirmedOrderNumber(t *testing.T) {
	dealFixture(t)
	stubDNS(t, map[string]string{merchantSelector + "._domainkey.shop.example": merchantKeyTXT(t), dmarcName: merchantDMARC(t)})
	dealID := openMerchantDeal(t)
	dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--email", filepath.Join(merchantFixture, "confirmation.eml"))
	ext, _ := sharedReport(t, dealID, "counterparty")
	assert.Equal(t, "SE-104233", ext["order_id"])
	assert.Equal(t, "sticker pack", ext["item"])
	assert.Equal(t, map[string]any{"minor": json.Number("4800"), "currency": "USD", "kind": "paid"}, ext["amount"])

	// A second email confirming another order: the copy does not guess which.
	dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--email", filepath.Join(merchantFixture, "confirmation-2.eml"))
	ext, _ = sharedReport(t, dealID, "counterparty")
	assert.NotContains(t, ext, "order_id")

	adj, _ := sharedReport(t, dealID, "adjudicator")
	assert.NotContains(t, adj, "order_id")
}

func TestACounterpartyCopyNamesNoOrderNumberNoSignatureConfirms(t *testing.T) {
	dealFixture(t)
	// No key published for the selector: the signature cannot be checked.
	stubDNS(t, map[string]string{})
	dealID := openMerchantDeal(t)
	dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--email", filepath.Join(merchantFixture, "confirmation.eml"))
	ext, html := sharedReport(t, dealID, "counterparty")
	assert.NotContains(t, ext, "order_id")
	assertNoPrivateValue(t, html, "SE-104233")
}

func TestACounterpartyCopyNamesNoOrderNumberAnotherDomainSigned(t *testing.T) {
	dealFixture(t)
	stubDNS(t, map[string]string{merchantSelector + "._domainkey.shop.example": merchantKeyTXT(t), dmarcName: merchantDMARC(t)})
	dealID := dealRun(t, "open", "--input", writeJSON(t, `{
		"type": "purchase", "channel": "web",
		"intent": {"verbatim": "Buy the sticker pack", "allowed": ["pay"]},
		"who": {"name": "Other Shop", "domain": "other.example"},
		"terms": {"item": "sticker pack", "quantity": 1, "price_minor": 4800, "currency": "USD"},
		"recourse": {"rail": "card", "refundable": true}
	}`))["deal_id"].(string)
	dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--email", filepath.Join(merchantFixture, "confirmation.eml"))
	ext, html := sharedReport(t, dealID, "counterparty")
	assert.NotContains(t, ext, "order_id", "signed by shop.example, not the deal's counterparty")
	assertNoPrivateValue(t, html, "SE-104233")
	assert.NotContains(t, ext, "amount", "nothing was paid")
}

// An item that holds a withheld detail is left out, and the list says so;
// the copy is still written and verifies.
func TestACounterpartyCopyLeavesOutAnItemHoldingAPrivateValue(t *testing.T) {
	for name, c := range map[string]struct{ item, place string }{
		"address":            {"sticker for " + homeAddress, homeAddress},
		"address only there": {"sticker, deliver to 12 Juniper Road", ""},
		"code":               {"sticker, code " + verifyCode, homeAddress},
		"condition":          {"sticker, small tear on the corner", homeAddress},
	} {
		t.Run(name, func(t *testing.T) {
			dealFixture(t)
			open, err := json.Marshal(map[string]any{
				"type": "purchase", "channel": "web",
				"intent": map[string]any{"verbatim": "Buy it, code " + verifyCode, "allowed": []string{"pay"}},
				"who":    map[string]any{"name": shopName, "domain": "stickers.example"},
				"terms": map[string]any{"item": c.item, "price_minor": 627, "currency": "USD", "place": c.place,
					"conditions": map[string]any{"wear": "small tear on the corner"}},
				"recourse": map[string]any{"rail": "card", "refundable": true},
			})
			require.NoError(t, err)
			dealID := dealRun(t, "open", "--input", writeJSON(t, string(open)))["deal_id"].(string)
			ext, html := sharedReport(t, dealID, "counterparty")
			assert.NotContains(t, ext, "item")
			assert.Contains(t, ext["withheld"], "item, place and condition details")
			assertCarriesNone(t, html)
			assert.NotContains(t, html, "small tear")
			assert.NotContains(t, html, "Juniper")
			records, _ := sharedRecords(t, dealID)
			require.Len(t, records, 1)
			assert.Contains(t, records[0]["suppressed_receipt_fields"], "item, place and condition details", "the record says what the copy left out")
		})
	}
}

// A model number in the item is shared although the user's own words repeat
// it: the gate's needles for the item leave out what its own words give.
func TestACounterpartyCopyCarriesAnItemWithAModelNumber(t *testing.T) {
	dealFixture(t)
	dealID := dealRun(t, "open", "--input", writeJSON(t, `{
		"type": "purchase", "channel": "web",
		"intent": {"verbatim": "Buy the graphics card for me", "allowed": ["pay"]},
		"who": {"name": "Parts Shop", "domain": "parts.example"},
		"terms": {"item": "RTX 4090", "price_minor": 159900, "currency": "USD"},
		"recourse": {"rail": "card", "refundable": true}
	}`))["deal_id"].(string)
	ext, _ := sharedReport(t, dealID, "counterparty")
	assert.Equal(t, "RTX 4090", ext["item"])
}

// The gate allows the shared item as written, and only that: the same page
// with a withheld value beside it still refuses. A number the item shares
// with any other text (the user's words, a note) withholds the item, even
// when the item is exactly that number.
func TestDealShareGateAllowsOnlyTheSharedItem(t *testing.T) {
	events := plantedEvents()
	events[0].Event.Open.Terms.Item = "RTX 4090"
	assert.Equal(t, "RTX 4090", dealShareableItem(events, cli.DealAudienceCounterparty))
	assert.Equal(t, "", dealShareableItem(events, cli.DealAudienceAdjudicator))
	assert.NoError(t, dealPageGate(gatePage(t, "Item RTX 4090"), events, "RTX 4090"))
	assert.Error(t, dealPageGate(gatePage(t, "Item RTX 4090, "+homeAddress), events, "RTX 4090"))
	assert.Error(t, dealPageGate(gatePage(t, "Item RTX 4090, code "+verifyCode), events, "RTX 4090"))

	words := plantedEvents()
	words[0].Event.Open.Terms.Item = "RTX 4090"
	words[0].Event.Open.Intent.Verbatim += ", buy the RTX 4090"
	assert.Equal(t, "", dealShareableItem(words, cli.DealAudienceCounterparty), "the user's words are read as always")

	pin := plantedEvents()
	pin[0].Event.Open.Terms.Item = "4090"
	pin = append(pin, sealedEvent{Event: dealEvent{Kind: "message", Message: &dealMessage{Text: "PIN 4090"}}})
	assert.Equal(t, "", dealShareableItem(pin, cli.DealAudienceCounterparty), "an item equal to a PIN elsewhere")
}

// A later leg the fold does not start afresh names no item (an unapproved
// check's item is never the agreement), and its amount counts only its own
// payments: a return of the first merchant's payment, posted after the
// switch, does not reduce it.
func TestACounterpartyCopyOfALaterLegNamesOnlyThatLeg(t *testing.T) {
	events := []sealedEvent{
		{CapsuleID: "a", Event: dealEvent{Kind: "open", Open: &dealOpen{
			Who:   dealWho{Name: "First Shop", Domain: "first.example"},
			Terms: dealTerms{Item: "blue kettle", Currency: "USD"},
		}}},
		{CapsuleID: "b", Event: dealEvent{Kind: "act", Act: &dealAct{Action: "pay", AmountMinor: ptr(int64(3000))}}},
		{CapsuleID: "d", Event: dealEvent{Kind: "intent", Intent: &dealIntent{Who: &dealWho{Name: "Second Shop", Domain: "second.example"}}}},
	}
	assert.Equal(t, "", dealShareItemText(events))
	assert.Nil(t, dealShareAmount(events), "nothing paid on this leg")
	events = append(events,
		sealedEvent{CapsuleID: "e", Event: dealEvent{Kind: "check", Snapshot: &dealSnapshot{Action: "pay", Terms: &dealTerms{Item: "red kettle"}}}},
		sealedEvent{CapsuleID: "f", Event: dealEvent{Kind: "act", Act: &dealAct{Action: "pay", AmountMinor: ptr(int64(2500))}}},
		sealedEvent{CapsuleID: "c", Event: dealEvent{Kind: "act", Act: &dealAct{Action: "cancel", AmountMinor: ptr(int64(3000)), Direction: "in", Reverses: "b"}}},
		sealedEvent{CapsuleID: "g", Event: dealEvent{Kind: "act", Act: &dealAct{Action: "pay", AmountMinor: ptr(int64(900)), Currency: "EUR"}}},
	)
	assert.Equal(t, "", dealShareItemText(events), "an unapproved check's item is not agreed")
	assert.Equal(t, map[string]any{"minor": cli.Integer(2500), "currency": "USD", "kind": "paid"}, dealShareAmount(events))
}

// An opening with no currency takes the one the payments name, and names
// none when they disagree.
func TestACounterpartyCopysAmountTakesThePaymentsCurrency(t *testing.T) {
	events := []sealedEvent{
		{CapsuleID: "a", Event: dealEvent{Kind: "open", Open: &dealOpen{Terms: dealTerms{Item: "kettle"}}}},
		{CapsuleID: "b", Event: dealEvent{Kind: "act", Act: &dealAct{Action: "pay", AmountMinor: ptr(int64(3000)), Currency: "usd"}}},
	}
	assert.Equal(t, map[string]any{"minor": cli.Integer(3000), "currency": "USD", "kind": "paid"}, dealShareAmount(events))
	events = append(events, sealedEvent{CapsuleID: "c", Event: dealEvent{Kind: "act", Act: &dealAct{Action: "pay", AmountMinor: ptr(int64(900)), Currency: "EUR"}}})
	assert.Nil(t, dealShareAmount(events))
}

// An amount equal to a private number is left out, so the copy is still
// written; the number in prose is still refused.
func TestACounterpartyCopyLeavesOutAnAmountEqualToACode(t *testing.T) {
	events := plantedEvents()
	events[0].Event.Open.Terms.Currency = "USD"
	events = append(events, sealedEvent{CapsuleID: "b", Event: dealEvent{Kind: "act", Act: &dealAct{Action: "pay", AmountMinor: ptr(int64(739142))}}})
	assert.Nil(t, dealShareAmount(events))
	assert.Error(t, dealPageGate(gatePage(t, "code "+verifyCode), events))
}

// A seller's amount is the accepted offer's, and a commit's only when it
// rests on that acceptance: a later offer the buyer has not accepted leaves
// no amount agreed, and a later accepted one replaces the earlier commit's.
func TestACounterpartyCopyOfASaleFollowsTheAcceptedOffer(t *testing.T) {
	dealFixture(t)
	id := openTyped(t, sellerTyped)
	_, err := acceptOffer(t, id, makeOffer(t, id, "175000"))
	require.NoError(t, err)
	commitNow(t, id, "175000")
	ext, _ := sharedReport(t, id, "counterparty")
	assert.Equal(t, map[string]any{"minor": json.Number("175000"), "currency": "USD", "kind": "agreed"}, ext["amount"])

	makeOffer(t, id, "180000")
	ext, _ = sharedReport(t, id, "counterparty")
	assert.NotContains(t, ext, "amount", "the latest offer is not accepted")

	_, err = acceptOffer(t, id, makeOffer(t, id, "185000"))
	require.NoError(t, err)
	ext, _ = sharedReport(t, id, "counterparty")
	assert.Equal(t, map[string]any{"minor": json.Number("185000"), "currency": "USD", "kind": "agreed"}, ext["amount"], "not the earlier commit's")
}

// A fully returned payment names no amount paid.
func TestACounterpartyCopyNamesNoAmountForAReturnedPayment(t *testing.T) {
	events := []sealedEvent{
		{CapsuleID: "a", Event: dealEvent{Kind: "open", Open: &dealOpen{Terms: dealTerms{Item: "kettle", Currency: "USD"}}}},
		{CapsuleID: "b", Event: dealEvent{Kind: "act", Act: &dealAct{Action: "pay", AmountMinor: ptr(int64(3000))}}},
		{CapsuleID: "c", Event: dealEvent{Kind: "act", Act: &dealAct{Action: "cancel", AmountMinor: ptr(int64(3000)), Direction: "in", Reverses: "b"}}},
	}
	assert.Nil(t, dealShareAmount(events))
}
