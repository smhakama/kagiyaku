# Design skeleton

English translation of [design-skeleton.md](../spec/design-skeleton.md), translated on 2026-12-29 by the AI assistant that drafted the documents. The Japanese version is the source; if the two differ, the Japanese version is correct.

- Status of this document: **a design under consideration.** It has not been reviewed by a human expert. The only prototypes are the samples of the flow of one order, of the flow of discarding shipping keys, and of the watch chain and the in-page check (seen on one version of Firefox only) (`sample/`, [ADR-013](../decisions/ADR-013-sample-go-hpke.md), [ADR-015](../decisions/ADR-015-sample-key-lifecycle.md), [ADR-027](ADR-027-phase2-version2-definition.md)). Performance has not been measured. Do not use this as it is in a production system.
- State: the owner approved it as a skeleton (2026-12-25, [ADR-011](../decisions/ADR-011-skeleton-approved.md)). The points in §8 are not included.
  **The parts added on 2026-12-27** (the restriction on what may be opened, the review staff, the key-keeper program, subscriptions, the double seal, how the billing envelope is made, and so on) came after that approval and
  are based on ADR-016 to 018, 020, 023 and 024. The drafter presented the proposals, and the owner approved them together.
- **Only a part has been run and checked in the sample.** The sample contains: the round trip of the envelope for one order, the per-person limit on the number of openings and the opening record,
  the monthly keys split into order keys and shipping keys, the re-sealing at shipping, and the flow of discarding keys whose period has ended.
  **Everything else in §1 to §9 (signatures, match values, the billing envelope, the long-term archive, the double seal, subscriptions, the review staff, the key-keeper program, the restriction on what may be opened, mail, payment) is a design on paper only.** The sample for §10 (Watch) is described in the next item.
- **The part added on 2026-12-29 (§10 Watch) belongs to Phase 2.** It is not included in Version 1 (tag `v1.0.0`).
  The owner approved the direction one item at a time, and for the details, the owner approved the drafter's proposals together ([ADR-025](ADR-025-watch-by-users-what-it-protects.md), [ADR-026](ADR-026-watch-mechanism.md), [ADR-028](ADR-028-watch-details-sorted.md)).
  There is a sample for the chain and for the in-page check (`sample/README.md`, section "第 3 段", Japanese). The rest is on paper only. Within §1 to §9, the places changed to match §10 are: the head of §1, items 1 and 31–40 of §7, item 2 of §8, and §9.
- This document gathers what was decided in the ADRs into one flow. The reasons and the history are in each ADR (§9).
  Not every detail is included (for example: the permissions of the key given to the payment company are in ADR-008, and the addressee of receipts is in ADR-009).
- Detailed proposals for the mechanisms, and their weak points = [inner-defense.md](../research/inner-defense.md),
  [data-classification-ec.md](../research/data-classification-ec.md), [login-and-recovery.md](../research/login-and-recovery.md)

## 1. Scope of protection

The axis of the thinking: rather than fully preventing intrusion, the aim is to reduce the amount that can be taken at one time, to make it so that data cannot be taken without staying inside, and to notice early
([ADR-014](../decisions/ADR-014-claim-less-loot-notice-early.md)). Version 1 has no mechanism for noticing a swap of the page or of the public keys. In Phase 2, a design was written in §10 (under consideration. There is a sample for the chain and for the in-page check, and it has only been run on one version of Firefox.
Among the parts it depends on, who holds the common browser extension and the shop registry is not decided). "Noticing early" is not something that has been achieved.

| What happens | What is aimed for |
|---|---|
| All data on the outward-facing server is stolen | Names, addresses and contacts are not read |
| The whole inner store is stolen | Names, addresses and contacts stay sealed. The match values of C and the opening record are exposed. The keys are in another place |
| An insider tries to take data out | The amount that can be read is held to the number of items the job needs, and a trace of what was read is left |
| The opener is taken over | The speed of reading is held down by the limit on the number of openings (how far the limit works is in §7 item 20). The data under discarded keys is expected to become impossible to open |

What is not protected (written in detail in §7): a swap of the page's program; after the data is handed to the warehouse or the carrier; the side of the payment company and the mail-sending provider; identifying the person from the purchase history.

## 2. What appears

| Thing | Role | What it holds |
|---|---|---|
| The person's device | Enters the address. Seals. Opens A | The key of A (derived from a passkey, or kept inside the device) |
| Outward-facing server | Serves the pages. Keeps the envelopes and the D data | Envelopes, D, public keys. It holds no private key |
| Inner store | Fetches the envelopes from the outward-facing side and keeps them sealed | Envelopes, the match values of C, the opening record |
| Opener | Opens the one item requested and hands it to the staff role that asked | The right to use the keys. Where the keys are kept is stated as conditions, without choosing a product (§5.4, ADR-016) |
| Ledger (count keeper) | Counts the openings, checks what is to be opened (order state, enquiry, flag), and gives permission. Stops at the limit | Placed separately from the opener |
| Key-keeper program | Uses the key after checking the permission of the ledger. Placed between the opener and the keys ([ADR-023](../decisions/ADR-023-fixes-from-review-20261227.md)) | The authority to use the keys. It is not given to the opener |
| Staff roles (shipping, support, mail-sending, marketing, review) | Do their work by asking the opener (whether the marketing staff goes through the opener is not decided. §7 item 4) | Hold no keys |
| Accounting staff | Works only with amounts and items (D) | Holds no keys. Cannot see the billing name and address |
| Billing key | Opens the billing name and address at a tax audit | A place that is not normally connected. The envelope is double-sealed with the public keys of two people, so it does not open unless both are present ([ADR-018](../decisions/ADR-018-subscription-key-double-seal-archive-at-shipping.md)). A shop run by one person makes the second person someone outside |
| Long-term archive key (only shops that make one) | Opens the shipping address after the shipping key is discarded | Kept the same way as the billing key |

No path is made from the outside to the inner side. The inner side goes to the outward-facing side to fetch.

## 3. Data classes

| Class | Who can read | Main contents |
|---|---|---|
| A The person only | The person's device | Address book, date of birth, the person's own notes, a copy of the shipping address for each order |
| B Inner side of the company only | Staff roles that go through the opener | The shipping address of each order, the billing name and address (the name and address of the buyer), enquiries, the email address |
| C Compare only | Nobody reads the original value | Match values for whether the address, phone number, email address or card is the same (for cards, the matching value issued by the payment company). Kept only on the inner side |
| D Read by the outward-facing server | The outward-facing server | Products, stock, prices, order states and amounts, purchase history attached to the member number, prefecture, access records |

The class of each piece of data, and the parties outside the company it is handed to = [../research/data-classification-ec.md](../research/data-classification-ec.md) §2, §2.1

## 4. Keys

