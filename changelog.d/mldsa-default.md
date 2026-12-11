### Added: x-deal-v1 pairs and originals signed with ML-DSA verify (#1355)

- `dealprofile/xdealv1`: `VerifySent`, `VerifyBook` and `VerifyReport` verify a pair whose record is
  signed with ML-DSA-65 or ML-DSA-87, reading the public key from the pair's `key_id`. `Pair`,
  `BookPair` and `ReportPair` take that public key as an optional argument, which an ML-DSA envelope
  needs. The Rust and Python readers of `evidencebook_deal` do the same.
- `capsulectl`: the originals stores that `capsulectl-book` and `capsulectl-deal` open themselves
  accept records signed with an ML-DSA key listed in the profile's `trusted_cose_keys`.
- Nothing signs with ML-DSA by default yet, and not every command reads an ML-DSA record yet.
