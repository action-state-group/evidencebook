### Added: x-deal-v1 pairs and originals signed with ML-DSA verify (#1355)

- `dealprofile/xdealv1`: `VerifySent`, `VerifyBook` and `VerifyReport` verify a pair whose record is
  signed with ML-DSA-65 or ML-DSA-87. Such a pair's `key_id` is the key's thumbprint, as AAC
  defines it, and the pair carries the key in a new member, `public_key`; Ed25519 pairs do not
  change. `Pair`, `BookPair` and `ReportPair` take the ML-DSA public key as an optional argument,
  which an ML-DSA envelope needs. The Rust and Python readers of `evidencebook_deal` read such
  pairs too.
- `capsulectl`: the originals stores that `capsulectl-book` and `capsulectl-deal` open themselves
  accept records signed with an ML-DSA key listed in the profile's `trusted_cose_keys`.
- `deal`: on a shelf that signs its records with an ML-DSA key (`ShelfConfig.RecordIdentity`), that
  key is the one an offer names, and every pair the store builds carries it. A holder builds and
  verifies the counterparty's half when either side signs with ML-DSA. `xdealv1.SignerKeys(shelf)`
  is what `Pair`, `BookPair` and `ReportPair` need for a shelf's own records.
- An adjudicator still signs with Ed25519: `xdealv1.SealRuling` refuses an ML-DSA shelf
  (`ErrAdjudicatorKey`) before anything is appended.
- The root package adds `ForeignBundleWithKeys` and `OpenOriginalsFileWithOptions`.
- `capsulectl-book`: a store directory that holds an ML-DSA-65 record key (`record-key.json` and
  its seed) signs its records with it; no command creates one yet. With the capsule-cli it now
  requires, `publish` works on such a book when the profile lists the key in `trusted_cose_keys`.
- Nothing signs with ML-DSA by default yet, not every command reads an ML-DSA record yet, and the
  payment check does not read an ML-DSA signed leg yet (agent-action-capsule#911).
- `capsulectl-deal`: a deal store whose directory holds an ML-DSA-65 record key runs an
  x-deal-v1 deal under it: the key names the party, signs every record and the sealed report, and
  `verify --bundle` checks them with the keys in `trusted_cose_keys`. A missing seed, or both key
  files lost, refuses to write; nothing falls back to Ed25519. Not yet for such records: an HTML
  page (refused), an x-deal-v0 deal's report (refused), and payment checks over ML-DSA legs
  (evidencebook#1552). No command creates the key yet.
- `capsulectl-book`: window chains and report coverage are checked with the ML-DSA keys in
  `trusted_cose_keys`.
- `spec/verification-display-v0.md`: a bundle whose only shortfall is a checkpoint the page did not
  check is drawn as incomplete with its records, never as verified (section 8, I1). The
  `testdata/viewer-core-text` corpus drops its "failed, records still shown" banner case (#1554).
  A behavior change: a page whose witness receipt, parent log's witnessed checkpoint or gating
  category coverage failed is failed and shows the refusal, so it hides records that case showed.
- `capsulectl-book` and `capsulectl-deal` answer a correlation request with every record whose
  `subject_ref` or `correlation.exchange_id` is the identifier. Before, a record that had an
  `exchange_id` was answered under it alone, and a record citing a subject root was answered under
  that subject's id; citing one now puts a record under nothing. So a responder may disclose a
  record it did not before (evidencebook#1513, through the store these now require).
