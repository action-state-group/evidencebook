<!-- changelog: python/CHANGELOG.md -->
### Fixed: a Goose node's commitment no longer fails the `verify --history` anchor check (evidencebook#1462)

- The `checkpoint` of the commitment `loop_advertise` writes is now the last checkpoint of the `history_card/2` it staples (the node's newest cadence checkpoint when the commitment is built), not the node book's newest. A counterparty's `capsulectl-deal verify --history` rejected the old form with `commitment_anchor FAIL`; it now finds nothing failed and exits 3: the card checks out but answers no request of the reader's, since a commitment carries no request. Publish the commitment again to replace one already published.
