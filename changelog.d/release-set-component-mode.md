- Release set: `pins` takes capsule-cli's own pin file (`"component": "capsule-cli"`), whose `go.mod` may be newer than the
  set but not behind it, replaced, or off main, and `manifest --online` now checks that the set's `capsule-cli` commit
  requires the set's Go module versions.
