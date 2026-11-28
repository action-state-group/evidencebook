<!-- changelog: capsulectl/CHANGELOG-deal.md -->
### Fixed: `deal report --share audit` writes an audit copy of a paid x-deal-v1 deal (#1120)

- **The bug.** An audit copy of a deal with a payment leg was always refused: the share gate read the exact file, and the leg's own `payment_ref` sits whole in its signed settle record, where the gate found it as a private value.
- **The fix.** The audit copy carries the signed leg whole, as the counterparty's copy does, and the gate scans it with the payment reference blanked by structure. The reference is a rail reference, not a personal detail; like the parties' keys it lets an outside reader link the payment across copies. Every other held value, a card number included, still refuses the copy.
