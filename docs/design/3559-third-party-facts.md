# A third party's own word on a deal row (actionstate#3559)

Status: design note, not ruled, no code. Nothing here changes code or a spec.

Sources: [the issue](https://github.com/action-state-group/actionstate/issues/3559), Steven's direction to build on the
"Every key on a deal, and who holds it" table
([comment](https://github.com/action-state-group/actionstate/issues/3559#issuecomment-8098957062)) and Sherlock's reading of
it (Buzz `9a536186`, relayed by the coordinator): no new role; fill the payment company and carrier boxes, add the bank;
beside them the weaker case of a party that signs nothing for us; the agreement names which outside key counts for which row.
Code read at `7113b0da6`. `P` is `deal/go/dealprofile/x-deal-v1/PROFILE.md`, `P0` is the x-deal-v0 one, `I/` is
`deal/go/internal/deal/`.

## 1. The frame

A third party states a fact about one row and decides nothing. It is one of three outside parties: **payment company**,
**bank**, **carrier**. Each speaks in one of two strengths, which a page never merges:

| Strength | What it is | A page says | Counts for the row |
|---|---|---|---|
| **Signed by them** | its own signed object, under a key or domain the agreement names | "{party} signed: …" | yes, if it is signed over this agreement |
| **Recorded by us** | its email or API answer, sealed by the holder | "{holder}'s record of {source}'s email: …" | no, kept as evidence |

A signed object from a party the agreement does not name is evidence, not the answer. An email whose sender signature
(DKIM) checks out is still in the second row: it is stronger than one without, and the page says which.
This changes the issue's "one record, three sources": one record, with the source and the strength stated in it.

## 2. What the code does today

- **"Built for x402 and AP2 objects" means held by digest, not checked as a payment company's word.**
  `note --object` seals `{type, digest}` of `ap2.payment-receipt`, `ap2.checkout-receipt`, `x402.receipt`,
  `delivery.proof` and others; nothing is read from the object and its signature is not checked
  (`I/deal_wrapped.go:33-41, 78-91`). The x402 payee leg reads the facilitator's settlement response and wraps the
  receipt, again without checking a signature (`deal/go/settlement/build.go:90-118`). It is sealed by the payee, a party.
- **Email.** x-deal-v0 seals a DKIM-signed email with the key record captured at that moment, and `verify-email`
  re-checks it offline (`P0:343-373`, `I/deal_merchant_email.go`). On a v1 deal `note --kind evidence --email` works
  (run at this head), but into the journal, which is never sent (`P:117`): no dispute copy carries it. Noting the same
  email twice seals two records (same run). The words name the sender "merchant" and say "merchant-confirmed", which is
  wrong for a bank.
- **Carrier.** A delivery record's `carrier` and `tracking` are the shipping side's statement, never shown as the
  carrier's (`P:284-287`).

## 3. What the protocols already give

| Object | Signed by | A third party can check it later |
|---|---|---|
| UCP AP2 `merchant_authorization`, [order webhooks](https://ucp.dev/latest/specification/shopping/order/) | the seller (a party) | yes, key in its profile |
| [x402 receipt](https://github.com/x402-foundation/x402/blob/main/specs/extensions/extension-offer-and-receipt.md) | the resource server (the seller), not a payment company; no amount in it | yes |
| x402 facilitator settlement response | nobody | no |
| [AP2 Payment Receipt](https://ap2-protocol.org/ap2/payment_mandate/) | the merchant payment processor; says a payment succeeded or failed, not that it was refunded | signed, and returned to the shopping agent; the pages read name no way to find the key |
| [ACP webhooks](https://github.com/agentic-commerce-protocol/agentic-commerce-protocol), [Stripe webhooks](https://docs.stripe.com/webhooks) | shared-secret HMAC, merchant side | no |
| [PayPal webhooks](https://developer.paypal.com/api/rest/webhooks/rest/) | PayPal key, delivered to the merchant | yes, but the buyer never receives it |
| The processor's or bank's ordinary email | the sender's mail domain (DKIM), when it signs | yes, if the key is captured in time |

So for a **refund**, the one payment-company signature a buyer can hold today without anyone building anything is an
email's DKIM.

## 4. The record

A deal-book `statement` gains one member, `outside`, as it gained `order` (`P:351`), so no new record type:

- `row`, `role` (`payment` | `bank` | `carrier`), `source` (`signed` | `email` | `api`);
- `commitment`: salted, over the digests of the exact message bytes and, for email, of the captured key records, the
  key's source (`dns` | `supplied`) and the DMARC records. The record carries no name, address, card digits or amount
  from the message. The holder gives a named reader all of these and the nonce together, so the reader can recompute the
  commitment and re-check the signature offline. A key the holder supplied never counts as a checked sender.

Either side may seal one, on any deal, with empty `statements` (unlike `order`, which is the buyer's only and needs a
named adjudicator). It is sent to the other side, which must receive it to count later records (`P:351`), so both books
name the same commitment. The row's `relied_on` lists it, so a copy of that row carries it. Readers from before the
member refuse it: both sides and the adjudicator update first. It is a one-way door.

A reader who was not given the bytes can show only what the holder states: source and strength, as the holder's
statement. It cannot check a signature or see that two records hold one message.

**Who is named.** The agreement gains an optional `outside` list: `{role, row, key | domain}`. A third party whose key
or domain is a party's, or bound to a party's operator, is shown as "not independent", as a referee is
(`I/deal_v1_independence.go`). It is shown, never dropped.

**What a signed object is.** The signer's own JWS or COSE object unchanged, never a company format. It may cover the
agreement digest ("signed over this agreement"); otherwise it is tied "by a number a party's record states" (payment
reference, order or tracking number), and the page says which of the two.

**Tying a message to a payment.** Only what the signature covers is read: for email, the signed headers and the signed
body (DKIM need not sign `Subject`, and may sign only part of a body; an amount found outside the signed bytes is not
the sender's). What must match depends on the object: a payment or refund statement, its reference, amount and currency;
a carrier's event, the tracking number and what happened; an AP2 Payment Receipt, the mandate it names by hash, with the
amount read from that mandate. With no match in the deal, or two, it is kept as evidence.

Such a match is shown and named "matched by number". It does **not** count: a reader of one deal cannot see whether the
same object, number or transaction is also shown on another. A signed object **counts** only if what was signed covers
this deal's agreement digest.

**What each source does not show.** DKIM: this domain signed these fields; not that money moved, nor that they are still
true. API answer: what the holder says it was told. Signed object: the key holder said it; not that it is so.

**Repeats and changes.** The holder checks the signature first, then drops repeats: by the passing signature aligned
with the sender (one record however many signatures a message has), and where none passes, by the digest of the bytes.
So a signed email under other transport headers seals nothing new (an unsigned one does, and both are only kept), and an edited copy that keeps the old signature fails
the check and is recorded as failed, not dropped. Forwarded as an attachment: the original bytes survive and still
check. Forwarded inline: the signature is lost, so it is "recorded by us, sender not checked". Unsigned fields can be
edited without failing, which is why they are not read. Old, or about another payment: where amount or reference
differ, it stays unattached. Key rotated: the key captured at sealing still verifies; if it was already gone when first
seen, the page says "cannot be checked".

A later reader, offline, learns that the signature matches the key the holder disclosed. That the domain published that
key (`key_source: dns`) is the holder's word, unless the reader still finds it in DNS.

## 5. One case: a $45 card refund

1. The row is "refund of $45.00". The agreement names the shop's processor, `pay.example`, for the payment row.
2. The processor emails the buyer: refund of $45.00, reference R-81. The buyer's agent seals it: DKIM passes, domain
   matches, and the signed body's amount and R-81 match this one row and the seller's refund leg. The book gets
   `source: email`.
   The page: "Buyer's record of pay.example's email (sender signature checked): refunded $45.00." The row's check
   does not change.
3. The email is forwarded to the buyer's other address and noted again. Attached: same signature, nothing new is
   sealed. Inline: a second, weaker record that says the sender was not checked; it adds nothing.
4. It arrives twice from the processor: same signature, nothing new is sealed.
5. Dispute: the dispute copy carries the record; the buyer gives the adjudicator the bytes, the key and DMARC records
   and the nonce; the adjudicator recomputes the commitment and re-checks DKIM against them, offline. It reads: the
   signature matches the key the buyer disclosed for the processor's domain (that the domain published it is the
   buyer's word, unless DNS still shows it). It does not read: the money reached the card. For that the bank's own word
   is needed, which today is again an email.
6. Had the processor signed its own statement of the refund, over the agreement digest and under the key the agreement
   names, line 2 would read "pay.example signed: refunded $45.00" and count for the row. Signed with only R-81, or an
   AP2 Payment Receipt (which reports a payment, not a refund), it is shown and does not count.

## 6. #3408 and #3407

#3408's carrier event is this record with `role: carrier`, `source: signed`; until a carrier signs, its email is
`source: email`. No carrier-only format. #3407's "signs but keeps no book" kind is the first strength of section 1,
so that record serves it; this note adds no link between deals.

## 7. Order of work, if ruled

1. `outside` for email on v1 (words that do not say "merchant", one seal per message, carried to a dispute copy).
2. The agreement's `outside` list and signed objects (#3408, then AP2 receipts for payments).
3. API answers, one rail at a time.

## 8. Questions for Steven

1. **May an email, even with its sender signature checked, count for a row?** Recommend **no**: it is our record. Only
   an object the named party signed for the purpose counts.
2. **Does a counted word change the row's status?** Recommend **no**: the page shows it on the row; status stays what
   the two books say.
3. **Must the agreement name a third party for it to be kept?** Recommend **no**: anything is kept; naming is needed
   only to count. A buyer's own bank is never required, since naming it tells the seller who it is.
4. **May the record travel to the other side as a commitment?** Recommend **yes**, sent like an order commitment, the
   bytes opened only to a named reader. The alternative, holder's journal only, cannot reach a dispute.
5. **Do we ask third parties for a format of ours?** Recommend **no**: take their own signed object, and their ordinary
   email until then.
6. **May a signed object that does not cover the agreement digest count?** Recommend **no**: the same refund could then
   be counted on two deals. It is shown, named as matched by number. The cost: nothing counts until a third party signs
   over the digest it is given.
