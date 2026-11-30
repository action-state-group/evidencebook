<!-- changelog: python/CHANGELOG.md -->
### Added: a settle record's `rail` (#1185)

- The x-deal-v1 schema and the Go types table carry an optional `rail` on a settle record (`simulated`, or the id of the real rail the payment ran on), and `evidencebook.deal.v1.check` holds it to a token. A record without it is unchanged.
