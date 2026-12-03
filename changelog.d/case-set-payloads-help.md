### Fixed: `book case set seal --help` says `--payloads none` withholds every payload (#1260)

- `capsulectl book case set seal --help` said `--payloads none` withholds "the payloads, the conversation text", which read as if only the conversation were withheld. It now says what `none` has always done: every record's payload is withheld by digest, the judge reports and the conversation text alike, while every record's Capsule and header still travel. `--payloads selected` carries every payload. Behavior is unchanged.
