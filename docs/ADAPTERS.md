# Adapters

The x402, ACP and UCP adapters, their fixtures and their vendored schemas live
in capsule-evidence, under `go/store/adapter`. Their documentation is
[docs/store/ADAPTERS.md](https://github.com/action-state-group/capsule-evidence/blob/85ee209df92fe596dbe6a251f4bd056dc1f121a7/docs/store/ADAPTERS.md).

The `adapter` packages here re-export them, and `evidencebook adapt` runs them
on your own files:

```bash
go run ./cmd/evidencebook adapt ucp -policy trust-policy.json checkout.json
go run ./cmd/evidencebook adapt ucp -declare
```

To try one on the published fixtures, read them from the pinned module:

```bash
go mod download github.com/action-state-group/capsule-emit/go
td=$(go list -m -f '{{.Dir}}' github.com/action-state-group/capsule-emit/go)/store/adapter/ucp/testdata
go run ./cmd/evidencebook adapt ucp -policy $td/trust-policy.json $td/checkout-positive.json
```
