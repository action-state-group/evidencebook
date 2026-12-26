### Fixed

- A `reconcile` or `close` claim whose body the page cannot read, and a claim of
  another known type that carries such a body, is drawn and counted as failed,
  with its stated sufficiency and verdict withheld; before, it read as met
  (#3541).
- A claim of a type the page does not know reads as "could not be checked" and
  "evidence: unknown", and is never drawn or counted as met or satisfied
  (#3541).
