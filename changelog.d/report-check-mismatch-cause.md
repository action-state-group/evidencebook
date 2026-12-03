### Fixed: `book report check` says why a changed page conflicts (#1267)

- `capsulectl book report check --page <file>` on a page whose bytes match none of the page seals the book holds for its bundle now prints `stored state conflicts with the selected target or identity: this page matches no page the book sealed for this report (SHA-256 differs)` on stderr. Before, the line stopped after the conflict class, so the reader was not told the page differed. The JSON result (`"page":"mismatch"`) and exit code 5 are unchanged.

### Fixed: a page sealed in an earlier window checks as sealed after a later window seals another page of its bundle (#1269)

- On a store split into windows, `capsulectl book report check` looked in earlier windows only when the newest window held no seal for the page's bundle, and stopped at the first earlier window that held any. A page sealed in December therefore read `"page":"mismatch"` once January sealed another page of the same bundle. It now checks every window's book, newest first, and reports `match` (or `not covered by a checkpoint`) wherever the page's SHA-256 was sealed; `mismatch` only when some window holds a seal for the bundle and none matches.
