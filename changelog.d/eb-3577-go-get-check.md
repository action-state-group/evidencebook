- **Release: a Go module a consumer cannot fetch stops the release before it is published** (actionstate#3577). After
  tagging, the release runs `go get` on every package of each Go module from an empty module cache with Go's default
  proxy and checksum database. `report/go` and `deal/go` v0.47.0 fail this way on their own.