| Key | Contents of the envelope | Staff role that can open | When it is discarded |
|---|---|---|---|
| Key of A | All of A | The person themself | Not recovered. If lost, the data is entered again |
| Shipping | The shipping address of each order. Until shipping, the billing name and address (the name and address of the buyer) is also under this key, as a separate envelope sealed with the key of the order month (ADR-023) | Shipping staff (orders waiting to ship). Review staff (the shipping-address envelope of flagged orders). Which staff role can open after shipping is not decided (§7 item 25) | Split by month, with separate keys for ordering and for shipping ([ADR-015](../decisions/ADR-015-sample-key-lifecycle.md)). The shipping key: the number of days decided by the shop (guide: 90 days; 180 days for shops that accept card payment), counted from the last day of the shipping month. The order key: after all orders of that month have been shipped or cancelled |
| Subscription (only shops that offer subscriptions) | The shipping address of each contract | Shipping staff. Only contracts whose shipping day has come (ADR-018) | The envelope is deleted at cancellation of the contract. The key is replaced each year: the envelopes of continuing contracts are re-sealed, and the key of the old year is discarded |
| Long-term archive (only shops that make one. The default is not to make one) | The shipping address. In shops that use it, also the IP address and device identifier at the time of the order | Only when two people are present | Not decided. There is no procedure for splitting the key by period, so the key cannot be discarded even after the period decided by the shop has passed. Whether envelopes past the period are deleted is also not decided (§7 item 23) |
| Billing | The billing name and address (the name and address of the buyer). Amounts and items are kept in D. The envelope is made by the opener at shipping (ADR-023) | Only when two people are present. A tax audit is assumed | Not decided. There is no procedure for splitting the key by period, so the key cannot be discarded even after the legal retention period has passed. Whether envelopes past the period are deleted is also not decided (§7 item 23) |
| Enquiry | The contents of the enquiry | Support staff | The key is split by year. The shop decides when to discard it (guide: one year after all enquiries of that year are resolved. [ADR-020](../decisions/ADR-020-close-small-open-items.md)) |
| Contact | The email address | Mail-sending staff. One item at a time. All members at once only with the approval of two people | The envelope is deleted at withdrawal from membership. For people who do not register as members, the same number of days as the shipping key. When the key is discarded is not decided |
| Marketing | The email addresses of people who consented | Marketing staff | The envelope is deleted when consent is withdrawn, and at withdrawal from membership. When the key is discarded is not decided |
| Match key | (Not an envelope. Used to compute the match values of C) | The inner program | The match values of addresses and phone numbers are deleted after the same number of days as the shipping key. The match value of the email address is deleted at withdrawal from membership (for people who do not register as members, the same number of days as the shipping key. ADR-023) |

## 5. Main flows

### 5.1 Ordering

Only the following parts run in the sample: in step 2, the sealing of the shipping address; in step 5, the keeping of the envelope; in step 6, the fetching of the envelope;
in step 7, the opening and the re-sealing with the key of the shipping month; in step 8, the returning of the state.
The billing envelope, the signature, the envelope for the IP address, the match values and the handover to the warehouse are not in the sample. The sample also opens envelopes with the `open` command, so
"not opened until shipping" is not enforced in the sample (`sample/README.md`). The rest is on paper only.

1. The person logs in (§5.3). People who do not register as members proceed without logging in.
2. The device seals the shipping address with the shipping key (the key of the order month). The order number is put inside the envelope.
   The long-term archive envelope is not made on the device (step 7, ADR-018).
   The device also seals the billing name and address (the name and address of the buyer), in a separate envelope, with the key of the order month. The billing envelope (the keys of two people) is not made on the device (step 7, ADR-023).
3. A member signs the envelope and the order number with a passkey. The device seals a copy of the shipping address with the key of A and keeps it.
   Members on devices that cannot create a passkey, and people who do not register as members, do not sign.
4. Card information is sent directly from the device to the payment company.
5. The outward-facing server keeps the envelopes, the products, the prefecture and the amount. The shipping address is expected to be unreadable from the stored data.
   In shops that use it to rebut payment reversals, the IP address and the device identifier are sealed at this point with the public key of the long-term archive (ADR-009). Whether this envelope is double-sealed with the public keys of two people is not decided (ADR-024).
   The part for a cancelled order is deleted at cancellation (ADR-023).
6. The inner side goes to fetch the envelopes. For signed orders it verifies the signature, and stops if it does not match. If an envelope with the same order number arrives twice, it is not accepted.
   **The shipping-address envelope and the billing-name-and-address envelope are not opened until shipping** (ADR-023). The review staff opening flagged orders is separate from this (§5.4).
   When the review staff opens is not decided (§7 item 21).
7. At the request of the shipping staff, the opener opens that day's shipments. It checks the form of the address, normalises the notation and then computes the match values of C ([ADR-017](../decisions/ADR-017-fraud-check-normalized-match-review-role.md)), and hands the address to the warehouse.
   This is the one time the shipping-address envelope is opened at the request of the shipping staff. The billing-name-and-address envelope is opened by the opener at the same time, in order to make the billing envelope.
   Whether the opened billing name and address is shown to the shipping staff is not decided (§7 item 22).
   The matching, the check of the form of the address, and the report of the shipping address (steps 9 and 10) take place on the shipping day (ADR-023).
   Whether an order flagged by matching is stopped before it is handed to the warehouse is not decided (§7 item 21).
   At this point, the address is re-sealed with the key of the shipping month and the original envelope is deleted. The billing-name-and-address envelope is also opened, re-sealed with a double seal using the public keys of the two billing people, and the original envelope is deleted (ADR-023). In shops that make a long-term archive, it is made by double-sealing the same contents with the public keys of the two archive people (ADR-018).
   For subscriptions, the opener opens the contract envelope and makes the envelope for that delivery with the key of the shipping month. Only contracts whose shipping day has come are opened (ADR-018).
8. The inner side returns only the order state to the outward-facing server. The contents returned and the timing do not change with the result of the matching.
9. The inner side reports a part of the shipping address to the person by email (only the municipality and the end of the street number. ADR-020).
10. If there is an error in the address, the inner side stops the order and reports it. The rule is that nobody is allowed to change the shipping address before shipping
    (the path by which someone who has taken the outward-facing server remakes the envelope is in §7 item 1). The person cancels and orders again.
    How the envelopes of an order stopped after opening are handled is not decided (§7 item 28).

### 5.2 After shipping

- When the number of days decided by the shop has passed, the shipping key is discarded, key and all, and the match values of addresses and phone numbers are deleted.
- Copies and backups of the key, and the list handed to the warehouse, are deleted as well.
- By default no long-term archive is made, so when the shipping address is needed afterwards (to rebut a payment reversal), the request cannot be met.
  At a tax audit, the billing envelope is opened with the approval of two people and the billing name and address is produced.
  In shops that make an archive, it is opened with the approval of two people. In both cases, the two people open in turn, each with their own key (ADR-018).

### 5.3 Login and recovery

- Normally login is by passkey. Passwords are not used.
- A device that cannot create a passkey logs in with a code sent by email. For that session, the saved card cannot be used.
- A person who has lost their passkey recovers with a code sent by email and registers a new passkey. The key of A is not recovered. The address is entered again.
- The reply to a recovery request and the waiting time do not change with whether an account is registered. The fact of a recovery is reported by email and to the registered devices.
- When a device is added, the key of A is not passed to it. The addition is reported, and limits are placed on the number of devices and on the number that can be added in one day.
- For people who do not register as members, the per-order link in the order confirmation email serves as proof of being the person. Only the state and the amount can be seen.

