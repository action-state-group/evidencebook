### Changed: `capsulectl book doctor --probe` asks `history_card/2` (evidencebook#1011)

- `--probe` asks checkpoints, then `history_card/2`, and verifies both; it no longer asks `history_card/1`, which Steven's simplification ruling retires as an asked form. The node still answers `history_card/1` to anyone who asks it. The `probe_history_card` finding keeps its name and says which form it asked. The command repins the evidencebook library at 34dffa10, which carries the change (#1016).
