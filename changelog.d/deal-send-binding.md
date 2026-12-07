### Added: a deal payer send can commit what authorized it with the send (#1365)

- `deal.SendIn.Binding` is called once `Before` has returned nil, and its bytes are stored in the send's own row, in the transaction that commits the send; `deal.Send.Binding` reads them back. The store keeps them opaque.
- `deal_v1_sends` gains a `binding` column. `deal.Open` adds it to a store created by the previous schema.
