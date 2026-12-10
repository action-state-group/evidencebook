### Changed: codes and wording of `Store.Admit` refusals (#1487)

- Package `deal`: `Store.Admit`'s refusal of a capsule-engine output another admit already carries now has the code `CodeAdmitOutputReused` (`"admit-output-reused"`), with that admit's digest in `Args`. Its `Reason` now reads: "this capsule-engine output is already used by admit …, and an output can admit one deal only: run `capsule-engine admission evaluate --admit FILE` again for this deal". A caller that matched the old text should match the code instead.
- The refusal of a second decision for a deal (`CodeAdmitAgain`) now reads: "…, and a deal has only one; Store.Agree uses that one. To decide again, start a new deal".
