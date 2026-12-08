// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/action-state-group/evidencebook"
	"github.com/action-state-group/evidencebook/agentact"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const capsRuleID = "r05-spending-limits"

// heldPay is a buyer's pay check the person's own per-purchase limit holds,
// with the limits file's path.
func heldPay(t *testing.T) (h *handshakeV1, check map[string]any, limits string) {
	t.Helper()
	h = everydayBuyer(t)
	limits = writeJSON(t, everydayLimits(5000, 100000))
	pinEverydayLimitsAt(t, limits)
	check = everydayPayCheck(t, h.dealID, 6000, v1LnHash)
	require.Equal(t, "pause", check["verdict"], "%v", check)
	assertCaps(t, check, "per_purchase", "fail", 5000, 6000)
	return h, check, limits
}

func rulesResultOf(t *testing.T, dealID string, check map[string]any) map[string]any {
	t.Helper()
	return dealRun(t, "rules-result", "--deal", dealID, "--check", check["check_id"].(string))
}

func claimOf(t *testing.T, out map[string]any, id string) map[string]any {
	t.Helper()
	for _, c := range out["result"].(map[string]any)["claims"].([]any) {
		if m := c.(map[string]any); m["id"] == id {
			return m
		}
	}
	require.Failf(t, "no claim", "%s in %v", id, out)
	return nil
}

func rulesBookRecords(t *testing.T, dealID, recordType string) (records []evidencebook.Record) {
	t.Helper()
	withSession(t, func(s *dealSession) {
		book, err := s.shelf.Open(t.Context(), dealRulesLogID(dealID))
		require.NoError(t, err)
		if book.Size() == 0 {
			return
		}
		records, err = book.QueryCommitted(t.Context(), evidencebook.Filter{RecordType: recordType})
		require.NoError(t, err)
	})
	return records
}

func TestRulesResultOfAHeldPayment(t *testing.T) {
	h, check, limits := heldPay(t)
	inputs := rulesBookRecords(t, h.dealID, agentact.RulesInputRecordType)
	require.Len(t, inputs, 1)
	assert.Equal(t, inputs[0].RecordID, check["rules"].(map[string]any)["rules_input"])

	// The limits change after the check: the replay reads what the check read.
	require.NoError(t, os.WriteFile(limits, []byte(everydayLimits(900000, 900000)), 0o600))
	out := rulesResultOf(t, h.dealID, check)
	assert.Equal(t, rulesResultSealed, out["status"], "%v", out)
	assert.Equal(t, dealRulesLogID(h.dealID), out["log_id"])
	assert.Contains(t, out["contract_ref"], "asg/everyday@0.3.10")
	claim := claimOf(t, out, capsRuleID)
	assert.Equal(t, "SATISFIED", claim["sufficiency"])
	assert.Equal(t, "not_met", claim["verdict"])

	again := rulesResultOf(t, h.dealID, check)
	assert.Equal(t, rulesResultExisting, again["status"])
	assert.Equal(t, out["record_id"], again["record_id"])
	assert.Len(t, rulesBookRecords(t, h.dealID, evidencebook.RecordTypeEvidenceResult), 1)
}

func TestACheckWithNoInputHasNoResult(t *testing.T) {
	t.Run("no checker", func(t *testing.T) {
		h := everydayBuyer(t)
		check := everydayPayCheck(t, h.dealID, 6000, v1LnHash)
		out := rulesResultOf(t, h.dealID, check)
		assert.Equal(t, rulesResultNone, out["status"], "%v", out)
	})
	t.Run("the input could not be sealed", func(t *testing.T) {
		old := rulesInputAppendFails
		rulesInputAppendFails = func() error { return errors.New("disk full") }
		t.Cleanup(func() { rulesInputAppendFails = old })
		h, check, _ := heldPay(t)
		assert.NotContains(t, check["rules"].(map[string]any), "rules_input")
		out := rulesResultOf(t, h.dealID, check)
		assert.Equal(t, rulesResultNone, out["status"], "%v", out)
	})
	t.Run("not a check of the deal", func(t *testing.T) {
		h, _, _ := heldPay(t)
		assert.ErrorContains(t, dealRunErr(t, "rules-result", "--deal", h.dealID, "--check", "nope"), "has no check")
	})
}

func TestRulesResultRefusesWhatDoesNotReplay(t *testing.T) {
	h, check, _ := heldPay(t)
	g := againWith(t, h)
	other := everydayPayCheck(t, g.dealID, 6000, strings.Repeat("c", 64))
	// Each deal has only its own checks and inputs.
	assert.Error(t, dealRunErr(t, "rules-result", "--deal", g.dealID, "--check", check["check_id"].(string)+"x"))
	assert.Equal(t, rulesResultSealed, rulesResultOf(t, g.dealID, other)["status"])
	assert.Equal(t, rulesResultSealed, rulesResultOf(t, h.dealID, check)["status"])
}

