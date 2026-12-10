<!-- changelog: python/CHANGELOG.md -->
- `capsule-evidencebook` depends only on PyPI releases (#1437): `capsule-emit-store` 0.0.2 in place of the commit pin,
  `agent-action-capsule` 0.20, `checkpointed-local-log` 0.10 and `capsule-emit` 0.21.
- A request for a range of checkpoints under the old `{"checkpoints": [a, b]}` form is now refused `request_malformed`;
  the range's form is `checkpoint_range` (evidence request -03 §3.1).
- The store now writes the link types `amends`, `disputes` and `resolves` when a caller asks for them. The Go and Rust
  stores this repository pins do not read them yet.
- `name_rulings` returns the id of a naming statement the store kept while the log was busy and committed on the retry.
