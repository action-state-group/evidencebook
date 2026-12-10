### Fixed: judge record family text, checker and licence (#1459)

- `spec/judge-record-family-v1.md` sections 2 and 6 and the descriptions of `adjudication-v1.json` and
  `evaluation-report-v1.json` now say what the schemas require: a report-level `judge_pin` and a
  per-case `method`, with no per-case `basis`. No schema constraint changes.
- `schemas/check_judge_record_examples.py` tests `close/v1`'s one-`cites` limit, every
  `adjudication-response/v1` condition and both `epistemic_type` errors.
- The unread copy `schemas/vendor/close-v1.json` is removed; the store's copy is in capsule-evidence.
- The files with a BSD-3-Clause header are covered by the new `LICENSE-BSD-3-Clause`, listed in the
  README; `capsule-evidencebook` declares `Apache-2.0 AND BSD-3-Clause` and ships both texts.
