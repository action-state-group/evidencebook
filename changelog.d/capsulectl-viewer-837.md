<!-- changelog: capsulectl/CHANGELOG-deal.md -->
### Changed: the receipt and History pages carry capsule-viewer's #837 fixes

- `capsulectl-deal` now builds its receipt modules (x-deal-v0), its page runtime and its History page from capsule-viewer `go` v0.30.0 (it carries capsule-viewer#837: a stamped witness row's body matches its check, and the Checks strip is one tally with no tick on a zero), so the `capsulectl/v0.1.4` release's receipts carry them (capsule-cli#700).
- The witness line of a receipt now reads "Time-stamped by the witness at <time>: checked by your verifier on your own book." and, for a witness the directory does not mark as its own, adds "The directory entry for the witness does not list it as independent of the parties."; the report-build golden pages (`4-monthly-outcome`, `5-monthly-compliance`) are rebuilt with the new page runtime.
