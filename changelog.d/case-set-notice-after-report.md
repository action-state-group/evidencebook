### Changed: a case-set page's notice follows the report (capsule-viewer#963, #1300)

- On a page `capsulectl book report build` writes over a case set, the case-set notice (how many cases, what each carries, the limit, each case's line) is now the element directly after the report instead of above it, so the page opens with the report's title band. Its words and markup are unchanged. `capsulectl book report build` writes it there too: capsulectl now requires `report` at main 871b0904 (#1301).
