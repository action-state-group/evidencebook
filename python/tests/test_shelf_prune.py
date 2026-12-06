# SPDX-License-Identifier: Apache-2.0
"""The cadence store's pruning (evidencebook#1359, Go's cadence_prune_test.go):
a tree tick's statement copy goes from every tick but the one cadence_witnessed
names, never from a stamp tick, a file written before the rule is drained a
batch per write, and ``pruning_in_effect`` reads the marker alone."""
from __future__ import annotations

import sqlite3

from datetime import timedelta

from evidencebook.cadence import PRUNE_BATCH, TickLeaves, strip_superseded
from test_shelf import START, cadence, fx, obs, witness  # noqa: F401 - fx is a fixture


def copies(c, log_id: str = "deal/a") -> list[int]:
    out = []
    for n in range(1, c.last().n + 1):
        tick = c.get(n)
        if tick.leaves.stamp is None and tick.leaves.deals[log_id].statement:
            out.append(n)
    return out


def unprune(path: str) -> None:
    """The file as a build before #1356 wrote it: every tree tick holds every copy, no marker."""
    db = sqlite3.connect(path)
    held: dict[tuple[str, str], str] = {}
    rows = db.execute("SELECT tick, leaves FROM cadence_ticks ORDER BY tick").fetchall()
    decoded = [(n, TickLeaves.decode(text)) for n, text in rows]
    for _, leaves in decoded:
        for log_id, leaf in leaves.deals.items():
            if leaf.statement:
                held[(log_id, leaf.checkpoint_sha256)] = leaf.statement
    from dataclasses import replace

    for n, leaves in decoded:
        if leaves.stamp is not None:
            continue
        for log_id, leaf in list(leaves.deals.items()):
            leaves.deals[log_id] = replace(leaf, statement=held[(log_id, leaf.checkpoint_sha256)])
        db.execute("UPDATE cadence_ticks SET leaves = ? WHERE tick = ?", (leaves.encode(), n))
    db.execute("DELETE FROM shelf_prune")
    db.commit()
    db.close()


def test_a_witnessed_tick_prunes_the_copies_it_supersedes(fx):
    with fx.open() as shelf:
        c = cadence(shelf)
        assert shelf.pruning_in_effect()  # a new shelf has nothing to drain
        shelf.open("deal/a").append(obs())
        now, ticks = START, []
        for i in range(4):
            tick = c.tick(now).tick
            ticks.append(tick)
            now = tick.due_next
            assert len(copies(c)) == (1 if i == 0 else 2)  # the named tick and this one
            witness(c, tick)
            assert copies(c) == [tick.n]
        chain = c.chain(_decode(ticks[3].leaves.deals["deal/a"].statement))
        assert chain["extent"] == "all"
        for tick in ticks:  # the tree root of a pruned tick is unchanged
            again = c.get(tick.n)
            assert again.leaves.tree(again.leaves.filler_index)[0] == tick.leaves.tree(tick.leaves.filler_index)[0]


def _decode(statement: str) -> bytes:
    import base64

    return base64.urlsafe_b64decode(statement + "=" * (-len(statement) % 4))


def test_a_late_receipt_prunes_its_own_copy(fx):
    with fx.open() as shelf:
        c = cadence(shelf)
        shelf.open("deal/a").append(obs())
        now, ticks = START, []
        for _ in range(3):
            tick = c.tick(now).tick
            ticks.append(tick)
            now = tick.due_next
        witness(c, ticks[2])
        assert copies(c) == [3]  # ticks 1 and 2 never had a receipt and are older than the name
        witness(c, ticks[0])  # a late receipt for an older tick: the name does not move back
        assert copies(c) == [3]
        witness(c, ticks[1])
        assert copies(c) == [3]


def test_an_unwitnessed_checkpoint_keeps_its_copy(fx):
    with fx.open() as shelf:
        c = cadence(shelf)
        shelf.open("deal/a").append(obs())
        now = START
        for _ in range(3):
            now = c.tick(now).tick.due_next
        assert copies(c) == [1, 2, 3]
        assert shelf.pruning_in_effect()


def test_an_existing_shelf_is_drained_a_batch_per_write(fx):
    total = PRUNE_BATCH * 2 + 10
    with fx.open() as shelf:
        c = cadence(shelf)
        shelf.open("deal/a").append(obs())
        now = START
        for _ in range(total):
            tick = c.tick(now).tick
            now = tick.due_next
            witness(c, tick)
    unprune(fx.path)
    with fx.open() as shelf:
        c = cadence(shelf)
        assert len(copies(c)) == total
        assert not shelf.pruning_in_effect()  # a file with a backlog is not pruned yet
        steps = 0
        while not shelf.pruning_in_effect():
            now = c.tick(now).tick.due_next
            steps += 1
            assert steps < 10
        assert steps == (total + PRUNE_BATCH - 1) // PRUNE_BATCH
        assert len(copies(c)) <= 2 + steps  # the named copy and the unwitnessed ticks


def test_a_failed_pass_is_retried_and_never_fails_the_write(fx):
    with fx.open() as shelf:
        c = cadence(shelf)
        shelf.open("deal/a").append(obs())
        now = START
        for _ in range(3):
            tick = c.tick(now).tick
            now = tick.due_next
            witness(c, tick)
    unprune(fx.path)
    db = sqlite3.connect(fx.path)
    db.execute("UPDATE cadence_ticks SET leaves = 'not json' WHERE tick = 1")
    db.commit()
    db.close()
    with fx.open() as shelf:
        c = cadence(shelf)
        assert not shelf.pruning_in_effect()
        tick = c.tick(now).tick  # the pass fails on tick 1; the tick is cut
        assert tick.n == 4
        assert not shelf.pruning_in_effect()  # the cursor stayed where it was
        db = sqlite3.connect(fx.path)
        db.execute("UPDATE cadence_ticks SET leaves = ? WHERE tick = 1", (c.get(2).leaves.encode(),))
        db.commit()
        db.close()
        c.tick(tick.due_next)
        assert shelf.pruning_in_effect()


def test_a_stamp_ticks_leaves_are_never_stripped(fx):
    with fx.open() as shelf:
        c = cadence(shelf)
        shelf.open("deal/a").append(obs())
        c.tick(START)
        c.migrate(START + timedelta(minutes=1))
        stamp = c.stamp(START + timedelta(minutes=2)).tick
        before = c.get(stamp.n).leaves.encode()
        witness(c, stamp)
        # A strip aimed at a stamp tick (a name newer than it, or a run reaching it) leaves it as it is.
        with shelf._tx() as db:
            assert strip_superseded(db, stamp.n + 1, {"deal/a": 0}, c.get(stamp.n).leaves.deals) == 0
        assert c.get(stamp.n).leaves.encode() == before
        assert shelf.pruning_in_effect()


def test_import_legacy_on_a_pruned_shelf_keeps_the_marker_true(fx):
    from test_shelf import _legacy_cadence
    from evidencebook.cadence import LegacyCadence

    ticks = _legacy_cadence(fx)
    with fx.open() as shelf:
        c = cadence(shelf, ended=("legacy/x",))
        assert shelf.pruning_in_effect()
        c.import_legacy(LegacyCadence(["legacy/x"], ticks))
        assert shelf.pruning_in_effect()  # the imported tick joined the backlog and was drained
        c.import_legacy(LegacyCadence(["legacy/x"], ticks))
        assert shelf.pruning_in_effect()
        assert copies(c, "legacy/x") == [1]  # the named copy stays
