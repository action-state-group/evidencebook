//! Pruning of the cadence store (evidencebook#1356, #1359; Go
//! `cadence_prune.go`): the statement copy a tree tick's leaf keeps is
//! removed from every tick but the one `cadence_witnessed` names for that
//! (log, checkpoint), and from none while no receipt has verified the
//! checkpoint. A stamp tick's leaves are never touched: the handover and the
//! stamp proof read the statements a stamp's leaves kept. A file written
//! before the rule is drained by a backlog pass, [`PRUNE_BATCH`] ticks after
//! each tick, stamp and receipt, in its own transaction after the write, so
//! a failed pass never undoes a write and the next write retries it.

use super::store;
use super::tree::TickLeaves;
use super::{Shelf, ShelfError};
use rusqlite::{params, Connection, OptionalExtension};

/// The rule version recorded in `shelf_prune.version`.
pub(crate) const PRUNE_VERSION: i64 = 1;

/// How many backlog ticks one pass visits.
pub(crate) const PRUNE_BATCH: i64 = 64;

/// Write the marker row the first time a file meets this build (the backlog
/// is every tick stored), and add to the backlog any tick a build that does
/// not prune wrote since (Go `initPrune`). In the caller's transaction.
pub(crate) fn init_prune(conn: &Connection) -> Result<(), ShelfError> {
    conn.execute(
        "INSERT OR IGNORE INTO shelf_prune (id, version, backlog_through, cursor, written_through) \
         SELECT 1, ?, COALESCE(MAX(tick), 0), 0, COALESCE(MAX(tick), 0) FROM cadence_ticks",
        [PRUNE_VERSION],
    )?;
    conn.execute(
        "UPDATE shelf_prune SET cursor = MIN(cursor, written_through), \
         backlog_through = (SELECT MAX(tick) FROM cadence_ticks) \
         WHERE id = 1 AND (SELECT COALESCE(MAX(tick), 0) FROM cadence_ticks) > written_through",
        [],
    )?;
    Ok(())
}

/// Remove the statement copy of `log_id`'s leaf in tree tick `n`; a stamp
/// tick, a tick without that leaf or a leaf without a copy is left as it is.
pub(crate) fn strip_leaf_statement(
    conn: &Connection,
    n: u64,
    log_id: &str,
) -> Result<(), ShelfError> {
    let text: String = conn
        .query_row(
            "SELECT leaves FROM cadence_ticks WHERE tick = ?",
            [n as i64],
            |r| r.get(0),
        )
        .map_err(|e| ShelfError::Corrupt(format!("prune tick {n}: {e}")))?;
    let mut leaves: TickLeaves = serde_json::from_str(&text)
        .map_err(|e| ShelfError::Corrupt(format!("tick {n} leaves: {e}")))?;
    if leaves.stamp.is_some() {
        return Ok(());
    }
    match leaves.deals.get_mut(log_id) {
        Some(leaf) if !leaf.statement.is_empty() => leaf.statement.clear(),
        _ => return Ok(()),
    }
    conn.execute(
        "UPDATE cadence_ticks SET leaves = ? WHERE tick = ?",
        params![leaves.to_json(), n as i64],
    )?;
    Ok(())
}

/// Visit the next [`PRUNE_BATCH`] ticks of the backlog (Go
/// `pruneBacklogLocked`), after the write that triggered it committed. An
/// error leaves the cursor where it was and is not the write's error; the
/// next write retries. `absorb` first adds the ticks stored since the marker
/// was last advanced (an import's).
pub(crate) fn prune_backlog(db: &mut Connection, absorb: bool) {
    let _ = prune_pass(db, absorb);
}

fn prune_pass(db: &mut Connection, absorb: bool) -> Result<(), ShelfError> {
    let tx = store::write_tx(db)?;
    if absorb {
        init_prune(&tx)?;
    }
    tx.execute(
        "UPDATE shelf_prune SET written_through = (SELECT COALESCE(MAX(tick), 0) FROM cadence_ticks) WHERE id = 1",
        [],
    )?;
    let row: Option<(i64, i64)> = tx
        .query_row(
            "SELECT backlog_through, cursor FROM shelf_prune WHERE id = 1",
            [],
            |r| Ok((r.get(0)?, r.get(1)?)),
        )
        .optional()?;
    let Some((through, cursor)) = row else {
        return Ok(());
    };
    if cursor >= through {
        return Ok(());
    }
    let end = (cursor + PRUNE_BATCH).min(through);
    for n in cursor + 1..=end {
        let held: Option<String> = tx
            .query_row(
                "SELECT leaves FROM cadence_ticks WHERE tick = ?",
                [n],
                |r| r.get(0),
            )
            .optional()?;
        let Some(text) = held else { continue };
        let mut leaves: TickLeaves = serde_json::from_str(&text)
            .map_err(|e| ShelfError::Corrupt(format!("tick {n} leaves: {e}")))?;
        if leaves.stamp.is_some() {
            continue;
        }
        let mut changed = false;
        for (id, leaf) in leaves.deals.iter_mut() {
            if leaf.statement.is_empty() {
                continue;
            }
            let named: Option<i64> = tx
                .query_row(
                    "SELECT tick FROM cadence_witnessed WHERE log_id = ? AND checkpoint_sha256 = ?",
                    params![id, leaf.checkpoint_sha256],
                    |r| r.get(0),
                )
                .optional()?;
            if matches!(named, Some(t) if t != n) {
                leaf.statement.clear();
                changed = true;
            }
        }
        if changed {
            tx.execute(
                "UPDATE cadence_ticks SET leaves = ? WHERE tick = ?",
                params![leaves.to_json(), n],
            )?;
        }
    }
    tx.execute("UPDATE shelf_prune SET cursor = ? WHERE id = 1", [end])?;
    tx.commit()?;
    Ok(())
}

impl Shelf {
    /// Whether the file is pruned by the current rule: the marker names this
    /// build's rule version and the backlog pass has drained every tick the
    /// file held before the marker was written (Go `PruningInEffect`). It
    /// reads the marker alone.
    pub fn pruning_in_effect(&self) -> Result<bool, ShelfError> {
        let state = self.lock();
        if state.released {
            return Err(ShelfError::Released);
        }
        let row: Option<(i64, i64, i64)> = self
            .shared()
            .db()
            .query_row(
                "SELECT version, backlog_through, cursor FROM shelf_prune WHERE id = 1",
                [],
                |r| Ok((r.get(0)?, r.get(1)?, r.get(2)?)),
            )
            .optional()?;
        Ok(matches!(row, Some((v, through, cursor)) if v == PRUNE_VERSION && cursor >= through))
    }
}
