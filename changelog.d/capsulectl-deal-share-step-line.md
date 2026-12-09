<!-- changelog: capsulectl/CHANGELOG-deal.md -->
### Fixed: a shared report's step line says the step in words (#1446)

- A step with no wording of its own, such as the task authority or the other party's acceptance, had the internal kind name (`task_authority`, `acceptance`) as its `line` in a shared copy. Every step kind now has a plain sentence, and an unknown one says that the copy has no description for it. Copies already sealed are unchanged.
