// SPDX-License-Identifier: Apache-2.0

package evidencebook

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// hostParty is one holder on a host: its shelf, its cadence and a book.
type hostParty struct {
	shelf *Shelf
	c     *Cadence
	book  *Book
	n     int
}

func newHostParty(t *testing.T, seed byte) *hostParty {
	t.Helper()
	f := newShelfFixture(t)
	f.cfg.CheckpointKey = seededKey(seed)
	shelf := f.open(t)
	c, _ := newStampCadence(t, shelf)
	book := mustOpenBook(t, shelf, "deal/a")
	mustAppend(t, book, observation("a", "0"))
	ctx := context.Background()
	mustTick(t, c, tickTime)
	require.NoError(t, c.Migrate(ctx, tickTime.Add(time.Minute)))
	return &hostParty{shelf: shelf, c: c, book: book}
}

// stamp writes one more fact and a stamp, so the shelf has a new checkpoint.
func (p *hostParty) stamp(t *testing.T, at time.Time) CadenceTick {
	t.Helper()
	p.n++
	mustAppend(t, p.book, observation("a", string(rune('a'+p.n))))
	res, err := p.c.Stamp(context.Background(), at)
	require.NoError(t, err)
	return res.Tick
}

func openTestHost(t *testing.T) *StampHost {
	t.Helper()
	key, _ := testWitness()
	_ = key
	h, err := OpenStampHost(context.Background(), StampHostConfig{
		Path: filepath.Join(t.TempDir(), "host.db"), LogID: "host-stamp/0123456789abcdef", Key: seededKey(200),
		Interval: 5 * time.Minute, Jitter: time.Minute, Witnesses: testWitnesses(t),
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = h.Close() })
	return h
}

// witnessHostRequest is the counting witness: it receives one request and
// gives a genuine receipt over the host checkpoint it was sent.
func witnessHostRequest(t *testing.T, h *StampHost, req HostRequest, count *int, iat time.Time) {
	t.Helper()
	*count++
	check, err := h.RecordReceipt(context.Background(), req.Size, receiptAt(t, req.Statement, testWitnessURL, iat))
	require.NoError(t, err)
	require.Equal(t, WitnessVerified, check.State, check.Reason)
}

// join joins the party to the host and hands it the party's newest shelf
// checkpoint.
func (p *hostParty) join(t *testing.T, h *StampHost) {
	t.Helper()
	ctx := context.Background()
	keyID, logID, err := p.c.HostIdentity(ctx)
	require.NoError(t, err)
	require.NoError(t, h.Join(ctx, keyID, logID))
	require.NoError(t, p.c.HandToHost(ctx, h))
}

// adopt takes the host's proofs for this party and witnesses its ticks.
func (p *hostParty) adopt(t *testing.T, h *StampHost) []uint64 {
	t.Helper()
	ctx := context.Background()
	keyID, logID, err := p.c.HostIdentity(ctx)
	require.NoError(t, err)
	proofs, err := h.MemberProofs(ctx, keyID, logID, 0)
	require.NoError(t, err)
	done, err := p.c.AdoptHostProofs(ctx, proofs)
	require.NoError(t, err)
	return done
}

