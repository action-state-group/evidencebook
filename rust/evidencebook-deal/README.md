# evidencebook-deal

The x-deal-v0 and x-deal-v1 deal record profiles over the
[`evidencebook`](https://crates.io/crates/evidencebook) crate, byte for byte
with the Go packages `dealprofile` and `dealprofile/xdealv1` and the Python
distribution `capsule-evidencebook-deal`. The normative texts are
`dealprofile/x-deal-v0/PROFILE.md` and `dealprofile/x-deal-v1/PROFILE.md` in
the repository; their schemas are vendored here byte for byte.

It is its own crate so the core `evidencebook` crate carries no deal profile,
its schemas or its dependencies (evidencebook#1282). It holds no deal logic
and seals nothing: it returns bytes and plain Capsule members, and the
producer seals them with its own sealer and key.

```rust
use evidencebook_deal as deal;
```
