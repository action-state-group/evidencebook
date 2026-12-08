<!-- changelog: python/CHANGELOG.md -->
- The store now comes from capsule-evidence's `capsule-emit-store`, which
  `evidencebook` re-exports, module for module; `evidence` and `row_status` stay
  here. It requires `capsule-emit>=0.18,<0.20`, and its direct reference to the
  store means it cannot be uploaded to PyPI until the store is there. A range of
  checkpoints is now also answered when asked for as `checkpoint_range`
  ([capsule-evidence#537](https://github.com/action-state-group/capsule-evidence/issues/537)).
