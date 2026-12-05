### Changed: `capsulectl book` help calls the re-grade blind, not human (#1315)

- The `record` line of `capsulectl book --help` now ends "a blind re-grade" instead of "a human re-grade", and `book record append adjudication --help` says the judged report "was blind re-graded" and that the row seals "one blind re-grade", put on "the re-grade day", instead of naming a person or a human re-grade: the re-grade's rater is whoever the user designates, as the report pages' "blind check" wording says. The rating's schema id `human-rating/v1` is unchanged.
