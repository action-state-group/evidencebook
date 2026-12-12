package deal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/action-state-group/evidencebook/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An --out file that already exists with other contents is refused in plain
// words naming the file, and is left as it was; the offer sealed by the refused
// run is the one a later ask writes.
func TestOfferOutOnAnExistingFileSaysSo(t *testing.T) {
	h := &handshakeV1{seller: newV1Side(t), buyer: newV1Side(t)}
	input := writeJSON(t, offerTo(h.seller.party.signer))
	file := filepath.Join(t.TempDir(), "offer.json")
	require.NoError(t, os.WriteFile(file, []byte("not an offer\n"), 0o600))

	_, err := invoke(t, "", "--profile", "deal", "deal", "offer", "--input", input, "--out", file)
	require.Error(t, err)
	assert.Contains(t, err.Error(), file)
	assert.Contains(t, err.Error(), "already exists")
	got, rerr := os.ReadFile(file)
	require.NoError(t, rerr)
	assert.Equal(t, "not an offer\n", string(got), "the existing file is untouched")

	// An existing file that cannot be read is refused the same way.
	locked := filepath.Join(t.TempDir(), "locked.json")
	require.NoError(t, os.WriteFile(locked, []byte("x"), 0o200))
	_, err = invoke(t, "", "--profile", "deal", "deal", "offer", "--input", input, "--out", locked)
	require.Error(t, err)
	assert.Contains(t, err.Error(), locked)
	assert.Contains(t, err.Error(), "already exists")

	// The record is sealed but not delivered, so asking again with a new name
	// writes that same offer: none is sealed twice.
	fresh := filepath.Join(t.TempDir(), "fresh.json")
	res := dealRun(t, "offer", "--input", input, "--out", fresh)
	raw, rerr := os.ReadFile(fresh)
	require.NoError(t, rerr)
	_, verr := xdealv1.VerifySent(raw, nil)
	require.NoError(t, verr)
	withSession(t, func(s *dealSession) {
		var n int
		require.NoError(t, s.db.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM deal_sent WHERE kind=?`, xdealv1.TypePropose).Scan(&n))
		assert.Equal(t, 1, n, "one offer sealed, for %v", res["offer"])
	})
}
