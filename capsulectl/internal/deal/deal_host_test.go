package deal

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/action-state-group/agent-action-capsule/go/witness"
	"github.com/action-state-group/capsule-cli/cli"
	"github.com/action-state-group/checkpointed-local-log/go/checkpoint"
	"github.com/action-state-group/evidencebook"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const hostTestWitness = "https://host-witness.test"

// hostWitness stands in for the host's witness: it counts the requests it gets
// and gives a genuine receipt over each checkpoint it is sent.
func hostWitness(t *testing.T) (ed25519.PublicKey, *atomic.Int64) {
	t.Helper()
	_, key, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	var n atomic.Int64
	old := dealSendToHostWitness
	dealSendToHostWitness = func(_ context.Context, hs hostSettings, statement []byte) (evidencebook.WitnessReceipt, error) {
		n.Add(1)
		record, err := checkpoint.ParseRecord(statement)
		require.NoError(t, err)
		entry, err := record.EntryHash()
		require.NoError(t, err)
		return evidencebook.WitnessReceipt{TSURL: hs.Endpoint, EntryHash: hex.EncodeToString(entry),
			Receipt: mintReceiptAt(t, entry, key, cli.DealClock()), TreeSize: 1}, nil
	}
	t.Cleanup(func() { dealSendToHostWitness = old })
	return key.Public().(ed25519.PublicKey), &n
}

// Profiles that joined one host make one request per host interval to the
// host's witness, however many there are, and each holds a verifying proof of
// its own.
func TestProfilesOnOneHostMakeOneRequestPerInterval(t *testing.T) {
	for _, n := range []int{1, 4} {
		n := n
		t.Run(string(rune('0'+n)), func(t *testing.T) {
			dealTestEnv(t, t.TempDir())
			now := clockAt(t, time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC))
			witnessKey, requests := hostWitness(t)
			hostDir := filepath.Join(t.TempDir(), "host")
			out, err := invoke(t, "", "deal", "host", "init", "--dir", hostDir, "--witness-url", hostTestWitness, "--witness-key", hex.EncodeToString(witnessKey), "--interval", "5m", "--jitter", "1m")
			require.NoError(t, err, out)
			names := make([]string, n)
			for i := range names {
				names[i] = "p" + string(rune('a'+i))
				out, err := invoke(t, "", "deal", "init", "--profile", names[i], "--dir", filepath.Join(t.TempDir(), names[i]), "--no-witness", "--materiality", neutralMateriality)
				require.NoError(t, err, out)
				// Joining names the witness; without accepting it nothing changes.
				out, err = invoke(t, "", "--profile", names[i], "deal", "host", "join", "--host-dir", hostDir)
				require.Error(t, err)
				assert.Contains(t, out+err.Error(), hostTestWitness)
				out, err = invoke(t, "", "--profile", names[i], "deal", "host", "join", "--host-dir", hostDir, "--accept-witness", hostTestWitness)
				require.NoError(t, err, out)
			}
			const intervals = 4
			for i := 0; i < intervals; i++ {
				*now = now.Add(6 * time.Minute)
				for _, name := range names {
					out, err := invoke(t, "", "--profile", name, "deal", "tick")
					require.NoError(t, err, out)
					assert.Contains(t, out, `"witness":"host"`)
					assert.Contains(t, out, `"delivered_ticks":[`, "a list, as a tick on the profile's own witness gives")
				}
			}
			assert.LessOrEqual(t, requests.Load(), int64(intervals), "at most one request per host interval, whatever the number of profiles")
			assert.Positive(t, requests.Load())
			// One more round takes the proofs of the last request.
			for _, name := range names {
				out, err := invoke(t, "", "--profile", name, "deal", "tick")
				require.NoError(t, err, out)
			}
			for _, name := range names {
				p, err := cli.LoadProfile(name)
				require.NoError(t, err)
				s, err := openDealSession(t.Context(), p)
				require.NoError(t, err)
				c, _, err := s.cadenceOf(t.Context())
				require.NoError(t, err)
				tick, ok, err := c.Last(t.Context())
				require.NoError(t, err)
				require.True(t, ok)
				witnessed := 0
				for k := uint64(1); k <= tick.N; k++ {
					got, err := c.Get(t.Context(), k)
					require.NoError(t, err)
					if !got.Witnessed {
						continue
					}
					receipts, err := c.Receipts(t.Context(), got.Checkpoint)
					require.NoError(t, err)
					require.Len(t, receipts, 1)
					require.NotNil(t, receipts[0].HostChain, "a member's receipt is over the host's checkpoint")
					dir, err := witness.ParseDirectory([]byte(`{"witnesses":[{"name":"host witness","endpoint":"` + hostTestWitness + `","key_ids":["` + hex.EncodeToString(witnessKey) + `"]}]}`))
					require.NoError(t, err)
					check, _, err := evidencebook.VerifyWitnessReceipt(got.Checkpoint, receipts[0], dir)
					require.NoError(t, err)
					assert.Equal(t, evidencebook.WitnessVerified, check.State, check.Reason)
					witnessed++
				}
				assert.Positive(t, witnessed, "%s has a witnessed stamp through the host", name)
				require.NoError(t, s.close())
			}
		})
	}
}

