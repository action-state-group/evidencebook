### Changed

- The store, shelf, book and request code now comes from capsule-evidence
  (`github.com/action-state-group/capsule-emit/go/store`). This module's root
  and `adapter` packages re-export it, so import paths are unchanged (the API
  changes are below);
  store changes are made in capsule-evidence (#1398).
- `DefaultReceiveBounds` is no longer exported here: assigning a copy would
  have had no effect. Set `Receive.Bounds` instead.
- The re-exported types now report the store's package path to reflection; a
  program that stores `gob` type names registers the old ones with
  `gob.RegisterName`.

### Fixed

- A check an adapter reports more than once counts its weakest report, and a
  Close whose counts exceed its window places no records (#1398).
