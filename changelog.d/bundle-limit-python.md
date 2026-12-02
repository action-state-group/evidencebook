<!-- changelog: python/CHANGELOG.md -->
### Changed: `MAX_BUNDLE_BYTES` (64 MiB) bounds `read_bundle`; `MAX_REPLY_BYTES` stays 8 MiB (#1224)

- Go's `MaxBundleBytes`, so a bundle the Go reader verifies is read here too. `MAX_BUNDLE_VALUES` (5,000,000) is checked before decoding.