### 5.4 Opening

- A staff role asks the opener, attaching the order number and the purpose.
- The opener writes the record before opening. If it cannot write, it does not open.
- The record is kept in a place where even the administrator of the opener cannot delete it. It keeps who, when, which order, for which purpose, and for what reason. It does not record the contents.
- Opening is restricted by what is to be opened ([ADR-016](../decisions/ADR-016-aggregate-path-open-scope-key-holder.md)). The shipping staff: only orders whose state is "waiting to ship", once per order. Whether the billing-name-and-address envelope is included in what the shipping staff may open is not decided (§7 item 22).
  The support staff: only the envelopes of open enquiries (it cannot open shipping envelopes). The review staff: only the shipping-address envelope of orders flagged by matching or by D values (it cannot open the billing-name-and-address envelope. Because that envelope is under the same key as the shipping-address envelope, the only thing separating them is the check by the ledger; the key does not separate them. ADR-017, ADR-023, ADR-024).
  The check of what is to be opened and the counting are done by the ledger. The key-keeper program uses the key after checking that permission.
- The only work that opens envelopes in bulk in order to re-seal them is the yearly replacement of the subscription key. It is done with the approval of two people, and a record is kept.
  Besides this, there are two kinds of work that open many envelopes in order to send: important notices sent to everyone (approval of two people. §5.5) and marketing mail (the people who consented. §7 item 4).
  Match values are not recomputed (ADR-023).
- On top of that, a daily limit on the number of openings is placed per person and per staff role. When it is exceeded, opening stops and the administrator is informed.
- The keys are kept in a place that meets the following conditions (ADR-016): the private key cannot be extracted; each use leaves a record under an administration separate from the opener;
  the limit on the number of uses cannot be changed with the opener's authority; it can be confirmed that a key has been discarded. No product is chosen.
  A small key-keeper program, which uses the key after checking the permission of the ledger, is placed between the opener and the keys. The opener is not given the authority to use the keys directly.
  An example in three tiers of where to keep private keys = [../research/key-holder-survey.md](../research/key-holder-survey.md) §3
- Openings that are triggered from outside (recovery requests, orders by people who do not register as members, and so on) are counted separately from openings by staff.
- Opened contents are not written back to the store. Re-sealing, and envelopes made by opening, occur in the following places: the shipping envelope at shipping; the billing envelope;
  the long-term archive (shops that make one); the per-delivery envelope of a subscription and the yearly key replacement; the marketing envelope of people who consented later.
- No export of lists is made. No path that opens everything to compute aggregates is made either (ADR-016).
- The support desk does not tell anyone the shipping address.

### 5.5 Mail

- Order confirmations, shipping notices and recovery codes are sent by the mail-sending staff, opening one item at a time.
- The full name and address are not written in the body. The shop switches whether product names are included.
- Marketing mail is sent by the marketing staff, only to the people who consented. The marketing envelope is made by the device at the time of consent. The record of consent is kept on the inner side (ADR-020).
  For people who consented later, the opener opens one contact envelope at the request of the mail-sending staff and re-seals it with the marketing key. A record is kept, and it is counted separately from openings by staff.
- Important notices sent to everyone are sent with the approval of two people. They cannot be sent to people who do not register as members after their address has been deleted.

## 6. Values and switches the shop decides

| Item | Default of the reference design |
|---|---|
| Days until the shipping key is discarded | 90 days. 180 days for shops that accept card payment |
| Long-term archive of the shipping address | Not made (provisional decision. See the note below) |
| Putting the IP address and device identifier in the long-term archive | Not put in. Only shops that use them to rebut payment reversals put them in (limited to shops that make a long-term archive) |
| Including product names in mail | Not included |
| Days until raw IP address records are deleted | The shop decides. The guide is 30 days (ADR-020) |
| Limit on the number of openings per person and per staff role | The shop decides from its own numbers. An example of how to decide: twice the largest daily count of the past 30 days (ADR-016) |
| Adding a coarsened location value (for example, the municipality) to D | Not added. Adding it increases the weakness that people can be narrowed down by combining it with other values (ADR-016) |
| Limit on the number of openings triggered from outside | The shop decides from its own numbers. The way to decide is the same as for the per-person limit (ADR-020) |
| Limit on the number of devices one person can have | The shop decides. The guide is 5 devices (ADR-020) |
| When the enquiry key is discarded | The shop decides. The guide is one year after all enquiries of that year are resolved (ADR-020) |
| How long changes of the email address are blocked after a recovery | The shop decides. The guide is 7 days (ADR-020) |

The 90 days and 180 days are based on the survey in `docs/research/inner-defense.md` §2.1. That survey read explanations by payment providers and similar sources through summaries in search results. Neither the text of those explanations nor the text of the card companies' rules was read.
The other guide numbers are not based on researched grounds. They are placed as examples (ADR-016, ADR-020).

**Note: the default "not made" for the long-term archive is a provisional decision** ([ADR-012](../decisions/ADR-012-provisional-no-retention-duty-for-address.md)).
The billing name and address is retained. It is provisionally assumed that the retention duty does not extend to the shipping address, but this has not been confirmed by an expert.
A shop that uses this design should check with an expert itself and, if there is a duty, switch to "made".

## 7. What is not protected, and accepted weaknesses

1. **A swap of the page's program.** If the outward-facing server stays taken over, the values are stolen before they are sealed. A swap of the public keys is the same.
   In Phase 2, a design for noticing and stopping accepting orders was written in §10. There is a sample for the chain and for the in-page check. The data of people who used the page before it is noticed cannot be protected by that design either (31–40).
   A replacement of the shipping address can only be noticed through the report from the inner side. For unsigned orders, rewriting of the database or of the traffic cannot be stopped either.
   In an order by a person who does not register as a member, the envelope of the email address also passes through the outward-facing server together with the same order. Someone who can remake the shipping-address envelope
   is expected to be able to remake the address envelope too. In that case the report reaches the attacker, and the person cannot notice (whether the order number or a signature is applied to the contact envelope is not decided).
   Signed orders are not necessarily protected either. Someone who has taken the outward-facing server is expected to be able to add their own passkey to a member without passing the login check
   (how the inner side verifies a new public key is not decided). In that case, whether the report that a device was added (ADR-009) reaches the person, and whether the limits on the number of devices and on the number that can be added in one day work, are also not decided.
   These two include inferences from things that are not written in the documents (the end-to-end review of 2026-12-27).
2. **If the opener is taken over, the data within the period is read.** If the ledger is taken as well, the speed cannot be held down either. During work that opens many envelopes at once (the replacement of the subscription key, notices sent to everyone, marketing mail. §5.4), the data comes out at once even if the ledger is intact (29).
   Whether the contents of a re-sealed envelope are the same as the original depends on trusting the opener.
