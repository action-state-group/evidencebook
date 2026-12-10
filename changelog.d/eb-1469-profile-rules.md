### Changed: x-deal-v0 gains the rule `unattributed_pick` and a checker finding member `matched_capsule_id` (evidencebook#1469, capsule-engine#375)

- `unattributed_pick` is a pick the record does not show the user naming, on a check whose host does not know who picked. It joins the built-in rule table that `ruleset_digest` covers, so the digest of every new check changes; the profile's fixtures are regenerated. `capsulectl`'s `deal check` writes it in a following release of that module.
- `external-check-result/v0` findings take an optional, local-only `matched_capsule_id`, included only when the caller asks for it: the earlier record a repeat in another deal matched. It is never sealed, put in the reason or copied to a counterparty.