// A check, the person's answer, the send and an offer's cancel all complete
// while a Result of the same deal is being replayed, and while another
// writer holds the rules book's report lock.
func TestThePaymentPathDoesNotWaitOnARulesResult(t *testing.T) {
	h, check, _ := heldPay(t)
	paused, release := make(chan struct{}), make(chan struct{})
	old := rulesReplayStarts
	rulesReplayStarts = func() { close(paused); <-release }
	t.Cleanup(func() { rulesReplayStarts = old })
	p := dealProfile(t)
	done := make(chan error, 1)
	var out map[string]any
	go func() {
		var err error
		out, err = rulesResult(t.Context(), p, h.dealID, check["check_id"].(string))
		done <- err
	}()
	select {
	case <-paused:
	case err := <-done:
		t.Fatalf("the replay never started: %v", err)
	}
	start := time.Now()
	next := everydayPayCheck(t, h.dealID, 4000, strings.Repeat("d", 64))
	payOn(t, h.dealID, next)
	offer := dealRun(t, "offer", "--input", writeJSON(t, everydayOffer(h.seller.party.signer)), "--out", filepath.Join(t.TempDir(), "o.json"))
	dealRun(t, "offer", "cancel", offer["offer"].(string), "--out", filepath.Join(t.TempDir(), "c.json"))
	assert.Less(t, time.Since(start), time.Minute)
	close(release)
	require.NoError(t, <-done)
	assert.Equal(t, rulesResultSealed, out["status"])
}

func TestKeptArguments(t *testing.T) {
	dir := t.TempDir()
	limits := filepath.Join(dir, "limits.json")
	require.NoError(t, os.WriteFile(limits, []byte("{}"), 0o600))
	input := []byte(`{}`)

	got, kept := keptArguments([]string{"guard", "check", "--limits", limits}, dir, input)
	require.NotNil(t, kept)
	assert.NotEqual(t, limits, got[3])
	assert.Equal(t, []string{"guard", "check", "--limits", limits}, kept.Arguments)
	require.Len(t, kept.Files, 1)
	assert.Equal(t, "{}", string(kept.Files[0].Bytes))

	got, kept = keptArguments([]string{"guard", "check", "--limits=" + limits}, dir, input)
	require.NotNil(t, kept)
	assert.NotContains(t, got[2], limits+"\x00")
	assert.True(t, strings.HasSuffix(got[2], "named-limits.json"), got[2])

	fifo := filepath.Join(dir, "fifo")
	require.NoError(t, syscall.Mkfifo(fifo, 0o600))
	large := filepath.Join(dir, "large")
	require.NoError(t, os.WriteFile(large, make([]byte, rulesFileMax+1), 0o600))
	for name, path := range map[string]string{"a pipe": fifo, "a directory": dir, "too large": large, "missing": filepath.Join(dir, "none")} {
		original := []string{"guard", "check", "--limits", path}
		got, kept := keptArguments(original, dir, input)
		assert.Nil(t, kept, name)
		assert.Equal(t, original, got, name)
	}
	for _, original := range [][]string{nil, {"serve"}, {"guard", "check", "--unknown", "x"}} {
		got, kept := keptArguments(original, dir, input)
		assert.Nil(t, kept, fmt.Sprint(original))
		assert.Equal(t, original, got)
	}
}

func TestAPassingCheckGivesMetClaims(t *testing.T) {
	h := everydayBuyer(t)
	pinEverydayLimits(t, 7000, 100000)
	check := everydayPayCheck(t, h.dealID, 6000, v1LnHash)
	out := rulesResultOf(t, h.dealID, check)
	assert.Equal(t, "met", claimOf(t, out, capsRuleID)["verdict"], "%v", out)
}

func TestRulesResultAfterTheOfferIsCancelled(t *testing.T) {
	h, check, _ := heldPay(t)
	dealRun(t, "offer", "cancel", h.offer, "--out", filepath.Join(t.TempDir(), "cancel.json"))
	assert.Equal(t, rulesResultSealed, rulesResultOf(t, h.dealID, check)["status"])
}

// A Result committed without its checkpoint is found by the verdict it cites,
// is not replayed, and gets the checkpoint.
func TestAnExistingResultIsReturnedAndCheckpointed(t *testing.T) {
	h, check, _ := heldPay(t)
	var left evidencebook.Record
	withSession(t, func(s *dealSession) {
		events, err := s.v1StoredEvents(t.Context(), h.dealID)
		require.NoError(t, err)
		var verdict string
		for _, se := range events {
			if se.CapsuleID == check["check_id"] {
				verdict = se.Digest
			}
		}
		book, err := s.shelf.Open(t.Context(), dealRulesLogID(h.dealID))
		require.NoError(t, err)
		left, err = book.Append(t.Context(), evidencebook.Entry{RecordType: evidencebook.RecordTypeEvidenceResult, EpistemicType: evidencebook.DerivedMetric,
			SubjectRef: "left-behind", Statement: []byte(fmt.Sprintf(`{"claims":[{"evidence":[{"digest":%q}]}]}`, verdict))})
		require.NoError(t, err)
		covered, err := book.CheckpointCovers(t.Context(), left.Seq)
		require.NoError(t, err)
		require.False(t, covered)
	})
	old := rulesReplayStarts
	rulesReplayStarts = func() { t.Error("an existing Result is not replayed") }
	t.Cleanup(func() { rulesReplayStarts = old })
	out := rulesResultOf(t, h.dealID, check)
	assert.Equal(t, rulesResultExisting, out["status"])
	assert.Equal(t, left.RecordID, out["record_id"])
	withSession(t, func(s *dealSession) {
		book, err := s.shelf.Open(t.Context(), dealRulesLogID(h.dealID))
		require.NoError(t, err)
		covered, err := book.CheckpointCovers(t.Context(), left.Seq)
		require.NoError(t, err)
		assert.True(t, covered)
	})
}

