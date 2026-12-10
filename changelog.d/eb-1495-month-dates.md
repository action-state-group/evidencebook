- **capsulectl deal**: dates read month-first. A card's not-asked reason and its
  "Saying yes also agrees to" line say a date term as "Oct 5, 2026", and `deal report`'s `row_notes` say a window's end as
  "Nov 4, 2026, 23:59 UTC". The terms and the report's `window_end` are unchanged
  The not-asked reason now reads
  "you asked for X, but this is Y" (evidencebook#1495).
- The wording pack gains `card.terms.date.*` (five date conditions). A pinned pack that
  lacks them falls back to the built-in pack with a notice, as for every added key.
