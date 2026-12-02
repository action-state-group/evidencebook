### Changed: a bundle over the limit says "too many cases" and how many fit (#1224)

- `capsulectl book case set seal` and `disclose` of a Result over case books name the count, the average size per case and the number of cases that fit the bundle limit, in place of a bare size. `book report coverage --bundle` reads a bundle file with the bundle reader's bound (capsule-cli's `MaxBundleInput`), not the 12 MiB of an input file. To fit a larger shelf, narrow the set: a period (evidencebook#1219) or `--cases person=<id>`, and `--payloads none`.
