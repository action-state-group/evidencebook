### Fixed: `deal verify` on a fresh deal profile, and a sent offer file (#1128)

- **The bug.** After `deal init` and one `deal offer`, `deal verify` listed every cadence entry as failed ("the artifact store holds no record for this entry") and ended with a generic failure, and `verify --capsule` called the file `deal offer` writes "neither shape".
- **The fix.** `deal verify --capsule FILE` checks a sent record (an offer, a decline or a cancellation) offline, as `deal receive` does, and prints `verified`, `record_type`, `deal_id` and `signer`. `deal verify` with no input on a deal profile now says what checks a deal (`deal report --deal ID --bundle FILE`, then `deal verify --bundle FILE`) instead of running a store check the deal profile's cadence log cannot pass.
