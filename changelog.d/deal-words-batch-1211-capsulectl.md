<!-- changelog: capsulectl/CHANGELOG-deal.md -->
### Fixed (capsulectl-deal): the words that caused a pause are refused as its approval

`deal note --kind approval --choice confirm_limits` now refuses a `--said` that repeats words the user already said at or before the pause (the opening words, an earlier intent note's words, the proposal's own words, an earlier answer, a platform's returned reply or a user message). The user's answer to a pause is what they say after being shown it. ([#1572](https://github.com/action-state-group/evidencebook/issues/1572))
