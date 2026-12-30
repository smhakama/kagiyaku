# kagiyaku

> English translation of [README.md](README.md), translated on 2026-12-29 by the AI assistant that drafted the documents. The Japanese version is the source; if the two differ, the Japanese version is correct.

[日本語](README.md)

**kagiyaku (鍵役)** is a Japanese word meaning "the role of keeping the keys". The name comes from the centre of this design: only the staff who hold the keys open the seals, one at a time.

The outward-facing server only keeps names, addresses and contacts in custody, still sealed.
A "seal" is something encrypted with a public key. The aim is a form in which most seals are made by the person's own device (browser) and opened by staff on the company's inner side who can use the matching private key
(what only the person themself reads is sealed with the person's own key).
Only the person themself and the designated staff on the company's inner side open the seals.
This project considers a design that protects the personal information of membership sites and e-commerce sites along these lines,
and aims to publish it as documents and a small sample that other developers can use in their own considerations.

## The axis of the thinking

Rather than keeping every intrusion out, the aim is to **reduce the amount that can be taken at one time, make it so that nothing can be taken without staying, and notice early**.
Version 1 has no mechanism for noticing a swap of the screen's program. In Phase 2, we have started writing the design of a watch by users' devices
(`docs/en/design-skeleton.md` §10, `docs/en/ADR-025-watch-by-users-what-it-protects.md` and `docs/en/ADR-026-watch-mechanism.md`).
**It is a design under consideration. There is a sample for the chain (swap → notice → report → re-check → stop accepting orders) and for the in-page check, and it has only been run on one version of Firefox, by automated operation (`sample/README.md`, section "第 3 段", Japanese; what was changed in the browser extension after the last verification has not been seen yet). The in-page check misses the case where the whole page is replaced and the case where the correct file is returned only when it fetches again (in the verification of the sample, a device with the extension noticed both). "Notice early" has not been achieved. What is protected and how much is lost are in `docs/en/design-skeleton.md` §10.1. The data of people who used the page before it is noticed cannot be protected. Even after accepting orders is stopped, some people are expected to have data stolen through a page that remained on their device (inferred). The review of 2026-12-29 found weaknesses, among them that a device with the extension is expected to be recognisable by the server (`docs/en/design-skeleton.md` §7 items 32 and 40).** The outlook on how we proceed is in `ROADMAP.en.md`.

## The wall this project faces

On e-commerce sites and membership sites, the server side needs to use the data.

- Delivery: the address has to be handed to the warehouse and the carrier.
- Law: there is a duty to keep records of orders and invoices for some years in a form the company can read.
- Inquiries: staff cannot respond unless they can look up the order.
- Fraud detection and promotion: the company wants to use the purchase history.

We see the last point, more than technology, as the biggest reason adoption does not advance.

This view was reasoned from the mechanism; it has not been verified with numbers.
The detailed points are in `docs/research/first-discussion-20261225.md`.

## The current stage

- **There is a design skeleton and a small sample.** The sample makes only these work: the flow of one order, the flow of discarding a shipping key whose term has come, and the Phase 2 watch chain (using a Firefox extension and an in-page check).
  The sample is in `sample/` (explained in `sample/README.md`).
- **It is a design under consideration and has not been reviewed by a human expert.** Do not use it as it is in a production system.
- **There are points that are not verified.** The combinations of device and browser in which the person's key can be derived from a passkey have not been verified on real devices.
  On devices where it cannot be derived, the design takes the path of opening with a key kept inside the device (`docs/research/login-and-recovery.md`). Neither path has been verified on real devices.
  The legal treatment when encrypted data leaks has not been looked into either. Whether a billing envelope that the company alone cannot read unless outside people are assembled satisfies the retention duty has not been verified either
  (`docs/en/design-skeleton.md` §8).
- **There are places that are not decided.** For example: who opens the seal after shipping; whether an order marked as fraud is stopped before shipping; how to verify the contents and the re-attachment of the billing-name-and-address envelope.
  It is decided that the billing address is kept, until shipping, under the key that the everyday machine uses (weakness 22).
  These are written as accepted weaknesses in §7 of the design skeleton (mainly 20–30).
- **What was run and verified in the sample is only part of the design.** Signatures, match values, the billing envelope, the double seal, subscriptions and so on are a design on paper only.
- **Some of the premises about the law are provisional.** We provisionally assume that the shipping address is not included in the documents that carry a retention duty.
  This has not been confirmed by an expert. A shop that uses this design must check with an expert itself
  (`docs/decisions/ADR-012-provisional-no-retention-duty-for-address.md`).
- Version 1 is the tag `v1.0.0`. What was taken to constitute Version 1 is in `docs/decisions/ADR-019-phase1-version1-definition.md`.
  main is partway through Phase 2, which came after. A mechanism for noticing a swap of the screen and the public keys is not in Version 1; in Phase 2 we wrote its design and added a sample (`sample/README.md`, section "第 3 段", Japanese).

## Reading order

1. Read the design skeleton in `docs/en/design-skeleton.md`. The scope of protection is §1, the undecided places and the accepted weaknesses are §7, and the provisional decisions and unverified points are §8
2. In `sample/README.md` (Japanese), see what works in the sample, what was verified, and what is weak
3. In `docs/current/INDEX.md` (Japanese), look for the reasons for decisions (ADRs) and the research documents
4. `PROGRESS.md` (Japanese) is the record of how the work is progressing. The outlook from here is `ROADMAP.en.md`
5. The literature and sites referred to in Phase 2 are in `docs/en/references-phase2.md`

In the documents, "the owner" (ユーザー) means the owner of this project, the person who decides. "The drafter" (文書を起こした側) means the AI assistant (Claude) that made proposals at the owner's direction and wrote the documents and the sample code.
The reviews, audits and inspections that appear in the documents were also done by the same AI assistant, run in a separate setting that did not carry the history up to that point. **They are not a review by a human expert.**

## License

- Documents: CC BY 4.0 (`LICENSE-CC-BY-4.0.txt`)
- Sample code (under `sample/`): MIT (`sample/LICENSE`)

How they are divided is written in `LICENSE`. Both come with no warranty.
