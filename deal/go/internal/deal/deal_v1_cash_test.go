// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

func cashArgs(dealID, amount, out string, extra ...string) []string {
	return append([]string{"settle", "--deal", dealID, "--row", "paid_as_agreed", "--payment-ref-type", xdealv1.CashType,
		"--received", amount, "--receive-fee", "0", "--status", "settled", "--out", out}, extra...)
}

// Cash received is a payee leg with no reference (actionstate#3418): two
// receipts of different amounts are two legs, and a re-run adds none.
func TestCashReceivedIsRecordedWithNoReference(t *testing.T) {
	h := agreedBoth(t, paymentOffer)
	dir := t.TempDir()
	first, second := filepath.Join(dir, "1.json"), filepath.Join(dir, "2.json")
	a := dealRun(t, cashArgs(h.dealID, "2000", first)...)
	b := dealRun(t, cashArgs(h.dealID, "4000", second)...)
	assert.NotEqual(t, a["digest"], b["digest"], "two amounts, two records")
	assert.Contains(t, v1Err(t, cashArgs(h.dealID, "100", filepath.Join(dir, "rail.json"), "--rail", "lightning")...), "runs on no rail")
	assert.Contains(t, v1Err(t, cashArgs(h.dealID, "100", filepath.Join(dir, "rail.json"), "--rail", xdealv1.RailSimulated)...), "never simulated")
	again := dealRun(t, cashArgs(h.dealID, "4000", filepath.Join(dir, "3.json"))...)
	assert.Equal(t, b["digest"], again["digest"])
	assert.Equal(t, false, again["recorded"])
	for _, file := range []string{first, second} {
		assert.Equal(t, map[string]any{"type": xdealv1.CashType, "value": ""}, legRef(t, file))
	}
}

// The same cash run again records nothing and says so; a second payment of it
// is recorded only when the call names the one it follows, and that call run
// again records nothing more (actionstate#3522).
func TestASecondCashPaymentOfTheSameAmountNeedsThePersonsYes(t *testing.T) {
	h := agreedBoth(t, paymentOffer)
	dir := t.TempDir()
	n := 0
	cash := func(amount string, extra ...string) map[string]any {
		n++
		return dealRun(t, cashArgs(h.dealID, amount, filepath.Join(dir, strconv.Itoa(n)+".json"), extra...)...)
	}
	said := func(out map[string]any) string { s, _ := out["say"].(string); return s }

	first := cash("2000")
	assert.NotContains(t, first, "recorded")
	retry := cash("2000")
	assert.Equal(t, false, retry["recorded"])
	assert.NotContains(t, retry, "status")
	assert.Equal(t, first["digest"], retry["second_payment_after"])
	assert.Regexp(t, `^Not recorded: you already recorded \$20 in cash on this deal, today at \d\d:\d\d\. If this is another \$20 payment, say so\.$`, said(retry))
	assert.FileExists(t, filepath.Join(dir, "2.json"), "the recorded leg's file, for a call that stopped before writing it")

	after := func(out map[string]any) []string { return []string{"--second-payment-after", out["digest"].(string)} }
	second := cash("2000", after(first)...)
	assert.NotContains(t, second, "recorded")
	assert.NotEqual(t, first["digest"], second["digest"])
	assert.Equal(t, second["digest"], cash("2000", after(first)...)["digest"], "the confirmed call run again")

	// Another amount in between, and a row stated since, change nothing.
	cash("3000")
	dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=not_met", "--out", filepath.Join(dir, "statement.json"))
	twice := cash("2000")
	assert.Equal(t, second["digest"], twice["digest"])
	assert.Contains(t, said(twice), "in cash twice on this deal, last today at ")

	third := cash("2000", after(second)...)
	assert.NotEqual(t, second["digest"], third["digest"])
	assert.Equal(t, second["digest"], cash("2000", after(first)...)["digest"], "the second call run again after a third")
	assert.Contains(t, said(cash("2000")), "in cash 3 times on this deal")

	out := filepath.Join(dir, "refused.json")
	assert.Contains(t, v1Err(t, cashArgs(h.dealID, "2000", out, "--statement", "paid_as_agreed=met")...), "deal statement")
	assert.Contains(t, v1Err(t, cashArgs(h.dealID, "5000", out, "--second-payment-after", first["digest"].(string))...), "no cash receipt of this amount")
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--payment-ref-type", "ln.payment_hash", "--payment-ref", v1LnHash,
		"--received", "2000", "--receive-fee", "0", "--status", "settled", "--second-payment-after", first["digest"].(string), "--out", out), "goes with cash")
	require.NoFileExists(t, out)

	// The other side takes each leg the holder's book carries, once.
	for _, file := range []string{"1.json", "3.json", "5.json", "7.json"} {
		assert.Equal(t, map[string]any{"type": xdealv1.CashType, "value": ""}, legRef(t, filepath.Join(dir, file)), file)
	}
}

// Cash takes no reference and no qualifier, is never paid under a check, and
// an empty value stays refused on a rail's type.
func TestCashIsRefusedAnywhereButABareReceipt(t *testing.T) {
	h, check := buyerChecked(t, v1LnHash)
	out := filepath.Join(t.TempDir(), "x.json")
	for _, extra := range [][]string{{"--payment-ref", "receipt 7"}, {"--payment-ref-network", "base"}, {"--payment-ref-method", "m"}, {"--payment-ref-debtor-agent", "d"}, {"--payment-ref-origin", shop}} {
		assert.Contains(t, v1Err(t, cashArgs(h.dealID, "100", out, extra...)...), "--payment-ref-type goes alone", "%v", extra)
	}
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", check, "--sent", "--payment-ref-type", xdealv1.CashType), "only on what you received")
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--check", check, "--status", "settled", "--payment-ref-type", xdealv1.CashType, "--out", out), "only on what you received")
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--payment-ref-type", "ln.payment_hash",
		"--received", "100", "--receive-fee", "0", "--status", "settled", "--out", out), "--payment-ref is required")
	require.NoFileExists(t, out)
}

// One side's cash leg is a payment with one leg, not a pair a verifier could
// not join.
func TestASingleCashLegDoesNotReadUnjoined(t *testing.T) {
	h := agreedBoth(t, paymentOffer)
	payee := filepath.Join(t.TempDir(), "payee.json")
	dealRun(t, cashArgs(h.dealID, "6000", payee)...)
	offer, err := os.ReadFile(h.offerFile)
	require.NoError(t, err)
	res, err := xdealv1.PaymentCheck(xdealv1.PaymentInput{Offer: offer, OfferDigest: h.offer, AcceptorKey: h.seller.party.signer, Row: "paid_as_agreed",
		Legs: [][]byte{readPush(t, payee).Record}})
	require.NoError(t, err)
	assert.Empty(t, res.Excluded)
	assert.Equal(t, xdealv1.ReasonNotAgreed, res.Reason, "%+v", res)
}
