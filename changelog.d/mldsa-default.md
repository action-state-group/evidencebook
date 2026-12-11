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
