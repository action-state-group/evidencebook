### Changed: report pages print named UTC, not the reader's zone (#1170)

- `report.Build` marks every page it writes, sealed or draft, as a copy made to send (`trust.copy: "shared"` in the page's render options, capsule-viewer `receipt-presentation.md` R6), so the pack's generated time and the check time read the same in every reader's zone, named UTC. The pin is capsule-viewer/go at `fbf08aa`. Needs a new `report/v*` tag; none is cut here.
