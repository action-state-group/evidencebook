### Changed: capsulectl requires evidencebook v0.27.0 and capsule-cli v0.1.13

- `capsulectl-deal` takes the root module's journal gap view (#1582): an act is refused with "the act is not authorized: could not check: ..." when a step of the deal's own that can change its authorization is missing, withheld or out of order, and a pick by place cannot be checked against a list the journal lacks. It also keeps two identical steps of one deal apart (#1597).
- The plugins build against capsule-cli v0.1.13, the core released with them.
- `capsulectl book --help` and `capsulectl deal --help` now list only that plugin's own commands (capsule-cli#722). Core commands still run there, and `capsulectl --help` lists them.
