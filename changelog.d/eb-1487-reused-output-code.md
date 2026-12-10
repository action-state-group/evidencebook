### Added: a code on the reused-admission-output refusal (#1487)

- Package `deal`: `Store.Admit`'s refusal of a capsule-engine output another admit already carries has `Code` `CodeAdmitOutputReused`, with that admit's digest in `Args`. Its `Reason` is unchanged.
