<!-- changelog: capsulectl/CHANGELOG-deal.md -->
### Fixed: the Studio replay's dispute no longer counts against the buyer who wins it (#1384)

- `capsulectl/scripts/studio-replay-v1.sh` offers now carry a seller-owed row `charged_as_agreed`, which both sides state. In trade 7 the buyer says it was not met, and `rule` disputes and rules that row against the seller, so on the History cards the sale is "did not hold" for the seller and not for the buyer. The payment itself is still checked on the buyer's row `paid_as_agreed`. No capsulectl command changed.
