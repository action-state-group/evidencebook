### Changed: `book report build` pages name the command that re-checks them (#1144)

- The plain bundle page and the contract page `capsulectl book report build` writes show `capsulectl verify --bundle <file>` in "For checkers", with the file's own name (quoted when the shell would read it), so a checker who opens the page sees the command that re-checks that file (capsule-viewer#532).
