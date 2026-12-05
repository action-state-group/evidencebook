### Changed (breaking): the root package imports no capsule-engine or deal package (#1282)

- `go list -deps` of `github.com/action-state-group/evidencebook` names no capsule-engine, `deal` or `dealprofile` package, and CI checks it. The engine's front door is package `agentact` (`agentact.RecordAct`, `agentact.EvaluatePack`, `agentact.Options`), which replaces `Book.RecordAct`, `Book.EvaluatePack`, `EvaluateOptions` and `RecordTypeAgentAct` (`agentact.RecordType`); none of them was in a release.
- `Book.Append` no longer checks an `agent_act` record's act: that check is `agentact.RecordAct`'s, and `agentact.EvaluatePack` refuses a book holding an act it cannot read with `ErrInvalid` naming the record. A caller that appends an `agent_act` with `Book.Append` directly is no longer checked.
- New: `Book.QueryCommitted` answers as `Query` after committing a record a failed append left stored but pending, under one lock; `agentact.EvaluatePack` reads the acts with it, so an unreadable act left pending is refused rather than sealed past.
- `agentact.RecordAct` checks the act's canonical form, the bytes the book seals, and refuses an act two of whose top-level member names differ only in case (the engine's decoder folds the case of member names, so such an act could read differently as written and as sealed).
- `Book.SealResultOnce` and `Book.QueryCommitted` refuse a released book with `ErrReleased`.
- `Record` values the book returns also carry their own copy of the header's `Reproduction` marker.
- New: `Book.SealResultOnce` seals an Evidence Result at most once, under the book's own report lock, looking in the committed log (after committing any record a failed append left pending). The derived, window and pack reports use it, so a Result left pending by a substrate failure is found on the retry instead of sealed twice.
- The Examples that run capsule-engine (`Example_admitAPeer`, `Example_staple` and the front door's `ExampleEvaluatePack`) moved to package `agentact`.
- Migration step, after this merges: `report/go.mod` pins this library at the pull request's own commit, which carries `agentact`, until a follow-up pin bump moves it to the main merge commit.
