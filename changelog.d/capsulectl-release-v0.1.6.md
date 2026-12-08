### Changed: `capsulectl` v0.1.6 pins capsule-cli v0.1.6 and capsule-viewer go v0.32.0 (capsule-cli#736)

- `capsulectl/go.mod` requires capsule-cli `v0.1.6` (was a commit pin, 9acb91c6) and capsule-viewer/go `v0.32.0` (was v0.31.0). Report and receipt pages are drawn by the new viewer, with its Technical details section; the presentation fixtures' pages and snapshots follow it. The core's own pages need its `capsulectl-presentation` plugin from capsule-cli's v0.1.6 release.
- The release's core step checks only the capsule-cli files it takes against that release's `SHA256SUMS`: v0.1.6 also lists `capsulectl-presentation`, which the capsulectl release does not carry.
