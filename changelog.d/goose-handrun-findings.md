<!-- changelog: python/CHANGELOG.md -->
### Fixed: the findings of a by-hand run of the Goose loop reference (evidencebook#1463)

- The Goose loop reference node's `loop_deal_open` and `loop_deal_respond` take `asked_item`, the item the user named, so a card no longer calls that item the agent's pick.
- Its deals now list their amount, and the payment is checked against it (the offer's payment row is `recomputed`).
- The card-service refusal names the extension's `args` entry, `loop_deal_bundle` returns the buyer's rail, and the README says that Stop does not stop a Claude Code (ACP) agent.