3. **Keys that remain for a long time.** Billing and contact (and, in shops that make one, the long-term archive; and, in shops that offer subscriptions, the shipping address for the life of the contract) remain for years. If they leak, the accumulated envelopes open.
   For the keys of the double seal of billing and of the long-term archive, no procedure for splitting by period is decided, so they remain as long as the shop continues (23).
   For contact and marketing, what is deleted at withdrawal or at withdrawal of consent is the envelope. When the key is discarded is not decided, so the key remains. A copy of an envelope taken before deletion opens as long as the key remains.
   Deleting the address of a person who does not register as a member "after the same number of days as the shipping key" is the same, and is not as strong as for the shipping address (discarded key and all).
   In an order where the buyer and the recipient are the same, the same address remains in the billing envelope. Even if the shipping address is discarded early, that address does not disappear.
   The billing key and the long-term archive key are not kept on everyday machines. However, the billing name and address is under the order key until shipping, and passes through the opener (22).
4. **The marketing staff can open all the addresses of the people who consented.** Whether the marketing staff's program opens the envelopes itself, or goes through the opener and the limit on the number of openings, is not decided.
5. **The match values of C leak whether someone is a customer.** This cannot be removed; it can only be made less conspicuous.
6. **Dependence on the email inbox.** If the email is taken over, the login is taken. A cannot be opened, but the purchase history can be seen.
7. **After data is handed outside the company.** The design does not extend to the side of the warehouse, the carrier, the payment company or the mail-sending provider.
   The payment company's key that can read lists of customers and transactions is kept on the inner side (ADR-008). This design has no rule that passes that key through the opener or the limit on the number of openings.
   Someone who can use that key is expected to be able to read the names and addresses accumulated at the payment company without leaving anything in the opening record. What accumulates depends on the items handed to the payment company.
8. **The purchase history is not anonymous.** A detailed history, combined with other information, can sometimes identify the person.
9. **Where it becomes harder to use.** If the key is lost, the address is entered again. If the shipping address is wrong, the order is placed again. On a device that cannot create a passkey, the card is entered every time.
10. **The mechanism is heavy.** Whether a small shop can have a key device, a separate place for records, and approval by two people has not been verified.
11. **The decision to discard a key depends on confirming that no envelopes remain.** If the envelope store was lost, was restored from an old copy, or
    the outward-facing server hid envelopes, it looks as if none remain. If the key is discarded as it is, envelopes that turn up later cannot be opened.
    The measures in the sample and their limits are written under "Weak points" in `sample/README.md`.
12. **Aggregates that cannot be made with D and C cannot be made.** Aggregates that use a location finer than the prefecture cannot be made by default (ADR-016).
13. **The restriction on what may be opened does not work against people who can rewrite order states or enquiry numbers** (ADR-016).
    The restriction on the review staff can be widened if the place that sets the flags is taken (ADR-017). It can also be widened by people who can rewrite the D values that the flags are based on, and
    by people who deliberately pile up odd orders (ADR-023).
14. **What fraud detection can catch is limited to values that become the same after the notation is normalised, and oddities in D values.** The trick of changing only the room number,
    a mismatch between the name and the cardholder name, and fraud that spans a long period after the shipping key is discarded cannot be caught (ADR-017).
15. **The double seal does not open if either of the two people loses their key and its copy.** If it is lost, all of the accumulated billing names and addresses (and, in shops that make one, the long-term archive) become unreadable. If the two collude, it opens. In a shop that makes the second person someone outside, the design does not extend to the protection on that person's side.
    Whether the contents of the long-term archive are the same as the shipping envelope depends on trusting the opener (ADR-018).
16. **A shop that keeps its keys inside a product is expected to end up choosing a sealing scheme different from the sample.** As far as the official documents were read, none of the four products surveyed was described as able to keep
    a private key of the sample's scheme (X25519) inside it as it is. None was described as having a per-key limit on the number of uses either. This was not tried on the real products (ADR-016, `docs/research/key-holder-survey.md`).
17. **If the limit on openings triggered from outside is used up, recovery and orders by people who do not register as members stop.** An attacker can aim at this and stop them.
    This design has no way to avoid stopping (ADR-020).
18. **Only a part is included in the report of the shipping address.** If it is replaced with another address in the same municipality whose street number ends the same way, the person cannot notice (ADR-020).
19. **The person cannot confirm for themself that their own order was opened** (ADR-020).
20. **A taken-over opener can open an envelope other than that of the order for which permission was obtained.** The limit on the number of openings works, but the restriction on what may be opened and the order number in the record do not.
    To close this, the key keeper would need to open the contents of the envelope, and the key keeper would become the same thing as the opener (ADR-023).
    Whether the ledger verifies the requesting staff role separately from the opener is not decided. In a form where it does not, a taken-over opener can make requests in the names of other staff members.
    The limit that works then is the sum of the limits of all staff members and staff roles, plus the allowance for openings triggered from outside.
    If the approval of two people also arrives by the same path, a taken-over opener can make approvals too. It can trigger the opening of everyone's contact envelopes and the replacement of the subscription key, so the sum of the limits is not a ceiling.
    How approvals are verified is also not decided (ADR-024).
21. **The matching, the check for address errors, and the report of the shipping address take place on the shipping day.** This is because the envelopes are not opened until shipping.
    The report reaches the person after the handover to the warehouse. This design has no path for stopping the shipment in response to the report (ADR-023).
    When the review staff opens, and whether an order flagged by matching is stopped before it is handed to the warehouse, are not decided. If it is not stopped, matching cannot stop the first shipment (ADR-024).
22. **The billing name and address is under the order key until shipping, and the opener reads it at shipping.** This is in order to make the billing envelope on the inner side (ADR-023).
    A taken-over opener can open the billing name and address of orders waiting to ship. Combined with the path in 20, this is not limited to orders for which permission was obtained.
    A copy of an envelope taken before shipping opens until the order key is discarded. What the approval of two people protects is only what has entered the billing envelope after shipping.
    Even in orders where the recipient and the buyer differ (gifts and so on), the name and address of the buyer pass along this path.
    Whether the opened billing name and address is handed to a staff role, how openings of the billing name and address are counted, and whether the form of the contents of the billing name and address is checked are not decided.
    In a form where it is not checked, an empty or nonsense billing name and address is not discovered until it is opened at a tax audit. If the public keys of the two billing people are swapped on the inner side, the envelope becomes one that someone else can open.
    No billing envelope is made for an order cancelled before shipping. This does not suit a shop that needs a record of the billing name and address of cancelled orders (ADR-024).
23. **For the double seal, neither a procedure for discarding keys by period nor a procedure for when a person is replaced is decided.** There is one set of keys, and as long as the shop continues, the time to discard them does not come.
    Even when a person is replaced, the previous person keeps the ability to open. If the previous person and the other person collude, all the billing names and addresses from the time the previous person was there (and, in shops that make one, the long-term archive) open.
    This design has no way to take that ability away. The new person cannot open the earlier envelopes without the previous person's key.
    The person who opens the outer layer cannot confirm, without seeing the contents, how many items are being opened and for what (ADR-023, ADR-024).
    Whether the envelope for the IP address made by the outward-facing server (§5.1 step 5) is double-sealed is also not decided (ADR-024).
