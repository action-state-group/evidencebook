- A derivation's field-path member name may hold `-` after its first character, so a pack can declare a member such as `x-mesh-poc-v1` instead of its whole parent object. The store pin moves to capsule-evidence `eb3cc558`. A holder on an earlier version refuses a definition with such a path, and the Plan IR's dataset-plan paths do not allow `-` (evidencebook#1540).

### Changed (capsulectl): `history_segments: peers` is read as `counterparties`

`book respond --policy` with `peers` now serves record, exchange and correlation subjects only to a counterparty of every record the subject names. A requester answered before under `peers` is refused, and `book doctor` says the setting was narrowed. ([#1533](https://github.com/action-state-group/evidencebook/issues/1533))
