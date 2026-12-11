- The Basic History profile's correlation rule (`spec/personal-agent-history-profile-v0.md`) follows ER
  (`draft-mih-agent-evidence-request`) -01 §3.1.1: a record's `subject_ref` is always a correlation
  member, the profile designates `correlation.exchange_id` as an equivalent one, and a record is in a
  correlation answer when the whole value of either is the identifier. A host gives the deal's reference
  to every step of the deal. Under a steps-only rule, as `capsulectl deal` follows for the reports,
  Results, shares, compositions and rules records it seals, it gives it to no record about the deal. A
  deal with a step sealed without the reference is not eligible for a Basic level History. What
  capsulectl seals does not change: the steps of an x-deal-v1 deal already carry the deal id in
  `subject_ref` (evidencebook#1513).
