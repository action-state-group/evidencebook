// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/hex"
	"path/filepath"
	"testing"
	"time"

	"github.com/action-state-group/capsule-cli/cli"
	"github.com/fxamacker/cbor/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/evidencebook/capsulectl/internal/recordkey"
)

// mldsaCOSEKey is an ML-DSA-65 key as trusted_cose_keys writes it.
func mldsaCOSEKey(t *testing.T, public []byte) string {
	t.Helper()
	mode, err := cbor.CoreDetEncOptions().EncMode()
	require.NoError(t, err)
	encoded, err := mode.Marshal(map[int]any{1: 7, 3: -49, -1: public})
	require.NoError(t, err)
	return hex.EncodeToString(encoded)
}

// trustCOSE adds keys to the current profile's trusted_cose_keys.
func trustCOSE(t *testing.T, keys ...string) {
	t.Helper()
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	p.TrustedCOSEKeys = append(p.TrustedCOSEKeys, keys...)
	require.NoError(t, cli.SaveProfile(p, true))
}

// newMLDSASide is newV1Side with a store whose records an ML-DSA-65 key
// signs, the key made before the store's first record.
func newMLDSASide(t *testing.T) (v1Side, string) {
	t.Helper()
	dealFixture(t)
	p, err := cli.LoadProfile("deal")
	require.NoError(t, err)
	public, err := recordkey.Create(filepath.Dir(p.Connection.Database))
	require.NoError(t, err)
	listed := mldsaCOSEKey(t, public)
	trustCOSE(t, listed)
	dealRun(t, "set-version", "x-deal-v1", "--migrate")
	party := thisDealParty(t)
	party.signer = hex.EncodeToString(public)
	return v1Side{party: party}, listed
}

// agreedMLDSA runs offer and both agreements between a side whose records an
// ML-DSA key signs and an Ed25519 side, the ML-DSA side offering or accepting.
func agreedMLDSA(t *testing.T, mldsaOffers bool) *handshakeV1 {
	t.Helper()
	h := &handshakeV1{}
	var key string
	if mldsaOffers {
		h.seller = newV1Side(t)
		h.buyer, key = newMLDSASide(t)
		h.seller.act(t)
		trustCOSE(t, key)
	} else {
		h.seller, key = newMLDSASide(t)
		h.buyer = newV1Side(t)
		trustCOSE(t, key)
	}
	h.buyer.act(t)
	h.offerFile = filepath.Join(t.TempDir(), "offer.json")
	res := dealRun(t, "offer", "--input", writeJSON(t, oneForum(h.seller.party.signer)), "--out", h.offerFile)
	h.dealID, h.offer = res["deal_id"].(string), res["offer"].(string)
	h.seller.act(t)
	got := dealRun(t, "receive", h.offerFile)
	require.Equal(t, "kept, and counted", got["record"], "%v", got)
	h.sellerAgree = filepath.Join(t.TempDir(), "agreement.json")
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", h.sellerAgree)
	h.buyer.act(t)
	dealRun(t, "receive", h.sellerAgree)
	h.buyerAgr = filepath.Join(t.TempDir(), "buyer-agreement.json")
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", h.buyerAgr)
	h.seller.act(t)
	dealRun(t, "receive", h.buyerAgr)
	return h
}

// A deal between an ML-DSA side and an Ed25519 side runs from the offer
// through an act and a dispute to a report each side exports and verifies,
// whichever side offers.
func TestAnMLDSADealRunsEndToEnd(t *testing.T) {
	for name, mldsaOffers := range map[string]bool{"ML-DSA offers": true, "ML-DSA accepts": false} {
		t.Run(name, func(t *testing.T) {
			h := agreedMLDSA(t, mldsaOffers)

			h.buyer.act(t)
			dispute := filepath.Join(t.TempDir(), "dispute.json")
			dealRun(t, "dispute", "--deal", h.dealID, "--row", "paid_as_agreed", "--out", dispute)
			h.seller.act(t)
			got := dealRun(t, "receive", dispute)
			assert.Equal(t, "kept, and counted", got["record"], "%v", got)
			statement := filepath.Join(t.TempDir(), "statement.json")
			dealRun(t, "statement", "--deal", h.dealID, "--statement", "paid_as_agreed=met", "--out", statement)
			h.buyer.act(t)
			dealRun(t, "receive", statement)

			for side, v := range map[string]v1Side{"buyer": h.buyer, "seller": h.seller} {
				v.act(t)
				clockAt(t, cli.Clock().Add(72*time.Hour))
				require.Equal(t, "ticked", dealRun(t, "tick")["state"], side)
				pair := filepath.Join(t.TempDir(), "report.json")
				sealed := dealRun(t, "report", "--deal", h.dealID, "--read-only=false", "--out", pair)
				require.NotEmpty(t, sealed["sealed_report"], side)
				bundle := filepath.Join(t.TempDir(), "bundle.json")
				dealRun(t, "report", "--deal", h.dealID, "--bundle", bundle)
				out, err := invoke(t, "", "--profile", "deal", "verify", "--bundle", bundle)
				require.NoError(t, err, "%s: %s", side, out)
				assert.Contains(t, out, `"verdict":"VALID"`, side)
			}
		})
	}
}