24. **A change of the shipping address of a subscription has no measure against replacement.** If someone who has taken the outward-facing server, or someone who has taken the email and logged in, changes the shipping address,
    the shipments after that go there. Someone who has taken the email and logged in can receive goods paid for by the person ("the saved card cannot be used" in §5.3 does not close this path).
    Someone who has taken the outward-facing server can replace the address of every continuing contract, for every delivery, until cancellation.
    Whether a signature, the report of the shipping address, and "the same number is not accepted twice" are applied to the contract envelope is also not decided (ADR-023, ADR-024).
25. **Who opens the re-sealed envelope after shipping, and with what permission, is not decided.** One of the reasons for keeping the envelope for 90 or 180 days is to rebut payment reversals (`docs/research/inner-defense.md` §2.1).
    Yet after shipping, unless the order is flagged, there is no staff role that can open it. Who opens it for rebuttal, for parcels returned as undeliverable, for redelivery, or for investigating a wrong shipment is not in this design.
    The sample can open a shipped order once more (`sample/README.md`). The design side has not decided this (ADR-024).
26. **The only trigger for making the billing envelope is shipping.** Orders for intangible goods have no shipping, so no billing envelope is made.
    For orders paid in advance with late shipping (pre-orders, back-orders), there is no billing envelope until shipping, and during that time the data cannot be opened by the approval of two people.
    From the second delivery of a subscription onward the device is not present, so there is no source for the billing-name-and-address envelope. Where the billing name and address of a subscription is taken from is not decided.
    If there is even one order with no shipping or with late shipping, the order key of that month cannot be discarded (§4). During that time, for all orders of that month, a copy of an envelope taken before shipping opens.
    If an order with no shipping is counted as "shipped or cancelled" and the key is discarded, the billing name and address of that order does not remain, which does not agree with the decision to retain the billing name and address (ADR-012). Which to choose is also not decided (ADR-024).
    A person who can submit orders can deliberately leave an order that will never ship, and so prevent the order key of that month from being discarded.
    The sample has neither cancellation nor a procedure in which a person checks and removes such orders ("Weak points" in `sample/README.md`).
27. **Whether the same protection as the shipping-address envelope is applied to the billing-name-and-address envelope is not decided.** This means the order number inside the envelope, the passkey signature, and "the same number is not accepted twice".
    In a form where it is not applied, someone who has taken the outward-facing server can remake the billing-name-and-address envelope, including for signed orders. Even in a form where it is applied, the envelopes of unsigned orders can be remade. Signed orders are not necessarily protected either (1). The report of the shipping address does not include the billing name and address, so the person cannot notice (ADR-024).
28. **How the envelopes of an order stopped after opening are handled is not decided.** An address error is found after the opening at shipping.
    Whether the re-sealed envelope and the billing envelope are then made, whether "once per order" is treated as used, and whether the shipping-address and billing-name-and-address envelopes of the cancelled order are deleted are not in this design (ADR-024).
29. **When the subscription key is replaced, the continuing contracts are opened in bulk.** If the two people who can trigger that work collude, they can read everything.
    What verifies the approval of the two people is not a key but the ledger. If the ledger is taken, or if the opener is taken over at the time of a legitimate replacement,
    the shipping addresses of all continuing contracts come out at once even without the two colluding (ADR-023, ADR-024).
30. **From the length of an envelope, the approximate number of characters in the contents is visible to the outward-facing server and to anyone who can see the envelope.** Padding to equalise lengths is not decided (it is not in the sample either).

Items 31–40 are the weaknesses of §10 (Watch. Phase 2) (ADR-025, ADR-026, ADR-028. Item 40 holds what the review of 2026-12-29 showed).

31. **The data of people who used the page before it is noticed cannot be protected.** The watch is a mechanism for noticing and stopping, not a mechanism for stopping the theft.
    A fake page is expected to be able to take, besides the name, address and contacts that were entered, the contents of A opened by the person's device and the card information entered in a fake input field.
32. **If only people without the browser extension are targeted, it is missed. A device with the browser extension is expected to be recognisable by the server** (the review of 2026-12-29; not confirmed by running it).
    Each time a page is opened, the browser extension fetches the manifests from the shop's server before the scripts are requested. On a device without the browser extension, the order is the reverse.
    Whoever has taken the outward-facing server can use this order as a clue and return the fake only to people without the browser extension. The patrol by the shop's devices also uses the browser extension, so it is recognised in the same way.
    A targeted attack is a move the attacker can choose. It is not reproduced on the shop's devices. If the fake never reaches a person with the browser extension, no report goes out either, so it is not even passed to staff, and it does not stop. There is no upper limit on how long it continues.
    Fetching the manifests ahead of time, or from somewhere other than the shop's server, is not decided (a candidate for Phase 3. ADR-027).
33. **Who holds the common browser extension and the shop registry is not decided.** The patrol by the shop's devices also needs the browser extension. While the common browser extension does not exist, the shop has to prepare a comparing tool for its own devices, and the only means of noticing a wholesale swap is that patrol.
    If the shop's devices are recognised and served only the correct page, it does not work. If the whole page is replaced, the in-page check is removed along with it.
34. **If any one of the key of the person who signs the manifest, the common browser extension, or the key of the administrator of the shop registry is taken, the fake becomes "correct".** The latter two affect all registered shops.
    The same applies if the flow that publishes updates is infiltrated.
35. **If the inner signing key is taken, a swap of the public keys cannot be noticed. A means of revoking it is not decided.** The endorsement by which the person's key approves the inner key is accepted while it is within its term, even an old one (because whether the version has gone back is not checked).
    Even if the shop issues a new endorsement, whoever took the key can keep serving the old one. What works is only the term of the endorsement running out, and replacing the person's key in the registry (after the waiting time). The length of the term is the upper limit on how long it continues (§10.4). If the outward-facing server is taken as well,
    new orders are read without the limit on the number of openings.
