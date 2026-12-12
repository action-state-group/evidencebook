<!-- changelog: capsulectl/CHANGELOG-deal.md -->
### Fixed (capsulectl-deal): the words that caused a pause are refused as its approval

`deal note --kind approval --choice confirm_limits` now refuses a `--said` that repeats words the user already said at or before the pause (the opening words and delegation, and each intent note's words, delegation and reason, the proposal's own included); an earlier answer is never a repeat, so a "yes" at a second pause passes. The user's answer to a pause is what they say after being shown it. ([#1572](https://github.com/action-state-group/evidencebook/issues/1572))
