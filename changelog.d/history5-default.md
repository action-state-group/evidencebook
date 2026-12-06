### Changed: `deal standard-history card` builds a `standard_history/5` card by default (#996)

- **The default card is `/5`.** With no `--derivation`, `capsulectl-deal deal standard-history card` counts x-deal-v1 deals as `standard_history/5` (it counts what `/4` counts, plus shop purchases paid up front). `/3`, `/4` and `standard_history/1` still build when asked, and the History page draws the `/5` card (the module is built from capsule-viewer commit `6027e3a2` until it releases).
- **The Goose example follows.** Its sample admission pack asks `history_card/2` where it asked `history_card/1`, and its node answers `history_card/2` only: a `history_card/1` request the library would answer gets a signed `derivation_unsupported` refusal (its other refusals are unchanged).
