# ADR-025 Phase 2 adds a design for a watch by users' devices to "notice early". Put into words what it protects and the range of loss

> English translation of [ADR-025-watch-by-users-what-it-protects.md](../decisions/ADR-025-watch-by-users-what-it-protects.md), translated on 2026-12-29 by the AI assistant that drafted the documents. The Japanese version is the source; if the two differ, the Japanese version is correct.

- Date: 2026-12-29
- Status: decided (the owner). The idea (the chōkai) was put forward by the owner. For the translation of it into a design, the drafter put forward proposals and the owner gave an OK to each item.
  The places where an individual OK was not confirmed are written separately, under "Places not confirmed" below
- Position: a design under consideration. Not reviewed by a human expert. **When this was written there was no sample. On 2026-12-29 a sample for the chain and for the in-page check was written (`sample/README.md`, section "第 3 段", Japanese; it has only been run on one version of Firefox)**

The discussion that comes before entering the mechanism for noticing a swap of the screen and the public keys (item 2 of [ADR-014](../decisions/ADR-014-claim-less-loot-notice-early.md), and [ADR-019](../decisions/ADR-019-phase1-version1-definition.md)) was held on 2026-12-29.
Discussion notes = [../research/ideas/20261229-町会の見守り.md](../research/ideas/20261229-町会の見守り.md). The decision on the mechanism = [ADR-026](ADR-026-watch-mechanism.md).

The purpose ([ADR-001](../decisions/ADR-001-purpose-public-design-reference.md)) does not change. We add design to the third axis of the claim (ADR-014), "notice early".

## Decision

1. **Start Phase 2.** The first thing to handle is the mechanism for noticing a swap of the screen and the public keys (Q13 in `PROGRESS.md`).
2. **Base the thinking on "the chōkai (neighbourhood association) watch" (the owner).** Rather than relying only on large organisations such as local government or the police, hold attacks down with many eyes at the smallest unit.
   The town is one shop (system); the residents are the devices of that shop's users (customers, for an e-commerce site). Only people who have agreed become watchers.
3. **Put the centre of the mechanism on "the flow from report to response" and "the watch over the public keys used for sealing".**
   The check itself, which compares the program that arrived against a manifest, rides on ideas that already exist ("Similar mechanisms" in ADR-026).
4. **State what it protects as follows.**
   What this mechanism protects against is **the names, addresses and contacts of people who use the screen from now on being stolen before they are sealed**.
   What is already in custody is protected by the seal; the watch aims to shorten the "time that cannot be protected", from the swap until it is noticed and stopped.
5. **Write the range of protection and the range of loss as in the tables below.** Do not write "is not stolen", "is always noticed" or "protects everyone".

## Range of protection

This is about the case where only the outward-facing server is taken. The case where the inner side or the opener is also taken falls under the weaknesses in §7 of the design skeleton.

| | What is working | What is protected |
|---|---|---|
| Minimum protection | The seal only. The case where not one part of the watch worked | The names, addresses and contacts already in custody, of people who did not use the screen during the swap |
| Maximum protection | All of: the seal, the browser extension, the reports, and stopping accepting orders | In addition to the above, for what the browser extension compared, people who installed the browser extension, and people who open the screen for the first time after accepting orders was stopped (reworded after the review of 2026-12-29; the owner approved) |

## Range of loss

| | What kind of case | What is lost |
|---|---|---|
| Minimum loss | After the swap, the first to open the screen was a person who had installed the browser extension, and accepting orders could be stopped before anyone else entered anything | Names, addresses and contacts: 0 people. The shop loses the sales during the stop and the effort of recovery |
| Maximum loss (attack on everyone) | The fake was served to everyone | Everyone who used the screen from the swap until accepting orders was stopped. People who use a swapped screen that remained on their device after the stop, and after resuming, are expected to be added (inferred; the row was corrected on 2026-12-30; the owner decided) |
| Maximum loss (targeted attack) | The fake was served only to people who have not installed the browser extension | Everyone who was targeted. It cannot be noticed, and there is no upper limit on how long it continues |
| Maximum loss (the watch itself broken) | One of these was taken: the key that signs the manifests, the common browser extension, the shop registry | Everyone who used the screen before it was noticed. For the common browser extension and the registry, it extends to all registered shops |

- The loss per person who used the screen is not only the name, address and contacts they entered. A fake screen is expected to also be able to take things such as the address book opened by the person's own device (class A),
  and card information entered into a fake input field.
- What cannot be protected in any case: the data that the outward-facing server reads (class D: purchase history, prefecture, amounts and so on).
- Out of scope: a fake shop site; takeover of the customer's device itself; a bad program released through the correct procedure by someone inside the shop.

