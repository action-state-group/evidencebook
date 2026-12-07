<!-- changelog: rust/evidencebook/CHANGELOG.md -->
### Added: `evidencebook_deal::v1` reads a payer settle record's `counterparty_class` (#1349)

- The vendored x-deal-v1 schema carries an optional top-level `counterparty_class` on a payer settle record, `v1::Record::counterparty_class` holds one of the three values, and `build_status` fills `counterparty_kind` from the one record that states it (null when none does or two or more records (by record digest) do, whatever classes they state).
