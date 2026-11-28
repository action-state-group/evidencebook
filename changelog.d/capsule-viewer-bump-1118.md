<!-- changelog: capsulectl/CHANGELOG-deal.md -->
### Changed: capsule-viewer/go moves to main 79b4f9cd (#1118)

- `capsulectl` and `report` require capsule-viewer/go at main 79b4f9cd (was 6bc5a4db). It carries capsule-viewer#519 (the evidence graph's Technical details agree with the COUNTERSIGNED stamp), #526 (a carried receipt that is not the claim's `subject_bundle` is refused), #528 (`file-no-receipt` for an x-deal-v0 copy), #537 (the page runtime drops `readerCadenceWitness`), #529, #534 and #535. The report presentation goldens are rewritten from it.
- The deal receipt page's own Technical details line still reads "No countersignature in this copy" beside a filled COUNTERSIGNED stamp until capsule-viewer's `go/receipt` draws the checked copy; a later bump takes that fix.
