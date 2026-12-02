<!-- changelog: capsulectl/CHANGELOG-deal.md -->
### Changed: the receipt and History pages carry capsule-viewer's #837 fixes

- `capsulectl-deal` now builds its receipt modules (x-deal-v0), its page runtime and its History page from capsule-viewer `go` at main `1fea76f8` (capsule-viewer#837: a stamped witness row's body matches its check, and the Checks strip is one tally with no tick on a zero), so the `capsulectl/v0.1.4` release's receipts carry them (capsule-cli#700).
