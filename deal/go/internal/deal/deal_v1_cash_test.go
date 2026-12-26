// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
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
	confirmed := cash("2000", after(first)...)
	assert.Equal(t, second["digest"], confirmed["digest"], "the confirmed call run again")
	assert.NotContains(t, confirmed, "recorded", "the payment the yes named is recorded")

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
	assertCashSaid(t, "Not recorded: this cash is already on the deal. Your statement about it was not added. If you want it added, say so.",
		cashArgs(h.dealID, "2000", out, "--statement", "paid_as_agreed=met"))
	assert.Contains(t, v1Err(t, cashArgs(h.dealID, "5000", out, "--second-payment-after", first["digest"].(string))...), "no cash receipt of this amount")
	assert.Contains(t, v1Err(t, "settle", "--deal", h.dealID, "--payment-ref-type", "ln.payment_hash", "--payment-ref", v1LnHash,
		"--received", "2000", "--receive-fee", "0", "--status", "settled", "--second-payment-after", first["digest"].(string), "--out", out), "goes with a settled cash receipt")
	require.NoFileExists(t, out)

	// The other side takes each leg the holder's book carries, once.
	for _, file := range []string{"1.json", "3.json", "5.json", "7.json"} {
		assert.Equal(t, map[string]any{"type": xdealv1.CashType, "value": ""}, legRef(t, filepath.Join(dir, file)), file)
	}
}

// A pending or failed cash receipt is retried as any leg is.
func TestCashNotYetSettledIsRetriedPlainly(t *testing.T) {
	h := agreedBoth(t, paymentOffer)
	dir := t.TempDir()
	for _, status := range []string{"pending", "failed"} {
		args := func(out string) []string {
			return []string{"settle", "--deal", h.dealID, "--row", "paid_as_agreed", "--payment-ref-type", xdealv1.CashType,
				"--received", "700", "--receive-fee", "0", "--status", status, "--out", filepath.Join(dir, status+out)}
		}
		first := dealRun(t, args("1.json")...)
		again := dealRun(t, args("2.json")...)
		assert.Equal(t, first["digest"], again["digest"], status)
		assert.NotContains(t, again, "recorded", status)
		assert.Contains(t, v1Err(t, append(args("3.json"), "--second-payment-after", first["digest"].(string))...), "settled cash receipt", status)
	}
}

// A second payment later corrected to failed is not counted, its confirmed
// call run again records nothing more, and a new one is asked about and
// recorded.
func TestACorrectedSecondCashPaymentIsNotRecordedTwice(t *testing.T) {
	h := agreedBoth(t, paymentOffer)
	dir := t.TempDir()
	n := 0
	cash := func(extra ...string) map[string]any {
		n++
		return dealRun(t, cashArgs(h.dealID, "2000", filepath.Join(dir, strconv.Itoa(n)+".json"), extra...)...)
	}
	first := cash()
	second := cash("--second-payment-after", first["digest"].(string))
	dealRun(t, "settle", "--deal", h.dealID, "--row", "paid_as_agreed", "--payment-ref-type", xdealv1.CashType, "--received", "2000",
		"--receive-fee", "0", "--status", "failed", "--supersedes", second["digest"].(string), "--out", filepath.Join(dir, "failed.json"))
	assert.Contains(t, v1Err(t, cashArgs(h.dealID, "2000", filepath.Join(dir, "stale.json"), "--second-payment-after", first["digest"].(string))...), "later corrected. If this is another payment, say so.")
	require.NoFileExists(t, filepath.Join(dir, "stale.json"))
	assertCashSaid(t, "Not recorded: you already recorded this cash, and that record was later corrected. If this is another payment, say so.",
		cashArgs(h.dealID, "2000", filepath.Join(dir, "stale.json"), "--second-payment-after", first["digest"].(string)))
	asked := cash()
	assert.Equal(t, false, asked["recorded"])
	assert.NotContains(t, asked["say"], "twice")
	third := cash("--second-payment-after", asked["second_payment_after"].(string))
	assert.NotContains(t, third, "recorded")
	assert.NotEqual(t, second["digest"], third["digest"])
}

// Cash pending and then settled is money received: the same amount again is
// asked about.
func TestCashSettledAfterPendingIsAskedAbout(t *testing.T) {
	h := agreedBoth(t, paymentOffer)
	dir := t.TempDir()
	args := func(status, out string, extra ...string) []string {
		return append([]string{"settle", "--deal", h.dealID, "--row", "paid_as_agreed", "--payment-ref-type", xdealv1.CashType,
			"--received", "2000", "--receive-fee", "0", "--status", status, "--out", filepath.Join(dir, out)}, extra...)
	}
	pending := dealRun(t, args("pending", "1.json")...)
	dealRun(t, args("settled", "2.json", "--supersedes", pending["digest"].(string))...)
	asked := dealRun(t, args("settled", "3.json")...)
	assert.Equal(t, false, asked["recorded"])
}

