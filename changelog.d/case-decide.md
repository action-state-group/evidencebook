### Added: x-deal-v1 reports whether a disputed row is decided by the owing side's own word

- `xdealv1.DecideCaseOwedBy(g, owedBy, through)` reads a gathered case (`GatherCase`) for its row and reports one of two things. It reports `Decisive` when the other side signed the dispute and the side that owes the row has itself stated `not_met` on the row, in a record it signed, and has not stated otherwise since. Otherwise it reports `NeedsPerson`, with the reason. The decisive result names the deciding record (digest, record id, seq, record time and what timed it).
- `xdealv1.DecideCase(g, through)` is deprecated: it takes the owing side to be the side that did not sign the dispute.
- The caller gives `owedBy`, the row's `owed_by` in the signed offer, after verifying that the offer is the one the case's agreement cites, signed by the offerer and sent to the other party. A gathered case does not carry the offer.
- Anything else needs a person:
  - a dispute signed by the owing side itself, or by neither side, or an `owedBy` that is neither `buyer` nor `seller`;
  - no statement on the row, a later statement other than `not_met`, or a latest record stating two values on the row;
  - none of that side's records read;
  - a fork in its book, or the copy of its book the other side holds not read (GatherCase finds a fork against that copy);
  - a sealed ruling's `read` that does not reach that side's book.
- Free text, such as a perform record's `observed`, decides nothing, and neither does the other side's word. Given a sealed ruling's `read` for that side, the check reads only that far, so checking a sealed ruling again gives the answer it was sealed on.
- It only reports: the ruling is still sealed by `SealRuling`, and the ruling record does not carry the decision (no wire change).
- The rule is Ethan's (2026-11-25), with Sherlock2's tightenings (buzz 4ec88700 and 319f98a4).
- Rust and Python have neither function; the port is frozen with `GatherCase`'s (#875, #876).
- `GatherCase` also reads, for each side, the records of that side the other side's opening copy carries. A record there that differs from a source at its seq, or two of them at one seq, is a fork like any other: it shows in `fork_at` and in the ruling's `sources`, and when no held copy settles it, the book read and the ruling's `read` stop before it. A record past the end of the book read is kept in the new `CaseSide.ShownPast`. Before this, a fork shown only in the other side's opening copy was missed (#944).
