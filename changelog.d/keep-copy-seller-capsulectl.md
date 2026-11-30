<!-- changelog: capsulectl/CHANGELOG-deal.md -->
### Added: the keep copy carries the buyer's opening, so the receipt can name the seller (#1174)

- `deal report --bundle` and `--html` on an x-deal-v1 deal, on your own stand-alone keep copy: when your agreement cites an opening intent that names the seller, the copy carries `book.opening`, the intent record and the openings of the seller's name (and domain) commitments from your local store. The page embeds that bundle, so the receipt reads the opening and checks it against the commitments itself. A copy for the counterparty, an audit or an adjudicator carries none, and neither does a keep copy whose buyer named no seller.
- A settlement report (`book report build --receipts`) still never carries the opening: the report package refuses a receipt that has one (the root module's change that precedes this one).