// A repeat may leave out a mark the recorded receipt carries, never add one.
func TestARepeatedCashReceiptAddsNoMark(t *testing.T) {
	h := agreedBoth(t, func(key string) string {
		return strings.Replace(paymentOffer(key), `"named": {}`,
			`"named": {"paid": {"side": "seller", "latest": "2099-12-01T00:00:00Z"}, "kept": {"side": "seller", "latest": "2099-12-01T00:00:00Z"}}`, 1)
	})
	dir := t.TempDir()
	first := dealRun(t, cashArgs(h.dealID, "2000", filepath.Join(dir, "1.json"), "--mark", "paid")...)
	bare := dealRun(t, cashArgs(h.dealID, "2000", filepath.Join(dir, "2.json"))...)
	assert.Equal(t, first["digest"], bare["digest"])
	refused := v1Err(t, cashArgs(h.dealID, "2000", filepath.Join(dir, "3.json"), "--mark", "kept")...)
	assert.Contains(t, refused, `Not recorded: this cash is already on the deal, marked "paid". The mark was not changed to "kept".`)

	assertCashSaid(t, `Not recorded: this cash is already on the deal, marked "paid". The mark was not changed to "kept". If you want the mark changed, or this is another $20 payment, say so.`,
		cashArgs(h.dealID, "2000", filepath.Join(dir, "3.json"), "--mark", "kept"))

	// The command the refusal gives corrects the mark and records no second
	// payment.
	_, command, _ := strings.Cut(refused, "correct it with `deal ")
	command, _, _ = strings.Cut(command, "`")
	args := strings.Fields(strings.Replace(command, "NEW-FILE", filepath.Join(dir, "4.json"), 1))
	fixed := dealRun(t, args...)
	assert.NotContains(t, fixed, "recorded")
	assert.NotEqual(t, first["digest"], fixed["digest"])
	asked := dealRun(t, cashArgs(h.dealID, "2000", filepath.Join(dir, "5.json"), "--mark", "kept")...)
	assert.Equal(t, fixed["digest"], asked["digest"])
	assert.NotContains(t, asked["say"], "twice")

	// A first receipt with no mark.
	cash := dealRun(t, cashArgs(h.dealID, "3000", filepath.Join(dir, "6.json"))...)
	assert.NotContains(t, cash, "recorded")
	assert.Contains(t, v1Err(t, cashArgs(h.dealID, "3000", filepath.Join(dir, "7.json"), "--mark", "kept")...),
		`with no mark. The mark "kept" was not added.`)
	assertCashSaid(t, `Not recorded: this cash is already on the deal with no mark. The mark "kept" was not added. If you want it added, or this is another $30 payment, say so.`,
		cashArgs(h.dealID, "3000", filepath.Join(dir, "7.json"), "--mark", "kept"))
}

// The correction command keeps what the refused call carried, and the money
// is said in the recorded leg's currency.
func TestTheCashMarkCorrectionKeepsTheCall(t *testing.T) {
	said := cashMarkRefusal(settleIn{dealID: "deal-1", row: "paid_as_agreed", remedyRow: "item_delivered", status: "settled",
		received: 2000, statements: []string{"paid_as_agreed=met"}, marks: []string{"kept"}}, "paid\x00sent", "kept", "abc", "JPY")
	assert.Contains(t, said, `marked "paid", "sent". The mark was not changed to "kept". If you want the mark changed, or this is another `+spokenMoney(2000, "JPY")+" payment")
	assert.Contains(t, said, "--remedy-row item_delivered --statement paid_as_agreed=met --mark kept --supersedes abc --out NEW-FILE`")
}

func TestCashSaidWhenItWasRecorded(t *testing.T) {
	pack := cli.BuiltinWording()
	now := time.Date(2026, 12, 26, 15, 0, 0, 0, time.Local)
	assert.Equal(t, "today at 14:02", cashWhen(pack, now.Add(-58*time.Minute), now))
	assert.Equal(t, "on Dec 25, 2026 at 14:02", cashWhen(pack, now.Add(-24*time.Hour-58*time.Minute), now))
}

// assertCashSaid runs a refused cash receipt and checks what the person is
// told: the refusal's own sentence, marked as not recorded.
func assertCashSaid(t *testing.T, want string, args []string) {
	t.Helper()
	stdout, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, args...)...)
	require.Error(t, err)
	var out map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &out), stdout)
	assert.Equal(t, want, out["say"])
	assert.Equal(t, false, out["recorded"])
	assert.Contains(t, out["error"], "Not recorded:")
	if strings.Contains(want, "mark") {
		assert.Contains(t, out["error"], "--supersedes", "the agent's command")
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
