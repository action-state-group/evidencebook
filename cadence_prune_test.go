// SPDX-License-Identifier: Apache-2.0

package evidencebook

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// leafCopies is the ticks (by number) whose leaf for logID still holds the
// statement copy.
func leafCopies(t *testing.T, c *Cadence, logID string) []uint64 {
	t.Helper()
	last, ok, err := c.Last(context.Background())
	require.NoError(t, err)
	require.True(t, ok)
	var out []uint64
	for n := uint64(1); n <= last.N; n++ {
		tick, err := c.Get(context.Background(), n)
		require.NoError(t, err)
		if tick.Leaves.Stamp == nil && tick.Leaves.Deals[logID].Statement != "" {
			out = append(out, n)
		}
	}
	return out
}

// restoreUnpruned makes the file what a build before #1356 wrote: every tree
// tick carries the statement copy of every leaf, and there is no marker. The
// copy is the same bytes in every tick that carries a checkpoint, so it is
// taken from the one tick that still holds it.
func restoreUnpruned(t *testing.T, shelf *Shelf) {
	t.Helper()
	rows, err := shelf.db.Query(`SELECT tick, leaves FROM cadence_ticks ORDER BY tick`)
	require.NoError(t, err)
	type row struct {
		n      uint64
		leaves TickLeaves
	}
	var all []row
	held := map[string]string{} // log id + checkpoint sha -> statement
	for rows.Next() {
		var r row
		var text string
		require.NoError(t, rows.Scan(&r.n, &text))
		require.NoError(t, json.Unmarshal([]byte(text), &r.leaves))
		for id, leaf := range r.leaves.Deals {
			if leaf.Statement != "" {
				held[id+"/"+leaf.CheckpointSHA256] = leaf.Statement
			}
		}
		all = append(all, r)
	}
	require.NoError(t, rows.Err())
	require.NoError(t, rows.Close())
	for _, r := range all {
		if r.leaves.Stamp != nil {
			continue
		}
		for id, leaf := range r.leaves.Deals {
			leaf.Statement = held[id+"/"+leaf.CheckpointSHA256]
			r.leaves.Deals[id] = leaf
		}
		encoded, err := json.Marshal(r.leaves)
		require.NoError(t, err)
		_, err = shelf.db.Exec(`UPDATE cadence_ticks SET leaves = ? WHERE tick = ?`, string(encoded), r.n)
		require.NoError(t, err)
	}
	_, err = shelf.db.Exec(`DELETE FROM shelf_prune`)
	require.NoError(t, err)
}

func inEffect(t *testing.T, s *Shelf) bool {
	t.Helper()
	ok, err := s.PruningInEffect(context.Background())
	require.NoError(t, err)
	return ok
}

// A deal whose log does not grow carries the same checkpoint in every tick:
// once a newer tick's receipt names it, the older ticks' copies go, the named
// one stays, and the chain proof of the checkpoint is unchanged.
func TestAWitnessedTickPrunesTheCopiesItSupersedes(t *testing.T) {
	ctx := context.Background()
	shelf := newShelfFixture(t).open(t)
	c, _ := newCadence(t, shelf)
	require.True(t, inEffect(t, shelf), "a new shelf has nothing to drain")
	a := mustOpenBook(t, shelf, "deal/a")
	mustAppend(t, a, observation("s", "1"))
	now := tickTime
	var ticks []CadenceTick
	for i := 0; i < 4; i++ {
		tick := mustTick(t, c, now)
		ticks = append(ticks, tick)
		now = tick.DueNext
		want := 2 // the previous tick holds the name; this tick keeps its own copy until a receipt names it
		if i == 0 {
			want = 1
		}
		assert.Equal(t, want, len(leafCopies(t, c, "deal/a")), "an unwitnessed tick keeps its copy")
		mustWitness(t, c, tick.N)
		assert.Equal(t, []uint64{tick.N}, leafCopies(t, c, "deal/a"), "the newest witnessed tick holds the one copy")
	}
	statement := ticks[3].Leaves.Deals["deal/a"].Statement
	require.NotEmpty(t, statement)
	got, err := c.Chain(ctx, mustDecode(t, statement))
	require.NoError(t, err)
	assert.Equal(t, "all", got["extent"])
	// The tree root of every pruned tick is unchanged: its leaf commits to the digest.
	for _, tick := range ticks {
		again, err := c.Get(ctx, tick.N)
		require.NoError(t, err)
		root, _, err := again.Leaves.Tree(again.Leaves.FillerIndex)
		require.NoError(t, err)
		want, _, err := tick.Leaves.Tree(tick.Leaves.FillerIndex)
		require.NoError(t, err)
		assert.Equal(t, want, root)
	}
}

