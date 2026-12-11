### Changed: the corrected policy check from capsule-evidence (#1568, #1467, #1558)

- The store is pinned at capsule-evidence `a5112f014c33` (capsule-evidence#821). The policy check reads more honest refusals as something other than `policy_mismatch`: a derivation that does not apply to the subject asked reads `MATCH`, and a refusal the asker's own evidence cannot decide (a signed asker's `policy_declined` where only a counterparty is answered or a signed budget is finite; an `exchange` or `correlation` subject resting on the asker's own list) reads `NOT_CHECKED`. Disclosure pack profile section 6 says so.
- **Breaking:** reading an earlier policy lists `standard_history/5` only when the caller says the book answers it (`EarlierDefinitions.StandardHistory`).

### Fixed: capsulectl and the report pages

- `deal check` no longer refuses a payment, a cancellation or any other record of it because the item the agent chose has a name of 24 characters or more (#1067). Counterparty identifiers, phone numbers and email addresses are still refused, and the refusal no longer calls every such hit a counterparty identifier.
- After the user confirms new limits, the line says only what changed: the money limit or the lowest price if it moved, and each action now allowed (#1068).
- A shared copy is no longer refused at random because a record log's id happens to contain a short private number (#1342).
- A new x-deal-v0 receipt page no longer says "limit limit" on the payment row (#1288). A report already sealed keeps what it sealed.
- `deal ruling --help` shows a value for `--decided-by`, and an error from the read-only `deal ruling check` no longer speaks of paying (#1391).
- `book backfill run --case-books`: the pass summary no longer says it retained 0 Tier B Capsules when its cases retained some (#1273).
- A report over case books says what its "imported" mark means: added later from older logs, on the holder's word (#1274).
- The case-set check accepts the holder's checkpoint key in any letter case (#1278).
- The deal skill: a "refusing to seal" error is told to the user, never worked around. After a pause the user said yes to, the agent only names the button; after a no, it asks them to press nothing (#1141).
