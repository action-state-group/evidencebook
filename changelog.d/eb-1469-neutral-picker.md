<!-- changelog: capsulectl/CHANGELOG-deal.md -->
### Added: `deal check --picker-unknown`, for a host that does not know who picked (evidencebook#1469)

With the flag, an attribute the user's recorded request does not name is said as nobody's pick: the card and the report say "I have no record that you named …" instead of "I picked …, not you". The check lists it as `picked_unattributed` instead of `picked_by_agent`, and a material one is rule `unattributed_pick` instead of `agent_picked`. Pauses and verdicts are as without the flag, and without it every output is unchanged except `ruleset_digest`: the built-in rule table has one more rule, so the digest changes for every new check, with or without the flag.

A rules checker's finding may now carry `matched_capsule_id` (`external-check-result/v0`, capsule-engine#375): `deal check` accepts it and never seals, stores or shares it.
