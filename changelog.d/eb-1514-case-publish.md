- **`capsulectl book case publish --person` creates a case book** (evidencebook#1514): when the
  profile holds no book for `--case`, publish writes the same first record backfill writes, committing
  the source's id for the person, then the Capsule. A case book no longer needs agent-host rows to
  import. Without `--person` a missing book is still refused, and the refusal names both ways to create
  it; on an existing book `--person` must be the person the book commits. A case whose source names no
  person is still created only by `backfill run --case-books`.
  `book case publish` also refuses a request whose provenance_mode is `backfilled` where no row has
  been imported into the case book.
