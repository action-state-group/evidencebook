<!-- changelog: capsulectl/CHANGELOG-deal.md -->
### Added: `deal check` says each finding of the user's rules in the card's words (evidencebook#1241)

- `deal check` output gives each `rules.findings[]` entry a `words` member, so a host prints it instead of wording the finding itself: a spending limit that was exceeded reads as the card says it ("over your 3,000 msat 7-day limit"), a failed `price_as_offered` row of a terms pack reads as its rule with the commit's and the offer's amounts in the card's money form ("(the commit was $1,700, the offer $1,500)"), and any other finding as the checker's reason on one bounded line. The words are shown, never sealed: the check record, its card and the check response are unchanged.
- The card no longer reads a failed `price_as_offered` row as a spending limit: "it's over your $0.50 limit" is gone from a card whose commit was over the offer.
- The wording pack gains `card.finding.price_as_offered`. A pinned pack that lacks it falls back to the built-in pack with a notice, as for every added key.
