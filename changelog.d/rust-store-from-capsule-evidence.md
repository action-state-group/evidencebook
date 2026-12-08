<!-- changelog: rust/evidencebook/CHANGELOG.md -->
- The store now comes from capsule-evidence's `capsule-emit-store`, which the
  crate re-exports under the same paths; `row_status` stays here. It is pinned
  by commit, so the crate cannot be published until the store, and before it a `capsule-emit-artifact`
  with record classes, is on crates.io.
  A caller that hands a shelf its originals store must take
  `capsule-emit-artifact` from the same commit
  ([capsule-evidence#537](https://github.com/action-state-group/capsule-evidence/issues/537)).
