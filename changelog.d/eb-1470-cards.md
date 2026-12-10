<!-- changelog: capsulectl/CHANGELOG-deal.md -->
### Fixed: deal card sentences, default limits and the report's waiting states (#1470, #1491)

- A card question names the item after a colon (`Pay $4.54 to <payee>: otter sticker?`), so an item that starts with an article or contains "for" reads correctly.
- A "not what you asked for" card says what was asked: the differing terms, or the action asked for beside the one proposed.
- A limit is said as "your" only when the person set it; a rules pack's own default reads "the default ...", on the card and in `rules.findings[].words`.
- `deal report` before the next checkpoint says what it is waiting for instead of that the request was not right, and the report's `row_notes` say why a row is waiting or its payment check did not run. The report's values are unchanged.
