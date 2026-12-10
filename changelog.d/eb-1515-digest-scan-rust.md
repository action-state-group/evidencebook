<!-- changelog: rust/evidencebook/CHANGELOG.md -->
evidencebook-deal: the personal-data scan no longer refuses a record for digits inside a prefixed digest: `sha256-` or `sha256:` and 64 lowercase hex digits, as in `local-gguf/sha256-<hex>`, are not read as a raw phone number. A phone number beside such a digest is still refused (evidencebook#1515).