// A profile that did not join stamps as before: no host is involved.
func TestAProfileThatDidNotJoinHasNoHost(t *testing.T) {
	dealTestEnv(t, t.TempDir())
	out, err := invoke(t, "", "deal", "init", "--profile", "solo", "--dir", filepath.Join(t.TempDir(), "solo"), "--no-witness", "--materiality", neutralMateriality)
	require.NoError(t, err, out)
	p, err := cli.LoadProfile("solo")
	require.NoError(t, err)
	dir, err := joinedHost(p)
	require.NoError(t, err)
	assert.Empty(t, dir)
}

func TestHostInitNeedsAWitness(t *testing.T) {
	dealTestEnv(t, t.TempDir())
	_, err := invoke(t, "", "deal", "host", "init", "--dir", filepath.Join(t.TempDir(), "h"))
	require.Error(t, err)
	_, err = invoke(t, "", "deal", "host", "init", "--dir", filepath.Join(t.TempDir(), "h"), "--witness-url", "http://insecure.test", "--witness-key", hex.EncodeToString(make([]byte, 32)))
	require.Error(t, err, "a witness must be HTTPS")
}

// Runs of many profiles at once, as a scheduler starts them, still make one
// request per host interval: the host's lock lets one at a time cut the tick
// and claim the request.
func TestProfilesTickingAtOnceMakeOneRequestPerInterval(t *testing.T) {
	dealTestEnv(t, t.TempDir())
	now := clockAt(t, time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC))
	witnessKey, requests := hostWitness(t)
	hostDir := filepath.Join(t.TempDir(), "host")
	out, err := invoke(t, "", "deal", "host", "init", "--dir", hostDir, "--witness-url", hostTestWitness, "--witness-key", hex.EncodeToString(witnessKey))
	require.NoError(t, err, out)
	names := []string{"pa", "pb", "pc", "pd", "pe", "pf"}
	for _, name := range names {
		out, err := invoke(t, "", "deal", "init", "--profile", name, "--dir", filepath.Join(t.TempDir(), name), "--no-witness", "--materiality", neutralMateriality)
		require.NoError(t, err, out)
		out, err = invoke(t, "", "--profile", name, "deal", "host", "join", "--host-dir", hostDir, "--accept-witness", hostTestWitness)
		require.NoError(t, err, out)
	}
	const intervals = 3
	for i := 0; i < intervals; i++ {
		*now = now.Add(6 * time.Minute)
		var wg sync.WaitGroup
		for _, name := range names {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if out, err := invoke(t, "", "--profile", name, "deal", "tick"); err != nil {
					t.Errorf("%s: %v: %s", name, err, out)
				}
			}()
		}
		wg.Wait()
	}
	assert.LessOrEqual(t, requests.Load(), int64(intervals))
	assert.Positive(t, requests.Load())
}
