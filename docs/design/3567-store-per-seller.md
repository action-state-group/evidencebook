# A separate store per seller (#3567)

Status: proposal. Nothing here is built until it is read.

## The rule and the test

By default a person's agent shows a different record key to each seller (Steven, 2026-12-26). A record key alone does
not do it: the buyer's agreement also carries the checkpoint key and the shelf log id (`deal/go/open.go:470-471`), and
every Capsule carries the profile's name as its `operator` (`deal/go/internal/deal/deal_shelf.go:157-159`). So four
things change together, per seller: **record key, checkpoint key, log id, operator name**.

Test of the built thing: two sellers put their full copies of a deal with the same buyer side by side and find no value
that identifies the buyer in both, apart from what the buyer gave each to deliver and to pay. Protocol constants, roles
and a shared pack digest are the same for any buyer and do not count. It is described as "your records do not match
across sellers", never "sellers cannot match you": the paying account can still show.

## Shape

One **store per seller**, not many keys inside one store. A shelf has one signer, one record identity, one checkpoint
key, one cadence log and one operator (`capsule-evidence` `go/store/shelf.go:42-57`, v0.13.1). A store per seller keeps
all of that as it is, record format and readers included.

- **capsule-evidence, first.** A way to derive a seller's keys, log id and operator name from one kept secret, and to
  open a set of such stores as one person's: list them, open one, run the cadence of each.
- **deal tools, second.** A deal is opened in its seller's store, chosen when the offer is received or made and fixed for
  the deal. Commands that take `--deal` find the store by deal id. Listings and `status` read across stores.

Which store a seller gets: the one for the seller the person names. A seller's key in an offer is the only identity the
tool has for them before agreement; how two shops under one owner, or one shop with a new key, are treated is open.

## Keys from one secret

One root secret, kept where the profile's signing key is kept today. Each seller's record key, checkpoint key, log id
and operator name are derived from it and a random seller index, each with its own label, so no two can be computed from
each other without the root. The backup stays **one file**: the root. The list of seller indexes is not secret and is
rebuilt from the stores; a lost store's records are gone either way, as today.

ML-DSA: the 32-byte record seed (`internal/plugin/recordkey/recordkey.go:32-39`) is derived the same way.

No derivation exists in the code today. The function and its labels need a written test vector before use.

## What the witness sees

Today one cadence log per profile (`deal/go/internal/deal/deal.go:1363-1367`). With a store per seller: one log per
seller, each registering under its own key and log id. The witness does not learn from the records that they are one
person's, but it can see the same network address and matching tick times. Jitter per store and a host that stamps for
many people reduce this; neither is proved to hide it. So the claim stays about sellers, not about the witness.

The cost is one registration and one checkpoint per seller per tick.

## Old deals

The existing store stays as it is and stays readable; its deals finish in it, under its keys. Only new sellers get new
stores. Nothing is re-signed or moved. Sellers who already hold the old keys can still match each other on those deals,
and on any later deal a person chooses to keep with the old store.

## The History card (a separate question for Steven)

A card is counted from one shelf and signed by that shelf's signer (`go/store/cadence_history_card.go:108-132`). With a
store per seller, one card covers one seller. A card over several stores has to name the keys it counts as its holder's,
which shows those sellers' deals are one person's: the person's own choice when they show it. Whether such a card
exists, and its format, is **not decided here**.

## Not covered

The delivery address, name, contact and the paying account are given to the seller to do the deal. No key change hides
them.