36. **During the waiting time of the shop registry, a legitimate key replacement does not take effect either.** A shop whose key was taken cannot replace it quickly. The length of the waiting time is not decided.
37. **The report intake becomes a target for false reports.** A large volume of false reports can wear out the staff. If all intakes are blocked, reports do not arrive
    (it is expected that the blocking can be noticed because test reports do not arrive). Every part of the watch can become a new entry point.
    False reports are not only made up and sent. If a third party's page merely makes the browser load something from the shop's address that is not in the manifest, a real-looking report is expected to go out from the device of a person with the browser extension (the sample's browser extension does not look at which page a request came from).
    That person's page becomes "stopped", and it is not reproduced on the shop's devices. This has the same shape as a targeted attack, so the staff cannot tell them apart.
38. **What the reference does not decide, and what is not verified** (ADR-028). Not decided by the reference: the number of days of the shop registry's waiting time, and whether the route that distributes the registry is made redundant;
    whether a public log is added; what remains once the browsers' standard mechanism becomes usable; the wording and presentation of consent; whether the common browser extension is newly made or built on an existing one (ADR-026).
    What "in front of the server" is, for stopping accepting orders, depends on the shop's set-up. If the mechanism in front is taken, it cannot be stopped.
    If a route that reaches the outward-facing server without passing through the front is open, the page keeps being served from there after the stop. The design assumes that such a route is closed (the sample does not close it).
39. **Weaknesses found by running the sample** (2026-12-29. Details are under "弱い所 (第 3 段)" in `sample/README.md`, Japanese).
    The browser extension does not pass the contents to the page until the response ends. In an attack that sends the whole swapped page and never ends the response, no report comes from the customers' devices
    (on the page of a person without the extension, the swapped contents run). The only means of stopping is that the patrol of the shop's device fails to finish a set number of times in a row (§10.3).
    Because of this rule, accepting orders also stops when the shop's page is merely slow.
    A response that the server side cut off partway is reported as a mismatch. When a user's connection drops partway, this may become a false report (not verified).
    A style sheet served in a form that may be kept locally is sometimes not visible to the extension (seen on Firefox). The files of the page are assumed to be served in a form that is not kept locally.
    Whether the manifest's version has gone back is not checked. If an old manifest that is still within its term is served again, it is not noticed (the owner, 2026-12-29: not included).
    The absence of patrols is not itself treated as an abnormality. The page that the front returns while stopped is not in the manifest, so the extension treats it as a mismatch.
    While both the new and the old manifests are accepted, an attack that serves the old version is not noticed. People who only opened the page during the swap may not receive the notice.
    The program check of the in-page check misses a swap when the correct file is returned only to the second fetch (seen in the sample). What it can notice is a mistake in the shop's own update and a partial rewrite that leaves the check untouched.
    In a shop that does not let people order when the check cannot be completed, orders can be stopped merely by not serving the manifest. The report from the in-page check is sent without asking for consent (ADR-028 item 8).
    Whether the watch deters attacks before they happen has not been backed up by research.
    How reliably the browser extension can read the program that arrived, and whether it can be used on smartphones, are not verified.
40. **Weaknesses found in the review** (2026-12-29. `docs/research/review-attacker-view-20261229.md`, Japanese. All of them come from a review by reading only, and were not confirmed by running anything. Items marked (inferred) are those that cannot be stated for certain even from the sample's code).
    **An attack that never ends the response can be continued without stopping accepting orders, by letting one patrol match in between.** This is because unfinished patrols are counted "in a row". In this form, the expected maximum loss in §10.4 does not hold.
    **Response headers are not compared.** The manifest holds only a hash per file. If the correct body is returned with a header that moves the page to another address, both the browser extension and the patrol are expected to let it through (inferred).
    **The swapped page is expected to remain on customers' devices after accepting orders is stopped, and after it is resumed** (inferred). This is the case where whoever took the server serves it in a form that may be kept locally, or installs a Service Worker.
    A fake page that is already open can keep sending directly to the attacker's address after the stop. The loss does not end when accepting orders is stopped. The conditions for resuming (§10.3) do not deal with what remains on customers' devices.
    **A third party can make accepting orders stop without taking the outward-facing server.** It is enough to make the shop's page heavy so that the patrol does not finish the set number of times in a row. In the sample, it also stops when a single error page hits the patrol. Resuming needs a person's action.
    **The in-page check against a swap of the public key alone does not work against someone who can delete its configuration.** In the sample, the public key and the check's configuration are in the same store, and the check can be removed with the same permission as replacing the public key.
    If the credential between the shop's device and the desk is taken, it can be used not only to stop the shop with false patrols but also to insert matching patrols so that it is not stopped.
    Found in the second and third reviews (`docs/research/review-round2-20261229.md`, Japanese):
    **The "file name" carried in a report is, for a path that is not in the manifest, the very path the person opened.** In a shop that puts numbers or tokens in paths, these reach the intakes (the query string is not carried). "The history of pages viewed is not sent" in §10.3 does not hold in this case.
    In the sample, the credential for stopping and the credential for resuming are not separated (a candidate for Phase 3; ADR-027). While the monthly key is being switched, there is a time in which the public key and the public-key manifest do not match, and accepting orders may stop by mistake (carrying both the old and the new in the manifest is postponed; a candidate for Phase 3; the owner, 2026-12-30).
    While accepting orders is stopped, the sample does not run the key-discarding check either (shipping keys whose term has come also remain until resuming).
    Found in the fourth and fifth reviews of 2026-12-30 and in the verification in Firefox (this paragraph includes things seen by running): when the response for a manifest or for the public key is sent little by little and never ended, the patrol of the shop's device stayed waiting and silent, and accepting orders did not stop (seen in Firefox with the browser extension before the correction).
    The sample put an upper limit on each fetch (10 seconds in the sample). A patrol whose fetch was cut off is delivered to the desk as an "unfinished patrol", and accepting orders stops when that continues for the decided number of times (seen in Firefox).
    The form that never ends the body of the page itself (item 39 and the start of this item) is unchanged. That it can be continued by putting one matching patrol in between is also the same. The point that the desk does not treat the absence of patrols as abnormal (item 39) is unchanged too.
    There is no upper limit on the size of a fetched response or of a held body. If a very large response makes the browser extension crash, the patrols are expected to fall silent (inferred; not corrected). One patrol at the boundary of resuming may be discarded.
    The browser adds a sender header that differs for each device to the reports the browser extension sends to the intakes (seen in Firefox). The sample was corrected so that the browser extension removes it.
    By adding a "reload at once" header to the swapped page and returning the correct page the second time, the patrol of the shop's device could be deceived into reporting a match (seen in Firefox). The sample was corrected so that the patrol does not drop its findings on a reload (seen in Firefox). If the reload is delayed by a few seconds, it happens after the patrol has closed its tab, which falls outside that correction (found by a review that only read the code, and later seen in Firefox with the extension before the correction). The sample was corrected to treat a reload header on a page response as a mismatch (seen in Firefox). Other response headers are not compared.
    Because the patrol is the shop's device opening the page in a browser, the browser following instructions in the page (reload, redirect) gives a foothold for deceiving it (`docs/research/review-round4-20261230.md`, Japanese).

## 8. Provisional decisions and remaining points

1. **Points left as provisional decisions.** That the retention duty does not extend to the shipping address has not been verified. It is left as a provisional decision, and opinions received after publication will be considered (the owner, 2026-12-26, ADR-012).
2. **A mechanism for noticing a swap of the page and the public keys.** It was not put into Version 1 ([ADR-019](../decisions/ADR-019-phase1-version1-definition.md)). The direction was decided in Phase 2 and written in §10 (ADR-025, ADR-026). There is a sample for the chain and for the in-page check, and undecided places remain (§7 items 32, 33, 35, 36 and 38).
3. **A mechanism for the person to see the opening record of their own orders.** Not made in Version 1 (ADR-020).
4. **Points placed out of scope** (ADR-023): the form of a membership site (it is only stated that it becomes the EC form minus shipping and order records), and how to choose the cryptographic components used in a real system.
5. **Points not verified** (ADR-023): the legal treatment when encrypted data leaks (whether a report is required);
   the combinations of devices and browsers that can derive key material from a passkey; how often re-entry of the address occurs.
   Whether a billing envelope that the company alone cannot read unless an outside person is present satisfies the retention duty. The treatment when one of the two people loses their key and it becomes unreadable (ADR-024).
6. **What is not decided** (ADR-024): points for which it was decided that this design does not decide them. They are counted among the accepted weaknesses and written as "not decided" in §7 (mainly 20–30. Also in 1 and 4).

## 9. List of decisions

| Decision | ADR |
|---|---|
| Purpose and scope | [ADR-001](../decisions/ADR-001-purpose-public-design-reference.md) |
| The four classes | [ADR-002](../decisions/ADR-002-four-reader-classes.md) |
| Name (kagiyaku. The previous name was sealed-checkout) | [ADR-022](../decisions/ADR-022-name-kagiyaku.md), [ADR-004](../decisions/ADR-004-name-sealed-checkout.md) |
| No key recovery; no passwords | [ADR-003](../decisions/ADR-003-no-key-recovery-passwordless.md) |
| Stored sealed on the inner side too, and the opener opens one item at a time | [ADR-005](../decisions/ADR-005-inner-sealed-store-and-opener.md) |
| Lifetime of the shipping key, and the long-term archive | [ADR-006](../decisions/ADR-006-shipping-key-lifetime-and-archive.md) |
| Bulk mail | [ADR-007](../decisions/ADR-007-bulk-mail-consent-key.md) |
| Replacement of the shipping address; leakage from match values; the payment company's key | [ADR-008](../decisions/ADR-008-envelope-swap-match-leak-payment-key.md) |
| The 7 items of "medium" severity | [ADR-009](../decisions/ADR-009-medium-gaps-from-review.md) |
| The 5 items found while gathering the skeleton | [ADR-010](../decisions/ADR-010-fixes-from-skeleton.md) |
| Approval of the skeleton, and the 12 items that had been proposals | [ADR-011](../decisions/ADR-011-skeleton-approved.md) |
| Retention of the billing name and address, and the provisional decision about the shipping address | [ADR-012](../decisions/ADR-012-provisional-no-retention-duty-for-address.md) |
| The sample's language, sealing scheme and location | [ADR-013](../decisions/ADR-013-sample-go-hpke.md) |
| The axis of the reference design's claim | [ADR-014](../decisions/ADR-014-claim-less-loot-notice-early.md) |
| The second stage of the sample; separating order keys and shipping keys; how days are counted | [ADR-015](../decisions/ADR-015-sample-key-lifecycle.md) |
| The path for aggregates; the restriction on what may be opened; the conditions for where keys are kept | [ADR-016](../decisions/ADR-016-aggregate-path-open-scope-key-holder.md) |
| The subscription key; the double seal with the keys of two people; making the long-term archive at shipping | [ADR-018](../decisions/ADR-018-subscription-key-double-seal-archive-at-shipping.md) |
| Sorting of small open items (the range included in the report; values the shop decides; when the limit is used up; points placed out of scope) | [ADR-020](../decisions/ADR-020-close-small-open-items.md) |
| Measures for the points found in the review of 2026-12-27 | [ADR-023](../decisions/ADR-023-fixes-from-review-20261227.md) |
| Handling of the points found in the second review (keep the shape, and write the undecided places as weaknesses) | [ADR-024](../decisions/ADR-024-second-review-keep-shape-write-undecided.md) |
| Licence | [ADR-021](../decisions/ADR-021-license-ccby-mit.md) |
| The conditions for the end of Phase 1 (Version 1) | [ADR-019](../decisions/ADR-019-phase1-version1-definition.md) |
| The scope of fraud detection; matching after normalising the notation; the review staff | [ADR-017](../decisions/ADR-017-fraud-check-normalized-match-review-role.md) |
| Phase 2: the thinking behind the watch by users' devices; what is protected and the range of loss | [ADR-025](ADR-025-watch-by-users-what-it-protects.md) |
| Phase 2: the mechanism of the watch (two checks; the manifest and signing keys; the shop registry; the path of reports; the three tiers of stopping accepting orders) | [ADR-026](ADR-026-watch-mechanism.md) |
| Phase 2: sorting of the details of the watch | [ADR-028](ADR-028-watch-details-sorted.md) |
| The conditions for the end of Phase 2 (Version 2) | [ADR-027](ADR-027-phase2-version2-definition.md) |

## 10. Watch (Phase 2. Under consideration. Not included in Version 1)

**This is a design under consideration. There is a sample for the chain and for the in-page check (`sample/README.md`, section "第 3 段", Japanese), and it has only been run on one version of Firefox, by automated operation. The rest is on paper only.** The decisions are [ADR-025](ADR-025-watch-by-users-what-it-protects.md) and [ADR-026](ADR-026-watch-mechanism.md).
The details were decided in [ADR-028](ADR-028-watch-details-sorted.md) (the drafter put forward the proposals and the owner approved them together). Literature and sites consulted = [references-phase2.md](references-phase2.md)

### 10.1 The thinking, and what is protected

- The thinking is the watch of a chōkai (neighbourhood association). Rather than only relying on a large organisation, the aim is to deter attacks with many eyes at the smallest unit.
  The town is one shop, and the residents are the devices of that shop's users (customers). Only people who consent become watchers (people who install the browser extension). The in-page check runs on everyone's device and sends reports without asking for consent (ADR-028 item 8).
- What is protected against is **the names, addresses and contacts of people who use the page from now on being stolen before they are sealed**.
  What is already held is protected by the seal (§1 to §9). The watch aims to shorten the "time that cannot be protected" from the swap until it is noticed and stopped.
- No majority vote is taken. What arrived is compared with the signed manifest, and if there is one mismatch, a re-check begins (the owner, 2026-12-29. ADR-025). A form in which users' devices compare directly with each other (P2P) is postponed.

| | In what case | What is protected, and what is lost |
|---|---|---|
| Minimum protection | Not one part of the watch worked | What is protected is the names, addresses and contacts already held, of people who did not use the page during the swap |
| Maximum protection | The seal, the browser extension, the reports and the stopping of accepting orders all worked | In addition to the above, for what the browser extension compared, people who have the browser extension, and people who open the page for the first time after accepting orders was stopped (reworded after the review of 2026-12-29; the owner approved) |
| Minimum loss | The first to open the page was a person with the browser extension, and accepting orders was stopped before anyone else entered data | Names, addresses and contacts: 0 people. The shop loses the sales during the stop and the effort of rebuilding |
| Maximum loss (attack on everyone) | The fake was served to everyone | Everyone who used the page from the swap until accepting orders was stopped. After the stop, and after resuming, people who use a swapped page left on their device are also expected to be added (inferred; the row was corrected on 2026-12-30; the owner decided) |
| Maximum loss (targeted) | The fake was served only to people without the browser extension | Everyone who was targeted. There is no upper limit on how long it continues |
| Maximum loss (the watch itself is broken) | One of the key that signs the manifest, the common browser extension, or the shop registry was taken | Everyone who used the page before it is noticed |

This table is for the case where only the outward-facing server is taken. The data read by the outward-facing server (D) cannot be protected in any case.
What may be written goes only as far as "it aims to bring the number of people whose data is stolen close to the number who used the page before it is noticed and stopped. Even after the stop, some people are expected to have data stolen through a page that remained on their device". Do not write "is not stolen", "is always noticed" or "protects everyone".
Found in the review of 2026-12-29: "until accepting orders is stopped" is expected not to be the end of the loss (on 2026-12-30 the row of the table above and the sentence were corrected to match this; the owner decided). The swapped page may remain on customers' devices after the stop and after resuming (§7 item 40; inferred). When the form that never ends the response is continued, and when the shop's devices are recognised, it does not stop (§7 items 32 and 40).

### 10.2 What appears

| Thing | Role | Who holds it |
|---|---|---|
| Signed manifest (program) | For each file that makes up the page: hash, version, date and time, expiry | The shop. A person signs after checking the update. The key is kept in a place that is not normally connected |
| Signed manifest (public keys) | The public keys for sealing (which month, which purpose, which key, expiry) | The shop's inner program signs when it creates the keys. This signing key is authorised in advance by the person's key, with an expiry |
| In-page check | On the devices of all customers, compares the program fetched again, and the public key used for sealing, with the manifest | The shop (distributed together with the page) |
| Browser extension | On the devices of customers who volunteer to become watchers, and of the shop's staff, compares what arrived with the manifest. One extension common to many shops | Not decided. The conditions are in ADR-026 |
| Shop registry | The participating shops (domains), each shop's root public key, and the destinations of its report intakes. It is not a roster of customers | Not decided. The conditions are in ADR-026 |
| Report intake | Keeps the reports of mismatches. Its location and credentials are separate from the outward-facing server. Two or more | Whether the shop sets it up itself or leaves it to an outside party is not decided. The conditions are in ADR-026 |
| Shop's devices | Open the page at a set interval (patrol). Re-check when a report is received | The shop |

The inner signing key is not given to the opener. It is kept in a place under the same conditions as the keys that open envelopes (§5.4, ADR-016).
What one shop can adopt by itself is: the manifest and signatures, the in-page check, the intakes, and the flow for stopping accepting orders. The browser extension and the registry need a party outside the shop. The patrol by the shop's devices also needs the browser extension (§7 item 33).
While the browser extension and the registry do not exist, what reaches the intakes is only the reports from the in-page check and the test reports from the shop's devices.
The in-page check also, when it finds a mismatch, tells the person and sends a report to the intakes. Its destination arrives together with the page, so if the whole page is swapped, the report is not sent.
The in-page check cannot read the program that arrived and is running. It fetches the files in the manifest again and compares them, so it misses a swap when the correct file is returned only to the second fetch (§7 item 39).
For the public key used for sealing, it compares the very value that is used. Whether to let the person order when the check cannot be completed is for the shop to decide (ADR-028 item 8).

### 10.3 Flow

Premise: the program of the page is the same for everyone. The parts that vary by person are separated from the program and fetched as data.

1. The shop signs the manifest of the program each time it updates the page. The inner side signs the manifest of public keys each time it creates the monthly public keys.
2. When a customer opens the page, the browser extension compares the program and the public keys that arrived with the manifest. The in-page check compares the program fetched again, and the public key used for sealing, with the manifest.
   The browser extension learns the shop's public key for verifying signatures, and the destinations of the intakes, from the shop registry. It does not receive them from the shop's server.
3. If there is a mismatch, the response has three tiers.

   | Tier | Trigger | Action | Who decides |
   |---|---|---|---|
   | 1. The person's page | The browser extension or the in-page check found a mismatch | Stops that page and informs the person. Sends a report to the intakes | Automatic |
   | 2. The whole shop | The shop received a report | The shop's devices re-check. If the same mismatch appears, accepting orders is stopped | Automatic |
   | 3. Not reproduced | The shop's devices got the correct page | Investigates which of targeting, a false report, or a mismatch in the middle of an update it is | Staff |

   The whole shop is not stopped on customers' reports alone.
4. A report is sent to all the intakes. The inner side goes to the intakes to fetch (no path is made from the outside to the inner side. §2).

Details (ADR-028):

- What a report includes is only the name of the mismatched file, the hash, the version and the time. The contents of orders and the history of pages viewed are not sent. The file that arrived is attached only when the person consents.
- People who become watchers are shown what is looked at and what is sent, and their consent is obtained. Even if they decline, they can still shop.
- At an update, the new manifest is distributed first, and for a while both the new and the old are treated as correct.
- The intakes are kept separate from each other in location, credentials and operator. The browser extension sends to all the intakes, and if it cannot send, it sends again later. The shop's devices send a test report to each intake regularly.
- The shop's devices re-check several times, changing location and network. Even without a report, the scheduled patrol can lead into tier 2.
- The operation of stopping accepting orders is not carried out inside the outward-facing server. It is cut in front of the server, and the inner side stops going to fetch envelopes. The authority to stop is kept separate from the credentials of the outward-facing server.
- Resuming is not automatic. A person decides after the outward-facing server has been rebuilt, the shipping public keys have been replaced, and agreement with the manifest has been confirmed.
- People who used the page during the swap are informed. The range is taken to be from the time of the last patrol that "matched" to the time of the stop. People who used a page left on their device after the stop are not in this range (§7 item 40; widening the range is a candidate for Phase 3; the owner, 2026-12-30).
- A report that arrived at only one of the intakes, an order whose envelope cannot be opened, and the inner signature that should be used once a month being used twice are also counted as reports of an anomaly.
- If the patrol of the shop's device fails to finish a set number of times in a row (the load does not finish, or the body of the page cannot be compared), accepting orders is stopped (the owner, 2026-12-29. Item 11 of ADR-028). A patrol that did not finish is not counted as one that matched.
- Changes to the shop registry (registration, key replacement, cancellation of a registration) take effect after a waiting time, and the history is published (item 4 of ADR-026).

### 10.4 Values the shop decides

| Item | Default of the reference design |
|---|---|
| Patrol interval of the shop's devices | The shop decides. The maximum loss in an attack on everyone is expected to be roughly "the number of people who use the page in one hour × (the patrol interval + the re-check time + the time until stopping)". If the form that never ends the response is continued with matching patrols in between, this expectation does not hold (§7 item 40). It also does not hold when the shop's devices are recognised, nor for a targeted attack (§7 item 32). The people who use a page left on their device after the stop are not included in this expectation (§10.1 and §7 item 40) |
| Number of report intakes | Two or more (redundancy is required. Item 5 of ADR-026) |
| How long both the new and the old manifests are accepted | The shop decides |
| How many patrol devices, and how many means of stopping accepting orders, to have | The shop decides. With only one, the watch stops if that one is blocked |
| After how many unfinished patrols in a row accepting orders is stopped, and after how many seconds one patrol is cut off | The shop decides (the sample uses 3 times and 15 seconds). If small, it stops easily when the shop's page is merely slow. If large, an attack that never ends the response lasts longer |
| Whether to let the person order when the in-page check cannot be completed | The shop decides (the sample does not let them order) |
| After how many matching patrols in a row following a report it is treated as "not reproduced" and passed to staff; the interval of the test reports from the shop's devices | The shop decides (the sample uses 3 times; test reports are not in the sample). The drafter's proposal; the owner made it a decision on 2026-12-30 |
| The length of the term of the manifests and of the endorsement that approves the inner key | The shop decides (the sample uses 30 days for the program manifest and 60 days for the endorsement). Because a means of revoking is not decided, this is the upper limit on how long it continues after a key is taken |

The weaknesses are in §7 items 31–40.
