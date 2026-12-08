### Added: the receipt page of a guest run (`deal report --guest-run`)

- `capsulectl deal report --guest-run` (with `--html`, on an x-deal-v1 deal): the receipt page of a guest run, which takes no dispute, offers and announces none and says "You cannot dispute a deal in the guest run." (capsule-viewer's `guestRun` option; evidencebook-skills#990). Without the flag the page is written as before. The records and their dispute window are unchanged.
