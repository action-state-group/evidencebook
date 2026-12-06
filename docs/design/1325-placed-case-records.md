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

## The Capsule member (evidencebook#1330)

The header is the capsule's `agent_input`, which a withheld bundle never shows
and which holds the record's statement, so a countersigner cannot read a
header marker without being shown the statement. The sealer therefore copies
each marker onto the Capsule, in the top-level member `evidence_time_marker`.
AAC draft-06 Extensibility keeps all Capsule extension points in the Capsule
JSON (only the Producer Envelope protected map is closed), the member is an
ordinary top-level Capsule member of the kind `Entry.Members` already seals
(`evidence_record_header` is the precedent), and `capsule_id`, so the Producer
Envelope signature, covers it. A withheld bundle carries each record's whole
Capsule, so it always shows the member.

```json
"evidence_time_marker": {"rule": 1, "placement": "stated"}
"evidence_time_marker": {"rule": 1, "placed_records": 2}
"evidence_time_marker": {"rule": 1, "reproduction": "caller"}
"evidence_time_marker": {"rule": 1}
```

`rule` is always 1; `placement` (`"stated"`), `placed_records` (n >= 1) and
`reproduction` (`"caller"`) appear exactly when the header carries the marker
(`actual_commit_at` and every statement stay in the header; `placement` and
`reproduction`, and `placement` and `placed_records`, never appear together).
The member is a function of the record's final header (`TimeMarkerFor`), so a
Close of a reopened book still states `placed_records`.

**Old records.** Records sealed before the rule keep their markers only in the
header, so a Capsule without the member says nothing: `ReadTimeMarker` and
`PeerRecord.TimeMarker` report it as not `Known`, never as unmarked. `rule: 1`
is the signature-covered evidence that the member is authoritative. The cutover
is evidencebook#1336, not #1330: from it, every record the book's sealer seals
carries the member, marked or not, so a new unmarked record is provably
unmarked (`{"rule":1}`), a plain live book's included. Absent means one of
three things, and a refuser treats all three as unknown: sealed before #1330;
sealed by a plain live book between #1330 and #1336 (which wrote the member only
for a book opened with `AllowPlacement` or `Reproduction`); or caller-sealed
(`AppendCapsule`), whose rule is unchanged, so a plain book's caller-sealed
record still has no member. Stored records never change, and the bytes of a new
plain-live-book record differ from what the same entry sealed before #1336
(the Capsule gains the member, so its id and signature change, and with them
every record that cites it and every checkpoint root that covers it).

**Only the sealer sets it.** An entry's `Members`, `SealSent`'s members and a
caller-sealed Capsule (`AppendCapsule`, which must add `Book.TimeMarkerFor(header)`
exactly) cannot carry another value; verification refuses a malformed member,
one that disagrees with a shown header, and a shown header that does not parse
beside a member. An altered or removed member breaks `capsule_id`.

One limit stays, ruled by Steven on evidencebook#1334 (option A): a record
sealed by the caller (`AppendCapsule`) carries its whole header inside its
Capsule, so a bundle shows that header (and its statement) whatever `Suppress`
says; the marker member is visible either way. Suppression does not apply to an
inline header, and private `Statement` content belongs behind
`field_commitments`. So a bundle that suppresses `HeaderMember` never reads as
content-free: its disclosure statement lists every carried caller-sealed record
whose header travels inline in `inline_headers` (also `Bundle.InlineHeaders`),
and `BundleRequest.RefuseInlineHeaders` is an opt-in strict mode that refuses
such a bundle, naming the records, before any disclosure record is appended
(a checkpoint taken for the anchor may already exist, as with any refusal made
once the carried interval is known).

Withheld bundles of each case, from Go, are in `testdata/time-marker` for the
capsule-cli refusal (`index.json` names each case's record and expected
reading). Rust and Python seal the member on every record their write paths seal, as
Go does since #1336, and read and check it the same way.
