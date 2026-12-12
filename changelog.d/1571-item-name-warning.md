<!-- changelog: capsulectl/CHANGELOG-deal.md -->
### Changed (capsulectl-deal): a copy for someone else warns that the item name goes into it

`deal report --share`, `deal disclose --share` and the x-deal-v1 report copy now say, on the share's own confirmation (`share.item_name_notice`, one line, no extra pause), that the item name goes into the copy and that the share check does not find a personal name inside an item name (it finds numbers, codes and emails). The warning is for the counterparty, adjudicator and audit copies of a deal that states an item; your own copy has none. A report's assurance text carries the same limit. ([#1571](https://github.com/action-state-group/evidencebook/issues/1571))