In an attack on everyone, the number of people lost comes out roughly as follows.

> number of people lost ≒ number of people using the screen per hour × (time until noticed + time for the re-check + time until stopped)

If we rely only on customer watchers, "time until noticed" has no upper limit. If the browser extension is also installed on a device on the shop's side and the screen is opened at a set interval,
then in an attack on everyone, the maximum loss is expected to be held to "the patrol interval + the re-check + until stopped" (ADR-026).
This upper limit does not hold in the case where the shop's device is recognised and served only the correct screen, nor for a targeted attack.
Found in the review of 2026-12-29: this upper limit also does not hold when the form that never ends the response is continued with matching patrols in between. The swapped screen is also expected to remain on customers' devices after accepting orders is stopped, so the loss does not end at the stop (design skeleton §7 item 40). On 2026-12-30 the row of the table above, and the sentence on "what may be written" in §10.1 of the design skeleton, were corrected to match this (the owner).

## Places not confirmed

**Confirmed on 2026-12-29 (the owner): no majority vote is used. A form in which users' devices compare directly with each other (P2P) is postponed.** The first point below, and the P2P part of the second, are decisions.
**Confirmed on 2026-12-29, after the design review (the owner): patrols between shops are postponed (ADR-027). Voting and reputation mechanisms and a watch over the whole Web are not included. The table of the range of protection is approved with the wording corrected after the review.** All three points below are decisions.

- **No majority vote.** The material at the start of the discussion was a concept in which many devices bring their results together and judge by majority vote.
  The drafter put forward the form "compare against the signed manifest, and if there is one mismatch, start a re-check".
  Reason: if the outward-facing server is taken over, the same fake may be served to everyone, and in that case a majority vote answers "normal". If votes are not counted, an attack that increases fake participants is also expected not to work.
- **The line of the scope.** A form in which users' devices compare directly with each other (P2P) and a form in which shops patrol each other are postponed. Voting and reputation mechanisms, and a watch over the whole Web, are excluded.
- The tables of the range of protection and the range of loss were put into words by the drafter at the owner's request.

## The scope and finishing line of Phase 2

**2026-12-29: the finishing line was decided in [ADR-027](ADR-027-phase2-version2-definition.md).** It was also decided to include a minimal browser extension in the sample. What follows was written before that decision.

- Phase 1 was finished after its finishing line was decided. This is because, without a line, the design widens every time an undecided item is decided (ADR-019). **The finishing line of Phase 2 is not decided yet.**
- Until the line is decided, what is written into the design skeleton goes only as far as decisions 1–6 of ADR-026 and the proposals for their details. The other ideas that came up in the discussion (reports from regular customers; a form in which the browser extension remembers the shop's key;
  a form that uses passkeys for changes to the registry; P2P; patrols between shops) are left in the discussion notes and not put into the design.
- Whether to build a sample, and how far to build it, are not decided either.
- Outlook on how we proceed = [../../ROADMAP.en.md](../../ROADMAP.en.md)

## Reasons

- Version 1 was published with "notice early", one of the axes of the claim, left empty (ADR-019). If the outward-facing server stays taken over, the values before sealing are stolen, and this cannot be noticed.
- Users' devices see what was actually served. A watcher placed outside the shop, once recognised, is served only the correct screen.
  Users' devices are the very side being targeted, so we saw this trick as hard to use against them.
  **The review of 2026-12-29 weakened this view.** A device with the browser extension is expected to be recognisable by the server from the order in which it fetches the manifests (design skeleton §7 item 32).
  Only a watcher that behaves the same as a device without the browser extension cannot be recognised.
- Unless what is protected and how much is lost are put into words, the words "being watched over" are read as stronger than the reality.

## Accepted weaknesses

- The data of the people who used the screen before it was noticed cannot be protected. It is a mechanism for noticing, not a mechanism for stopping theft.
- If only people who have not installed the browser extension are targeted, it is missed (the same as the weakness written in ADR-014). A device with the browser extension is expected to be recognisable by the server, and a targeted attack is a move the attacker can choose (corrected after the review of 2026-12-29; it used to say "it may be missed". Design skeleton §7 item 32).
- Whether the watch holds attacks down before they happen: we have not looked for supporting evidence. We write it only as "the aim".
- The parts of the watch (the browser extension, the registry, the report intakes, the signing keys) become new targets. The weaknesses are written in ADR-026 and in §7 of the design skeleton.
- **Even with the design written, "notice early" is not filled in.** The means of noticing a wholesale swap leans on the common browser extension and the shop registry.
  Who holds these two is not decided in the reference (ADR-026). There is a sample for the chain and for the in-page check (2026-12-29).

Consolidated document = [design-skeleton.md](design-skeleton.md) §1 and §10
