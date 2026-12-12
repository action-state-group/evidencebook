### Fixed (capsulectl-deal): the words that caused a pause are refused as its approval

`deal note --kind approval --choice confirm_limits` now refuses a `--said` that repeats words the user already said at or before the pause (the opening words, an earlier intent note's words, the proposal's own words, an earlier answer or a user message). The user's answer to a pause is what they say after being shown it. ([#1572](https://github.com/action-state-group/evidencebook/issues/1572))

### Changed (docs): the disclosure pack profile's section 6 states the shown-log exception

A signed asker's `policy_declined` of a counterparty-only answer reads `MISMATCH` when it shows a responder-signed record naming it in the log that answered and states that its carriage authenticated the request; that rests on the asker's own statement, which no third party can check. The shared vectors follow capsule-evidence. ([#1574](https://github.com/action-state-group/evidencebook/issues/1574))
