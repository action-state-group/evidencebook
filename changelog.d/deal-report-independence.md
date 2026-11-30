<!-- changelog: capsulectl/CHANGELOG-deal.md -->
### Added: the report says when a ruling's adjudicator shares an operator with a party (#1186)

- `deal report --ruling FILE` (the ruling file `deal receive` took, repeatable), with `--binding` and `--revocation` as on `deal receive`, writes `ruling.independence: "shared_operator"` on the ruled row of the sealed x-deal-v1 report when the adjudicator's key is a party's key, or a controller binding ties them at the time a witness your agreement names stamped the ruling. With no binding, no match or no `--ruling`, the row has no `independence` member: the report never says a ruling is independent. It is capsulectl's finding at build time, which a reader cannot recompute from the report alone.
- `xdealv1.ReportRuling` gains the optional `Independence` member, and `VerifyReport` refuses any value but `shared_operator`. The Rust and Python ports are frozen and do not read it (#782).
