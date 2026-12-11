<!-- changelog: rust/evidencebook/CHANGELOG.md -->
### Changed: `policy_check` needs the asker's checkpoint evidence (#1560)

Breaking: `RetainedPolicy` gains `log_id` and `PolicyEvidence` gains `checkpoints` (`PolicyCheckpointProof`), so a struct literal of either must name them. A `policy_declined` of an answer the member lists reads `policy_mismatch` only with that evidence, and `NOT_CHECKED` without it.
