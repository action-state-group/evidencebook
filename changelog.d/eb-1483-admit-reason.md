<!-- changelog: capsulectl/CHANGELOG-deal.md -->
- `deal admit` says why it refused: the capsule-engine output is already used by another admission decision (get a new one for this deal), or the deal already has a decision. Before, both printed only the conflict line (#1483).
