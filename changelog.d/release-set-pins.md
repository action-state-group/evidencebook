- The repository pins release set 1 (`release-set.pin`) and its CI fails when `capsulectl/` or `report/` modules, or the built
  capsulectl binaries, fall behind the set; they may run ahead of it, as capsule-cli's may (`docs/RELEASE-SET.md`).
  `release_set_drift.py artifacts` takes `--pins`, and a set cut now holds `capsulectl/go.mod` to the set's versions
  (company-internal-all#214).
- capsulectl: `deal admit` recognizes a reused capsule-engine output by its refusal code, `CodeAdmitOutputReused`, not by the
  text of the library's reason (evidencebook#1487).