// A receipt that arrives late for an older tick, after a newer tick holds the
// name, prunes that older tick's own copy and leaves the named one.
func TestALateReceiptPrunesItsOwnCopy(t *testing.T) {
	shelf := newShelfFixture(t).open(t)
	c, _ := newCadence(t, shelf)
	a := mustOpenBook(t, shelf, "deal/a")
	mustAppend(t, a, observation("s", "1"))
	now := tickTime
	var ticks []CadenceTick
	for i := 0; i < 3; i++ {
		tick := mustTick(t, c, now)
		ticks = append(ticks, tick)
		now = tick.DueNext
	}
	mustWitness(t, c, ticks[2].N)
	assert.Equal(t, []uint64{1, 2, 3}, leafCopies(t, c, "deal/a"), "unwitnessed ticks 1 and 2 keep their copies")
	mustWitness(t, c, ticks[0].N)
	assert.Equal(t, []uint64{2, 3}, leafCopies(t, c, "deal/a"))
	mustWitness(t, c, ticks[1].N)
	assert.Equal(t, []uint64{3}, leafCopies(t, c, "deal/a"))
}

// A tick whose checkpoint no receipt has verified keeps its copy: the receipt
// that arrives later names that tick and needs it.
func TestAnUnwitnessedCheckpointKeepsItsCopy(t *testing.T) {
	shelf := newShelfFixture(t).open(t)
	c, _ := newCadence(t, shelf)
	a := mustOpenBook(t, shelf, "deal/a")
	mustAppend(t, a, observation("s", "1"))
	now := tickTime
	for i := 0; i < 3; i++ {
		tick := mustTick(t, c, now)
		now = tick.DueNext
	}
	assert.Equal(t, []uint64{1, 2, 3}, leafCopies(t, c, "deal/a"))
	assert.True(t, inEffect(t, shelf), "no backlog: ticks written by this build are pruned as receipts arrive")
}

// A file written before the rule is drained through the write path, a batch
// per write, and proofs and witness times read the same before and after.
func TestAnExistingShelfIsPrunedThroughItsWritePath(t *testing.T) {
	ctx := context.Background()
	f := newShelfFixture(t)
	shelf := f.open(t)
	c, _ := newCadence(t, shelf)
	a := mustOpenBook(t, shelf, "deal/a")
	first := mustAppend(t, a, observation("s", "1"))
	now := tickTime
	const ticks = pruneBatch*2 + 10
	var last CadenceTick
	for i := 0; i < ticks; i++ {
		last = mustTick(t, c, now)
		now = last.DueNext
		mustWitness(t, c, last.N)
	}
	mustAppend(t, a, observation("s", "2"))
	later, err := a.Checkpoint(ctx)
	require.NoError(t, err)
	grown := mustTick(t, c, now)
	now = grown.DueNext
	mustWitness(t, c, grown.N)
	early := mustDecode(t, last.Leaves.Deals["deal/a"].Statement)

	restoreUnpruned(t, shelf)
	require.NoError(t, shelf.Release())
	shelf = f.open(t)
	c, _ = newCadence(t, shelf)
	require.Equal(t, ticks+1, len(leafCopies(t, c, "deal/a")), "the file holds every copy as an older build wrote it")
	assert.False(t, inEffect(t, shelf), "a file with a backlog is not pruned yet")

	proofs := func() string {
		out := map[string]any{}
		for name, statement := range map[string][]byte{"early": early, "later": later.Statement} {
			chain, err := c.Chain(ctx, statement)
			require.NoError(t, err)
			out[name] = chain
		}
		for _, p := range []uint64{1, 2} {
			at, ok, err := shelf.RecordTime(ctx, "deal/a", p, []string{testWitnessURL})
			require.NoError(t, err)
			out[fmt.Sprint("time", p)] = []any{at, ok}
		}
		encoded, err := json.Marshal(out)
		require.NoError(t, err)
		return string(encoded)
	}
	before := proofs()
	_ = first

	// Each write drains one batch: the first writes leave the file unpruned,
	// the one after the last batch makes it pruned.
	steps := 0
	for !inEffect(t, shelf) {
		// Unwitnessed, so the tick that names each checkpoint stays the one the
		// proofs were taken at.
		tick := mustTick(t, c, now)
		now = tick.DueNext
		steps++
		require.Less(t, steps, 10, "the backlog drains in a bounded number of writes")
	}
	assert.Equal(t, (ticks+1+pruneBatch-1)/pruneBatch, steps, "%d backlog ticks drain %d per write", ticks+1, pruneBatch)
	// Every superseded copy is gone; the copy of each checkpoint a receipt names stays.
	copies := leafCopies(t, c, "deal/a")
	assert.LessOrEqual(t, len(copies), 2+steps, "the two named copies and the %d unwitnessed ticks; left: %v", steps, copies)
	assert.Equal(t, before, proofs())
}