// N parties on one host make one witness request per host interval, and each
// party's stamp verifies alone, from its own receipt and chain.
func TestNPartiesOnOneHostMakeOneRequestPerInterval(t *testing.T) {
	for _, n := range []int{1, 12} {
		n := n
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			ctx := context.Background()
			h := openTestHost(t)
			parties := make([]*hostParty, n)
			for i := range parties {
				parties[i] = newHostParty(t, byte(110+i))
				parties[i].join(t, h)
			}
			requests := 0
			now := tickTime.Add(10 * time.Minute)
			for interval := 0; interval < 4; interval++ {
				for i, p := range parties {
					p.stamp(t, now.Add(time.Duration(i)*time.Second))
					require.NoError(t, p.c.HandToHost(ctx, h))
				}
				// Every party's tick tries the host: only the first one makes anything.
				for range parties {
					_, err := h.Tick(ctx, now, false)
					require.NoError(t, err)
					if req, ok, err := h.Request(ctx, now, false); err != nil {
						t.Fatal(err)
					} else if ok {
						witnessHostRequest(t, h, req, &requests, now.Add(time.Second))
					}
				}
				now = now.Add(6 * time.Minute)
			}
			assert.Equal(t, 4, requests, "one request per interval, whatever the number of parties")
			// One more interval carries the newest checkpoints.
			for _, p := range parties {
				done := p.adopt(t, h)
				assert.NotEmpty(t, done)
			}
			// Each party verifies alone: its own receipts, no other party's records.
			for i, p := range parties {
				witnessed := 0
				_ = i
				rows, err := p.shelf.db.Query(`SELECT tick FROM cadence_ticks WHERE witnessed = 1`)
				require.NoError(t, err)
				for rows.Next() {
					var tick uint64
					require.NoError(t, rows.Scan(&tick))
					got, err := p.c.Get(ctx, tick)
					require.NoError(t, err)
					receipts, err := p.c.Receipts(ctx, got.Checkpoint)
					require.NoError(t, err)
					require.Len(t, receipts, 1)
					require.NotNil(t, receipts[0].HostChain)
					check, keyID, at, ok, err := VerifyWitnessReceiptTime(got.Checkpoint, receipts[0], testWitnesses(t))
					require.NoError(t, err)
					assert.Equal(t, WitnessVerified, check.State, check.Reason)
					assert.NotEmpty(t, keyID)
					assert.True(t, ok)
					assert.False(t, at.IsZero())
					witnessed++
				}
				require.NoError(t, rows.Close())
				assert.Positive(t, witnessed)
			}
		})
	}
}

// A chain is bound to the checkpoint it covers, the tick salt, the slot and the
// host checkpoint; changing any of them fails it.
func TestAHostChainThatIsChangedFails(t *testing.T) {
	ctx := context.Background()
	h := openTestHost(t)
	p := newHostParty(t, 120)
	other := newHostParty(t, 121)
	p.join(t, h)
	other.join(t, h)
	now := tickTime.Add(10 * time.Minute)
	tick := p.stamp(t, now)
	require.NoError(t, p.c.HandToHost(ctx, h))
	require.NoError(t, other.c.HandToHost(ctx, h))
	_, err := h.Tick(ctx, now, false)
	require.NoError(t, err)
	req, ok, err := h.Request(ctx, now, false)
	require.NoError(t, err)
	require.True(t, ok)
	n := 0
	witnessHostRequest(t, h, req, &n, now)
	keyID, logID, err := p.c.HostIdentity(ctx)
	require.NoError(t, err)
	proofs, err := h.MemberProofs(ctx, keyID, logID, 0)
	require.NoError(t, err)
	require.Len(t, proofs, 1)
	good := proofs[0].Receipt
	good.HostChain = &proofs[0].Chain
	check, _, err := VerifyWitnessReceipt(tick.Checkpoint, good, testWitnesses(t))
	require.NoError(t, err)
	require.Equal(t, WitnessVerified, check.State, check.Reason)

	mutate := map[string]func(c *HostChain){
		"kind":      func(c *HostChain) { c.Kind = "parent-log-witness/v1" },
		"size":      func(c *HostChain) { c.Size++ },
		"salt":      func(c *HostChain) { c.Salt += "x" },
		"index":     func(c *HostChain) { c.Index++ },
		"path":      func(c *HostChain) { c.Path = c.Path[:31] },
		"path hash": func(c *HostChain) { c.Path[0] = hex.EncodeToString(make([]byte, 32)) },
		"tick salt": func(c *HostChain) { c.TickSalt = hex.EncodeToString(make([]byte, 32)) },
		"entry":     func(c *HostChain) { c.Parent.EntryIndex++ },
		"log id":    func(c *HostChain) { c.Parent.LogID = "host-stamp/other" },
	}
	for name, f := range mutate {
		chain := proofs[0].Chain
		chain.Path = append([]string(nil), chain.Path...)
		f(&chain)
		r := proofs[0].Receipt
		r.HostChain = &chain
		check, _, err := VerifyWitnessReceipt(tick.Checkpoint, r, testWitnesses(t))
		require.NoError(t, err, name)
		assert.Equal(t, WitnessInvalid, check.State, name)
	}
	// The chain is for this checkpoint, not another party's.
	otherTick, _, err := other.c.Last(ctx)
	require.NoError(t, err)
	check, _, err = VerifyWitnessReceipt(otherTick.Checkpoint, good, testWitnesses(t))
	require.NoError(t, err)
	assert.Equal(t, WitnessInvalid, check.State)
	// A receipt over another host checkpoint does not verify.
	r := good
	r.Receipt = receiptFor(t, tick.Checkpoint, testWitnessURL).Receipt
	check, _, err = VerifyWitnessReceipt(tick.Checkpoint, r, testWitnesses(t))
	require.NoError(t, err)
	assert.NotEqual(t, WitnessVerified, check.State)
	_ = base64.RawURLEncoding
}

