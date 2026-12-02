### Changed: a bundle over the reader limit is refused with a named hint (#1216)

- `capsulectl disclose`, `bundle` and `permalink` on a jsonl profile refuse any bundle over the size every reader verifies (evidencebook's `MaxBundleBytes`, 64 MiB since #1224), not only a Result over case books, with the bundle's size, the limit and what narrows it (`--attach-input-originals`, `--payloads all`, `--closure-depth`, a narrower root), instead of a bare limit error that capsule-cli printed as its generic suppressed text. No file is written.
