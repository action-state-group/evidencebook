<!-- changelog: capsulectl/CHANGELOG-deal.md -->
### Changed: capsule-viewer/go moves to main 2556f26f (#1118)

- `capsulectl` and `report` require capsule-viewer/go at main 2556f26f (was 6bc5a4db). It carries capsule-viewer#519 (the evidence graph's Technical details agree with the COUNTERSIGNED stamp), #526 (a carried receipt that is not the claim's `subject_bundle` is refused), #528 (`file-no-receipt` for an x-deal-v0 copy), #537 (the page runtime drops `readerCadenceWitness`), #529, #534, #535 and #545 (the deal receipt page's Technical details read the checked countersigned copy, so they agree with the COUNTERSIGNED stamp). The report presentation goldens are rewritten from it.
