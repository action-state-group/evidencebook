### Changed: report pages print named UTC, not the reader's zone (#1170)

- `report.Build` marks every page it writes, sealed or draft, as a copy made to send (`trust.copy: "shared"` in the page's render options, capsule-viewer `receipt-presentation.md` R6). The pack's generated time and the time the page's checks ran in the reader's browser are both printed as named UTC, whatever zone the reader is in. There is no private reader-zone mode: the page is always the sent form. The pin is capsule-viewer/go at `fbf08aa`. Needs a new `report/v*` tag; none is cut here.
