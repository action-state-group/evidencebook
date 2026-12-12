### Fixed: `deal standard-history policy`, `declare` and `rules-verdict policy` write under the deal store's lock

- The three commands that change the History card's settings now take the lock `tick`, `respond` and `card` hold, so a tick or a card build can no longer land between the policy's change time and its window, and one command can no longer write back settings it read before another's change (#1602). A command waiting on the lock gives up when its context ends.
- `capsulectl --help` and `capsulectl plugin ls` no longer list `reconcile` under `deal`: the old name of `deal audit-host` stays hidden, as `deal --help` already shows it (#1606).
