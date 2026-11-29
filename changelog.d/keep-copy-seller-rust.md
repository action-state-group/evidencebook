<!-- changelog: rust/evidencebook/CHANGELOG.md -->
### Added: `book.opening` in the x-deal-v1 bundle extension (#1174)

- `deal::v1::ReportBook::opening` (`ReportOpening`, `OpeningTexts`, `Opened`): a keep copy's opening intent record and the seller's name (and domain) openings, as Go's `ReportBook.Opening`. `verify_report_bundle` checks it as Go does (the copy is a keep copy, the agreement is the buyer's and cites the intent's digest, the seller is the agreement's counterparty, each opening hashes to its commitment) and refuses it on any other copy. Held to Go by the `report-bundle` vectors.
