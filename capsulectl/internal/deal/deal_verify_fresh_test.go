// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// evidencebook#1128: the file `deal offer` writes is a sent pair {record,
// agent_input}, which the core's `verify --capsule` does not read. On a deal
// profile the plugin's verify reads it as `deal receive` does.
func TestVerifyCapsuleReadsTheSentPairAnOfferWrites(t *testing.T) {
	freshProfile(t)
	file := filepath.Join(t.TempDir(), "o.json")
	offer := dealRun(t, "offer", "--input", writeJSON(t, v1OfferInput), "--out", file)

	out, err := invoke(t, "", "--profile", "deal", "verify", "--capsule", file)
	require.NoError(t, err, out)
	assert.Contains(t, out, `"verified":true`)
	assert.Contains(t, out, `"deal_id":"`+offer["deal_id"].(string)+`"`)
	assert.Contains(t, out, `"record_type":"propose"`)
}

// A sent pair whose record was changed after it was signed does not verify,
// and the verdict is the failing exit, not a clean report.
func TestVerifyCapsuleRefusesATamperedSentPair(t *testing.T) {
	freshProfile(t)
	file := filepath.Join(t.TempDir(), "o.json")
	dealRun(t, "offer", "--input", writeJSON(t, v1OfferInput), "--out", file)
	raw := string(mustRead(t, file))
	require.Contains(t, raw, `"item":"lamp"`)
	tampered := writeFile(t, "tampered.json", []byte(strings.Replace(raw, `"item":"lamp"`, `"item":"lamps"`, 1)))

	_, err := invoke(t, "", "--profile", "deal", "verify", "--capsule", tampered)
	require.Error(t, err)
	assert.ErrorContains(t, err, "does not verify")
}

// On a deal profile the core's store check has nothing to read: the cadence
// log holds no artifact records (each deal is its own log). verify with no
// input says what to run, instead of failing each cadence entry.
func TestVerifyWithNoInputOnADealProfileSaysWhatToRun(t *testing.T) {
	freshProfile(t)
	file := filepath.Join(t.TempDir(), "o.json")
	dealRun(t, "offer", "--input", writeJSON(t, v1OfferInput), "--out", file)

	out, err := invoke(t, "", "--profile", "deal", "verify")
	require.Error(t, err, out)
	assert.NotContains(t, out+err.Error(), "holds no record")
	assert.ErrorContains(t, err, "deal report --deal")
	assert.ErrorContains(t, err, "verify --bundle")
}
