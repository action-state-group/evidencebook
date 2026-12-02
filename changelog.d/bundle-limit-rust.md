<!-- changelog: rust/evidencebook/CHANGELOG.md -->
### Changed: `MAX_BUNDLE_BYTES` is 64 MiB (#1224)

- The most a bundle may hold is 64 MiB, as Go's `MaxBundleBytes`; a reply stays at 8 MiB. `MAX_BUNDLE_VALUES` (5,000,000) is checked before decoding, as Go's `MaxBundleValues`.
