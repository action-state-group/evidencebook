- **The capsulectl release carries `capsule-engine`.** Each `capsulectl/v*` release from now on
  includes `capsule-engine-vX.Y.Z-{os-arch}` for linux/amd64, linux/arm64 and darwin/arm64, built
  from the capsule-engine version `capsulectl/go.mod` pins (the file name carries the capsulectl
  version, not the engine's; `go version -m FILE` prints the engine's), listed in `SHA256SUMS` and
  covered by the release's build attestation.
