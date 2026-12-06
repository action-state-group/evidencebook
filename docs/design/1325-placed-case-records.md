# Placed case records (evidencebook#1325)

A backfilled case is a ticket that happened on a past day. `backfill run
--case-books` commits its records at the case's stated time, so the day's
Close covers them, and no one reads that time as the time anything was
observed or committed ("a backdated record time must never read as observed on
that day").

## The marker

Like the reproduced scratch book (232), the marking is in the digested header
of every placed record, so no copy or bundle can strip it:

```json
"placement": {"clock": "stated", "time_rung": "self_attested", "actual_commit_at": "<RFC 3339>"}
```

`committed_at` is the stated time; `actual_commit_at` is the book's own clock
at the commit (the same meaning `committed_at` has on a live record: a record
recovered after a crash keeps the time written when it was first sealed). `time_rung` is always
`self_attested`: nothing corroborates the host's time.

`placement` and `reproduction` exclude each other. Unlike a reproduction book
(232, guard 2) a placed book still takes unmarked wall-clock records: the Close
and the checkpoints' index roots must carry the real time, which is the point.
The reader of a book sees which is which per record.

## Rules in the Book (`Config.AllowPlacement`, `Entry.PlacedAt`)

- only a book opened with `AllowPlacement` takes a placed entry; the case shelf
  sets it, a windowed shelf cannot;
- a Close and a `book_close` are never placed;
- the stated time is not after the book's clock and not before the book's last
  record; equal times are allowed (one case's records share one time);
- a placed record never follows a live one, even at an equal time, and a book
  that began live takes none, so placed records are a prefix of the book.

## The Close

A Close counts the records with a `placement` in its window and states it as
`placed_records` in its own header (the close/v1 statement is vendored and
closed, so it does not move). A reader of a daily Close learns that its
window's records were committed at a stated time. A bundle that carries a Close
with `placed_records > 0` but not the placed records still says so.

## capsulectl

Placement is opt-in: `backfill run --case-books --place-at-stated-time`. Without the
flag nothing is placed and every rule below is off, as before #1325. The flag is
for demo and tau2 case books until evidencebook#1330 (a marker visible on the
Capsule).

- the stated time of a case is the latest `at` of its rows in the pass; rows on
  more than one UTC day (the consumer places a case on the day of its first
  row) or a time not before the pass clock refuse the pass, before any case is
  written;
- `book case publish --backfilled` places the record at the book's last placed
  time, only for a `backfilled`, `self_attested` request naming an import batch
  the case book holds; the request's own times place nothing;
- a case book begun before placement existed (a live root) keeps taking its
  records at the book's clock, unmarked, as before; only a book that began
  placed takes placed records;
- the clock-skew pin check does not count equal-time placed records as pinned.

## Cross-language

The Go, Rust and Python header readers take `placement` and `placed_records`
and refuse the invalid forms the same way (`testdata/placement/headers.json`).
A verifier that countersigns must refuse a placed record the way it refuses a
reproduced one (capsule-cli `refuseReproducedBundle`): a separate change there.