// A party that stamps twice before the host ticks hands in only its newest
// checkpoint; the copy at the first one still has its own chain, through the
// head and a consistency proof.
func TestACheckpointBeforeTheHeadHasItsOwnChain(t *testing.T) {
	ctx := context.Background()
	h := openTestHost(t)
	p := newHostParty(t, 130)
	p.join(t, h)
	now := tickTime.Add(10 * time.Minute)
	first := p.stamp(t, now)
	second := p.stamp(t, now.Add(time.Second))
	require.NoError(t, p.c.HandToHost(ctx, h))
	_, err := h.Tick(ctx, now, false)
	require.NoError(t, err)
	req, ok, err := h.Request(ctx, now, false)
	require.NoError(t, err)
	require.True(t, ok)
	n := 0
	witnessHostRequest(t, h, req, &n, now)
	done := p.adopt(t, h)
	assert.Contains(t, done, first.N)
	assert.Contains(t, done, second.N)
	for _, tick := range []CadenceTick{first, second} {
		receipts, err := p.c.Receipts(ctx, tick.Checkpoint)
		require.NoError(t, err)
		require.Len(t, receipts, 1)
		check, _, err := VerifyWitnessReceipt(tick.Checkpoint, receipts[0], testWitnesses(t))
		require.NoError(t, err)
		assert.Equal(t, WitnessVerified, check.State, check.Reason)
		assert.Equal(t, tick.N == first.N, receipts[0].HostChain.Head != nil, "only the earlier checkpoint goes through the head")
	}
}

// The host takes a head only from a member, signed by its key, extending the
// last one it took.
func TestTheHostRefusesAHeadThatDoesNotContinue(t *testing.T) {
	ctx := context.Background()
	h := openTestHost(t)
	p := newHostParty(t, 131)
	p.join(t, h)
	now := tickTime.Add(10 * time.Minute)
	p.stamp(t, now)
	require.NoError(t, p.c.HandToHost(ctx, h))
	keyID, logID, err := p.c.HostIdentity(ctx)
	require.NoError(t, err)
	held, ok, err := h.LastHead(ctx, keyID, logID)
	require.NoError(t, err)
	require.True(t, ok)

	// The same head again is a no-op; a later head without its proof is refused.
	require.NoError(t, h.Hand(ctx, held, nil))
	later := p.stamp(t, now.Add(time.Second))
	assert.ErrorIs(t, h.Hand(ctx, later.Checkpoint, nil), ErrInvalid)
	// An earlier head is refused.
	first, err := p.c.Get(ctx, 1)
	require.NoError(t, err)
	assert.ErrorIs(t, h.Hand(ctx, first.Checkpoint, nil), ErrInvalid)

	// A fork: another log of the same id and key, whose proof from the head the
	// host holds does not verify.
	fork := newHostParty(t, 131)
	fork.stamp(t, now)
	fork.stamp(t, now.Add(time.Second))
	forkTick, _, err := fork.c.Last(ctx)
	require.NoError(t, err)
	older, err := checkpointFromStatement(held)
	require.NoError(t, err)
	newer, err := checkpointFromStatement(forkTick.Checkpoint)
	require.NoError(t, err)
	proof, err := fork.c.log.ProveConsistency(ctx, older, newer)
	require.NoError(t, err)
	assert.ErrorIs(t, h.Hand(ctx, forkTick.Checkpoint, &proof), ErrInvalid)

	// Not a member: another key.
	stranger := newHostParty(t, 132)
	strangerTick, _, err := stranger.c.Last(ctx)
	require.NoError(t, err)
	assert.ErrorIs(t, h.Hand(ctx, strangerTick.Checkpoint, nil), ErrInvalid)
}

