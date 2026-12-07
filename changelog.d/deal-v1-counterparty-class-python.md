<!-- changelog: python/CHANGELOG.md -->
### Added: `evidencebook_deal.v1` reads a payer settle record's `counterparty_class` (#1349)

- The x-deal-v1 schema carries an optional top-level `counterparty_class` on a payer settle record, and `decode`, `check` and `build_status` read it as Go does: `Record.counterparty_class` holds one of the three values, refused on any other record and with any other value, and the status value's `counterparty_kind` is the class of the one record that states it, null when none does or two or more records (by record digest) do, whatever classes they state.