// The owner's bundle of one Result discloses it and its input only, after a
// later check too; no copy of the deal carries anything of the rules book;
// and the deal's other readers answer as before.
func TestTheRulesBookStaysTheOwners(t *testing.T) {
	h, check, _ := heldPay(t)
	first := rulesResultOf(t, h.dealID, check)
	second := everydayPayCheck(t, h.dealID, 4000, strings.Repeat("d", 64))
	later := rulesResultOf(t, h.dealID, second)
	inputs := rulesBookRecords(t, h.dealID, agentact.RulesInputRecordType)
	require.Len(t, inputs, 2)

	// `deal node bundle` writes none of the shelf's own books.
	assert.ErrorContains(t, dealRunErr(t, "node", "bundle", "--book", dealRulesLogID(h.dealID), "--record", first["record_id"].(string), "--out", filepath.Join(t.TempDir(), "no.json")), "only the deal verbs write them")
	var nonces []string
	var bundle []byte
	withSession(t, func(s *dealSession) {
		book, err := s.shelf.Open(t.Context(), dealRulesLogID(h.dealID))
		require.NoError(t, err)
		for _, r := range inputs {
			payload, err := book.ResolvePayload(t.Context(), r.RecordID, r.Header.PayloadCommitments[0])
			require.NoError(t, err)
			in, err := agentact.DecodeRulesInput(payload)
			require.NoError(t, err)
			nonces = append(nonces, in.Nonce)
		}
		cp, err := book.Checkpoint(t.Context())
		require.NoError(t, err)
		made, err := book.Bundle(t.Context(), evidencebook.BundleRequest{Root: first["record_id"].(string), Payloads: evidencebook.PayloadsSelected, ClosureDepth: 1, At: &cp})
		require.NoError(t, err)
		bundle = made.JSON
	})
	verified, err := evidencebook.VerifyBundle(bundle)
	require.NoError(t, err)
	assert.True(t, verified.AnchorAuthenticated)
	shown := disclosedStrings(t, bundle)
	assert.Contains(t, shown, nonces[0])
	assert.NotContains(t, shown, nonces[1])
	assert.Contains(t, shown, inputs[0].RecordID)
	assert.NotContains(t, shown, "digest\":\""+later["result"].(map[string]any)["claims"].([]any)[0].(map[string]any)["evidence"].([]any)[1].(map[string]any)["digest"].(string))

	for _, audience := range []string{"counterparty", "audit"} {
		copied := filepath.Join(t.TempDir(), audience+".json")
		dealRun(t, "report", "--deal", h.dealID, "--share", audience, "--to", "them", "--bundle", copied)
		shown := disclosedStrings(t, mustRead(t, copied))
		for _, private := range []string{nonces[0], nonces[1], inputs[0].RecordID, first["record_id"].(string)} {
			assert.NotContains(t, shown, private, audience)
		}
	}
	listed, err := invoke(t, "", "--profile", "deal", "deal", "list")
	require.NoError(t, err, listed)
	assert.Equal(t, 1, strings.Count(listed, h.dealID), "the rules book is no deal of its own: %s", listed)
}

// disclosedStrings is every string of a JSON file, with what each base64 one
// decodes to, and again for JSON found inside.
func disclosedStrings(t *testing.T, raw []byte) string {
	t.Helper()
	var out strings.Builder
	var walk func(v any, depth int)
	walk = func(v any, depth int) {
		switch v := v.(type) {
		case map[string]any:
			for _, m := range v {
				walk(m, depth)
			}
		case []any:
			for _, m := range v {
				walk(m, depth)
			}
		case string:
			out.WriteString(v + "\n")
			if depth > 3 {
				return
			}
			inner := []byte(v)
			for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawURLEncoding, base64.RawStdEncoding} {
				if b, err := enc.DecodeString(v); err == nil && len(b) > 0 {
					inner = b
					out.Write(b)
					out.WriteString("\n")
					break
				}
			}
			var m any
			if json.Unmarshal(inner, &m) == nil {
				if s, same := m.(string); !same || s != v {
					walk(m, depth+1)
				}
			}
		}
	}
	var doc any
	require.NoError(t, json.Unmarshal(raw, &doc))
	walk(doc, 0)
	return out.String()
}
