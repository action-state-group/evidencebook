### Changed: codes and wording of `Store.Admit` refusals (#1487)

- Package `deal`: `Store.Admit`'s refusal of a capsule-engine output another admit already carries has `Code` `CodeAdmitOutputReused`, with that admit's digest in `Args`. Its `Reason` is unchanged.
- The refusal of a second decision for a deal (`CodeAdmitAgain`) now reads: "…, and a deal has only one; `Store.Agree` uses that one. To decide again, start a new deal".
