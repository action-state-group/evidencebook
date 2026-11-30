<!-- changelog: capsulectl/CHANGELOG-deal.md -->
### Added: `deal settle --rail` seals the rail a payment ran on (#1185)

- `deal settle --rail TOKEN` seals the rail on the signed settle record of an x-deal-v1 deal: `simulated` when no money moved, or the id of the real rail (such as `lightning`). Give it from your run, with `--status` on a payment you make (not with `--sent`, which seals no record) or on what you received. Leave it out when you do not know the rail: the record then says nothing about it, and nothing reads it as real money. It is never worked out from a payment reference, a forum or a domain.
- The rail travels in the deal's report bundle with the settle record's payload, so a reader of a bundle can tell a test payment from a real one. A payment sealed under one rail is not sealed again under another or none.
