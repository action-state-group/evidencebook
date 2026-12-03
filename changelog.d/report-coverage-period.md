### Fixed: `book report coverage` prints a case set's period beside its selection (#1268)

- `capsulectl book report coverage` over a case set sealed with `book case set seal --from/--to` prints the set's `period` (`{"from": "...", "to": "..."}`, the object `case set seal` prints) beside `selection`, so its reader sees the period as the run's scope rather than the whole shelf. A set sealed without a period prints no `period` field.
