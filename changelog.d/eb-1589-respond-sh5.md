### Added: `deal respond` answers `standard_history/5` on x-deal-v1 deals (#1589)

- A request for `standard_history/5` over `full_history` now gets the holder's `/5` card in evidence-interop's signed reply, the card `deal standard-history card` derives at the same anchor, so a seller that publishes `/5` can answer. The holder's declaration and answering policy still decide who is answered. A `/5` card is as of the newest checkpoint: a request pinned to an older one, a store in the older layout, no checkpoint yet, or a declaration changed since the last checkpoint is refused with a signed `coverage_unsatisfiable`; a deal whose agreed time is more than 300 seconds later than its first witnessed time cannot be counted, so the request is refused with a signed `no_such_subject` (SH §11.2). With a witness configured, the reply is made only once the anchor and every earlier checkpoint the handover carries have a receipt from the configured witness (a profile joined to a host: the host's, or its own for checkpoints registered before it joined), until then the request is refused with a signed `coverage_unsatisfiable` and the answer's `note` says to ask again after the next `deal tick` (#1594). The first reply to the newest checkpoint keeps its card and the handover it was counted from, and every later reply to that pin carries the same card while it is the newest checkpoint and the declaration and policy are unchanged (`deal standard-history card` for `/5` returns that kept card too), so a witness receipt that arrives or changes afterwards cannot make two signed replies to one pin differ (#1594). `standard_history/3` and `/4` requests are held as before.

### Added: the x-deal-v1 report says what you chose (#1590)

- `deal report` on an x-deal-v1 deal adds `you_chose` to your own copy: one "you chose <label>" line for each answer you gave on a check, in the labels the host showed with the approval (`--shown-options`), else the check's own option label. No counterparty, adjudicator or audit copy carries it.

### Fixed: help and messages (#1591, #1592)

- `deal respond --help` now names `standard_history/5` and has a description line (#1589).
- `deal report --bundle` help no longer says an adjudicator sees all of a deal's records: the adjudicator's copy carries your deal-book records and the records your report relies on but no offer, and the signed offer is sent beside it (#1591).
- `deal offer --out` on a file that already exists is refused in plain words naming the file, before anything is sealed, instead of "operation failed" after a sealed offer (#1592).
- The deal skill says `share.item_name_notice` is spoken verbatim even though the result says `voice: silent`, and marks `deal disclose --share` as x-deal-v0 only, pointing x-deal-v1 deals to `deal report --share ... --bundle` (#1592).

### Added: the deal journal says which of a deal's own steps it lacks (#1582)

- `deal`: `Store.DealJournalView` reports which of a deal's own steps the held journal lacks, and `Store.Authorize` answers "could not check" (`xdealv1.CouldNotCheckError`) when a missing step could change an authorization, or a pick by place has a record the view lacks between its latest readable options step and itself (#1582). It lands in the root module (PR #1593); capsulectl picks it up with the pin bump after the next root release.
- `deal`: two identical steps of one deal no longer lose the second's pending append; `Steps`, `DealJournalView` and authorization now see it (#1597). It lands in the root module (PR #1601).