// While the witness answers nothing, a host sends at most one request per
// interval, and always the same newest checkpoint; once it answers, the next
// interval sends one new checkpoint, never the backlog.
func TestAnUnansweredHostSendsOneRequestPerIntervalAndNoBacklog(t *testing.T) {
	ctx := context.Background()
	h := openTestHost(t)
	p := newHostParty(t, 133)
	p.join(t, h)
	now := tickTime.Add(10 * time.Minute)
	var sent []HostRequest
	for i := 0; i < 5; i++ {
		p.stamp(t, now)
		require.NoError(t, p.c.HandToHost(ctx, h))
		for j := 0; j < 3; j++ {
			_, err := h.Tick(ctx, now, false)
			require.NoError(t, err)
			if req, ok, err := h.Request(ctx, now, false); err != nil {
				t.Fatal(err)
			} else if ok {
				sent = append(sent, req)
			}
		}
		now = now.Add(6 * time.Minute)
	}
	require.Len(t, sent, 5, "one request per interval while nothing is answered")
	for _, r := range sent {
		assert.Equal(t, sent[0].Size, r.Size, "the one checkpoint is sent again, not later ones")
	}
	n := 0
	witnessHostRequest(t, h, sent[0], &n, now)
	p.stamp(t, now)
	require.NoError(t, p.c.HandToHost(ctx, h))
	_, err := h.Tick(ctx, now, false)
	require.NoError(t, err)
	req, ok, err := h.Request(ctx, now, false)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Greater(t, req.Size, sent[0].Size, "once answered, one new checkpoint over every entry since")
	_, ok, err = h.Request(ctx, now, false)
	require.NoError(t, err)
	assert.False(t, ok, "no second request in the interval")
	// An on-demand request is outside the schedule, and with the checkpoint
	// still unanswered it is that same one.
	again, ok, err := h.Request(ctx, now, true)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, req.Size, again.Size)
}

// A tick stored but not appended (a crash) is finished, not made twice.
func TestAHostTickStoredBeforeACrashIsFinished(t *testing.T) {
	ctx := context.Background()
	h := openTestHost(t)
	p := newHostParty(t, 134)
	p.join(t, h)
	now := tickTime.Add(10 * time.Minute)
	p.stamp(t, now)
	require.NoError(t, p.c.HandToHost(ctx, h))
	res, err := h.Tick(ctx, now, false)
	require.NoError(t, err)
	require.True(t, res.Ticked)
	// Undo the append's record: the row says it was not appended.
	_, err = h.db.Exec(`UPDATE host_ticks SET entry_seq = 0`)
	require.NoError(t, err)
	_, err = h.Tick(ctx, now, false)
	require.NoError(t, err)
	var seq uint64
	require.NoError(t, h.db.QueryRow(`SELECT entry_seq FROM host_ticks WHERE tick = 1`).Scan(&seq))
	assert.Equal(t, uint64(1), seq)
	size, err := h.log.Size(ctx)
	require.NoError(t, err)
	assert.Equal(t, uint64(1), size, "the entry is in the log once")
}

// The tree: every leaf's path folds to the root, and the root and paths hide
// how many leaves there are.
func TestAHostTreeFoldsEveryPathToItsRoot(t *testing.T) {
	seed := make([]byte, 32)
	leaves := map[uint64][]byte{}
	for _, slot := range []uint64{0, 1, 5, 1 << 20, 1<<32 - 1, 77777} {
		leaves[slot] = cadenceFillerLeaf([]byte{byte(slot)})
	}
	tree := newHostTree(seed, leaves)
	root := tree.root()
	for slot, leaf := range leaves {
		assert.Equal(t, root, cadenceFold(leaf, slot, tree.path(slot)))
	}
	single := newHostTree(seed, map[uint64][]byte{5: leaves[5]})
	assert.Len(t, single.path(5), HostDepth)
	assert.NotEqual(t, root, single.root())
	// Two seeds give two roots for the same leaves.
	assert.NotEqual(t, root, newHostTree(bytes.Repeat([]byte{1}, 32), leaves).root())
}