// A pass that fails leaves the cursor, so the marker says not pruned; the
// write that triggered it is not undone.
func TestAFailedPassIsRetriedAndNeverFailsTheWrite(t *testing.T) {
	f := newShelfFixture(t)
	shelf := f.open(t)
	c, _ := newCadence(t, shelf)
	a := mustOpenBook(t, shelf, "deal/a")
	mustAppend(t, a, observation("s", "1"))
	now := tickTime
	var tick CadenceTick
	for i := 0; i < 3; i++ {
		tick = mustTick(t, c, now)
		now = tick.DueNext
		mustWitness(t, c, tick.N)
	}
	restoreUnpruned(t, shelf)
	require.NoError(t, shelf.Release())
	shelf = f.open(t)
	c, _ = newCadence(t, shelf)
	_, err := shelf.db.Exec(`UPDATE cadence_ticks SET leaves = 'not json' WHERE tick = 1`)
	require.NoError(t, err)
	next := mustTick(t, c, now)
	assert.Equal(t, tick.N+1, next.N, "the tick is written although the pass failed")
	assert.False(t, inEffect(t, shelf))
	_, err = shelf.db.Exec(`UPDATE cadence_ticks SET leaves = (SELECT leaves FROM cadence_ticks WHERE tick = 2) WHERE tick = 1`)
	require.NoError(t, err)
	mustTick(t, c, next.DueNext)
	assert.True(t, inEffect(t, shelf))
}

// After the format switch the pass still drains the tree ticks, and the
// handover, which reads the stamps' statements and the migration tie, is the
// same before and after.
func TestAMigratedShelfIsPrunedAndItsHandoverIsUnchanged(t *testing.T) {
	ctx := context.Background()
	f := newShelfFixture(t)
	shelf := f.open(t)
	c, values := newStampCadence(t, shelf)
	a := mustOpenBook(t, shelf, "deal/a")
	mustAppend(t, a, observation("a", "1"))
	now := tickTime
	var tick CadenceTick
	for i := 0; i < 4; i++ {
		tick = mustTick(t, c, now)
		now = tick.DueNext
		mustWitness(t, c, tick.N)
	}
	require.NoError(t, c.Migrate(ctx, now.Add(time.Minute)))
	now = now.Add(7 * time.Minute)
	values.set("deal/a", `{"s":1}`)
	for i := 0; i < 3; i++ {
		res, err := c.Tick(ctx, now)
		require.NoError(t, err)
		require.True(t, res.Ticked)
		now = res.DueNext
		mustWitness(t, c, res.Tick.N)
	}
	last, _, err := c.Last(ctx)
	require.NoError(t, err)
	handover := func() string {
		h, err := c.Handover(ctx, last.N)
		require.NoError(t, err)
		encoded, err := json.Marshal(h)
		require.NoError(t, err)
		return string(encoded)
	}
	// Each card carries a fresh nonce, so a card is compared by its request
	// without the nonce and by the standard history anchor it is built on.
	card := func() string {
		s, err := c.HistoryCard(ctx, last.N)
		require.NoError(t, err)
		var request map[string]any
		require.NoError(t, json.Unmarshal(s.Request.Octets, &request))
		delete(request, "nonce")
		anchor, err := c.StandardHistoryAnchor(ctx, last.N)
		require.NoError(t, err)
		encoded, err := json.Marshal([]any{request, anchor})
		require.NoError(t, err)
		return string(encoded)
	}
	restoreUnpruned(t, shelf)
	require.NoError(t, shelf.Release())
	shelf = f.open(t)
	c, values = newStampCadence(t, shelf)
	_ = values
	require.False(t, inEffect(t, shelf))
	wantHandover, wantCard := handover(), card()
	res, err := c.Tick(ctx, now)
	require.NoError(t, err)
	require.True(t, res.Ticked)
	mustWitness(t, c, res.Tick.N)
	assert.True(t, inEffect(t, shelf))
	assert.Equal(t, wantHandover, handover())
	assert.Equal(t, wantCard, card())
}

