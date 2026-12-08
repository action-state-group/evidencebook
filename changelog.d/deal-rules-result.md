- `capsulectl-deal`: `deal check` on an x-deal-v1 deal now keeps what the pinned `guard check` read, as a
  `rules_check_input` record on the private book `deal/<id>/rules`, named by the verdict's `rules_input`. The new
  `deal rules-result --deal <id> --check <check id>` replays it and seals an Evidence Result with one claim per rule
  (evidencebook#1379).
