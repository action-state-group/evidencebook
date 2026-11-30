<!-- changelog: rust/evidencebook/CHANGELOG.md -->
### Added: a settle record's `rail` (#1185)

- `deal::v1::SettleBody` has an optional `rail`, a token (`simulated`, or the id of the real rail the payment ran on), and the vendored x-deal-v1 schema holds it to that. A record without it is unchanged.
