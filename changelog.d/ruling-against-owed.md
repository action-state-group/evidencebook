<!-- changelog: capsulectl/CHANGELOG-deal.md -->
### Changed (breaking): a ruling goes against only the side its finding allows (#1386)

- Who a ruling goes against now follows the disputed row's `owed_by` ([#1386](https://github.com/action-state-group/evidencebook/issues/1386)): `not_met` goes against the side that owes the row or `none`, `met` against the other side or `none`, and anything else is refused. `--against buyer|seller`, `--decided-by` and `deal ruling check` need the new `--offer FILE`, the deal's signed offer as `deal offer --out` wrote it, which either party holds; `--against none` does not. `deal ruling check` says a person must rule when the side that owes the row signed the dispute itself.
