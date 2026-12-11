// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/action-state-group/capsule-cli/cli"
	emit "github.com/action-state-group/capsule-emit/go"
	"github.com/action-state-group/capsule-emit/go/artifact"
	"github.com/fxamacker/cbor/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mldsaRecord is a record signed with the ML-DSA-65 key of seed, and that
// key as a profile's trusted_cose_keys writes it.
func mldsaRecord(t *testing.T, seed byte) (artifact.Record, string) {
	t.Helper()
	key, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), bytes.Repeat([]byte{seed}, mldsa.PrivateKeySize))
	require.NoError(t, err)
	identity, err := emit.NewMLDSA65SigningIdentity(key)
	require.NoError(t, err)
	sealed, err := emit.Seal(emit.SealInput{
		Capsule: emit.Input{ActionID: "deal-1", ActionType: emit.ActionTypeFYI, Operator: "op", Developer: "dev",
			Timestamp: time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)},
		Payload: json.RawMessage(`{"a":1}`), Identity: identity,
	})
	require.NoError(t, err)
	mode, err := cbor.CoreDetEncOptions().EncMode()
	require.NoError(t, err)
	// COSE_Key (RFC 9964): kty AKP, alg ML-DSA-65, pub.
	encoded, err := mode.Marshal(map[int]any{1: 7, 3: -49, -1: key.PublicKey().Bytes()})
	require.NoError(t, err)
	return artifact.Record{CapsuleID: sealed.CapsuleID, Capsule: sealed.Payload, ProducerEnvelope: sealed.Envelope}, hex.EncodeToString(encoded)
}

// The deal store's originals take a record signed with an ML-DSA key the
// profile lists in trusted_cose_keys, and no other.
func TestDealOriginalsTrustListedMLDSAKeys(t *testing.T) {
	record, listed := mldsaRecord(t, 7)
	_, other := mldsaRecord(t, 8)
	public, _, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	for name, c := range map[string]struct {
		keys    []string
		trusted bool
	}{
		"the signer's key": {[]string{listed}, true},
		"another key":      {[]string{other}, false},
		"none listed":      {nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "deal.db"))
			require.NoError(t, err)
			t.Cleanup(func() { assert.NoError(t, db.Close()) })
			p := cli.Profile{Name: "d", Type: "sqlite", Namespace: "deal", TrustedCOSEKeys: c.keys}
			store, err := dealOriginals(p, db, []ed25519.PublicKey{public})
			require.NoError(t, err)
			require.NoError(t, store.Init(t.Context()))
			err = store.Put(t.Context(), record)
			if !c.trusted {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			got, err := store.Get(t.Context(), record.CapsuleID)
			require.NoError(t, err)
			assert.Equal(t, record.ProducerEnvelope, got.ProducerEnvelope)
		})
	}
}

func TestDealOriginalsRefuseAMalformedCOSEKey(t *testing.T) {
	_, err := dealOriginals(cli.Profile{Type: "sqlite", Namespace: "deal", TrustedCOSEKeys: []string{"zz"}}, nil, nil)
	assert.ErrorContains(t, err, "trusted COSE keys")
}
