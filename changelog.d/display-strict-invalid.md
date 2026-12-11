### Changed: a bundle whose strict verdict is `invalid` is not Verified

- Verification display (`spec/verification-display-v0.md` sections 1 and 6.2): a bundle whose strict verdict is `invalid` is not Verified, so its page draws the refusal. One exception: when the only failure is records that claim no log position, the page shows them and its banner reads incomplete instead of failed (agent-action-capsule#913).