func mustDecode(t *testing.T, statement string) []byte {
	t.Helper()
	b, err := base64.RawURLEncoding.DecodeString(statement)
	require.NoError(t, err)
	return b
}

// "Pruning in effect" is read from the file's own marker: a marker of another
// rule version, or none, is not pruning, and a shelf opened once more keeps
// the marker it has.
func TestPruningInEffectReadsTheMarker(t *testing.T) {
	f := newShelfFixture(t)
	shelf := f.open(t)
	require.True(t, inEffect(t, shelf))
	_, err := shelf.db.Exec(`UPDATE shelf_prune SET version = ?`, pruneVersion+1)
	require.NoError(t, err)
	assert.False(t, inEffect(t, shelf), "a marker of another rule version")
	_, err = shelf.db.Exec(`UPDATE shelf_prune SET version = ?, backlog_through = 5`, pruneVersion)
	require.NoError(t, err)
	assert.False(t, inEffect(t, shelf), "the backlog is not drained")
	_, err = shelf.db.Exec(`DELETE FROM shelf_prune`)
	require.NoError(t, err)
	assert.False(t, inEffect(t, shelf), "no marker")
	require.NoError(t, shelf.Release())
	shelf = f.open(t)
	assert.True(t, inEffect(t, shelf), "a file with no ticks and no marker gets one when opened")
	require.NoError(t, shelf.Release())
	_, err = shelf.PruningInEffect(context.Background())
	require.ErrorIs(t, err, ErrReleased)
}

// Ticks written by a build that does not prune are found when the file is
// opened again: the marker says not pruned until the pass has drained them.
func TestTicksOfAnOlderWriterAreBacklogAfterReopen(t *testing.T) {
	f := newShelfFixture(t)
	shelf := f.open(t)
	c, _ := newCadence(t, shelf)
	a := mustOpenBook(t, shelf, "deal/a")
	mustAppend(t, a, observation("s", "1"))
	now := tickTime
	var tick CadenceTick
	for i := 0; i < 3; i++ {
		tick = mustTick(t, c, now)
		now = tick.DueNext
		mustWitness(t, c, tick.N)
	}
	require.True(t, inEffect(t, shelf))
	// An older build writes a tick that carries the copy again.
	_, err := shelf.db.Exec(`INSERT INTO cadence_ticks (tick, at, due_next, entry_seq, checkpoint_size, checkpoint, leaves, witnessed, receipt)
		SELECT tick + 1, at, due_next, entry_seq, checkpoint_size, checkpoint, leaves, 0, NULL FROM cadence_ticks WHERE tick = ?`, tick.N)
	require.NoError(t, err)
	require.NoError(t, shelf.Release())
	shelf = f.open(t)
	c, _ = newCadence(t, shelf)
	assert.False(t, inEffect(t, shelf))
	assert.Equal(t, []uint64{3, 4}, leafCopies(t, c, "deal/a"))
	next := mustTick(t, c, now)
	assert.Equal(t, uint64(5), next.N)
	assert.True(t, inEffect(t, shelf))
	assert.Equal(t, []uint64{3, 5}, leafCopies(t, c, "deal/a"), "the older writer's copy goes, the named one stays")
}
