### Added: a settle record's `rail` (#1185)

- An x-deal-v1 settle record may carry an optional `rail`, a token: `simulated` for a payment that moved no money, or the id of the real rail it ran on, as the producer's run knew it. It is absent when the producer did not know, and is never inferred from a payment reference, a forum or a domain, so a record without it reads as it always did. Only a settle record has one.
- `xdealv1.SettleBody.Rail`, `xdealv1.RailSimulated`, `xdealv1.ValidRail` and `deal.SettleIn.Rail` (sealed on a payer leg when the rail answers, never on the send). Go, Rust and Python hold the same schema and replay the same vectors (`testdata/deal-v1/records/settle-rail.json`).
