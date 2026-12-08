### Added

- x-deal-v1: a `verdict` may carry `rules_input`, the record id of the `rules_check_input` record that holds what the rules checker read; Go, Rust and Python read it (#1379). A reader that predates it refuses a verdict that carries it.
- `agentact.RulesResult` replays a recorded rules check with capsule-engine's `guard check` evaluation and reports each rule of the pinned pack as an Evidence Result claim, with `agentact.RulesInput`, `DecodeRulesInput` and `ParseGuardCheck` (#1379). The module now requires capsule-engine at 11c53a5988ec.
