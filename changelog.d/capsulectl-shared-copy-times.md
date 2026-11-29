### Fixed: a copy made for someone else prints the sender's times (#1156)

- `capsulectl deal report --share counterparty|adjudicator --html` and `capsulectl deal history --html` (a History sent to someone) now tell the page it is a shared copy (`trust.copy: "shared"`), so the recipient reads each step's time in named UTC, as the sender did, instead of in the recipient's own zone. Your own copy is unchanged and still prints your zone. `capsulectl` requires capsule-viewer/go at `fbf08aa` (capsule-viewer#624), whose receipt modules read the flag; the committed presentation pages and snapshots are rebuilt on it.
- Not covered: `capsulectl-book report` pages come from the `report` module, whose pinned viewer is older and which has no audience, so they still print the reader's zone.
