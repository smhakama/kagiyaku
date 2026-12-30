# Outlook (roadmap)

> English translation of [ROADMAP.md](ROADMAP.md), translated on 2026-12-29 by the AI assistant that drafted the documents. The Japanese version is the source; if the two differ, the Japanese version is correct.

[日本語](ROADMAP.md)

- Date: 2026-12-29
- Position: this is an outlook on how we proceed from here. **It is not a promise, and it sets no dates.** What has been decided is in the ADRs in `docs/decisions/`, and progress is in `PROGRESS.md`.
- This project publishes a design reference. It does not build a product for production use (`docs/decisions/ADR-001-purpose-public-design-reference.md`).
  Everything written here is a design under consideration and has not been reviewed by a human expert.

## Phase 1 (done)

Version 1 (tag `v1.0.0`, 2026-12-27). The design skeleton for keeping data sealed in custody, and a sample in two stages (the flow of one order; the flow of discarding the monthly keys).
"Notice early", one of the axes of the claim, was published empty (`docs/decisions/ADR-019-phase1-version1-definition.md`).

## Phase 2 (done): the watch

Version 2 (tag `v2.0.0`, 2026-12-30). It remains a design under consideration and has not been reviewed by an expert.

Aim: when the outward-facing server is taken over and the screen's program or the public keys are swapped, shorten the time until this is noticed and the shop stops accepting orders.
The idea is "the chōkai (neighbourhood association) watch". The devices of one shop's users (customers) watch that shop.

| Step | Content | Status |
|---|---|---|
| 1 | Hold the discussion and decide the direction | Done (2026-12-29. `docs/en/ADR-025-watch-by-users-what-it-protects.md` and `docs/en/ADR-026-watch-mechanism.md`) |
| 2 | Write the design into the design skeleton | Written (`docs/en/design-skeleton.md` §10. The weaknesses in §7 and §10 were corrected after each review and verification) |
| 3 | Decide the finishing line of Phase 2. Confirm the unconfirmed places | Done (2026-12-29). The finishing line is in `docs/en/ADR-027-phase2-version2-definition.md`, the details in `docs/en/ADR-028-watch-details-sorted.md`. No majority vote is used, and P2P is postponed |
| 4 | Inspect the design (through the attacker's eyes; inconsistencies between documents) | Run five times plus one final round, and the findings were either corrected or written down as weaknesses (2026-12-29 and 12-30. The review records under `docs/research/`, Japanese). These are not reviews by experts. The attacker's-eye review was not run on the diff of the last fix. The user decided to regard condition 3 as met (2026-12-30) |
| 5 | Decide the scope and procedure of the sample | Decided (2026-12-29). It is split into a first half (the chain) and a second half (the in-page check) |
| 6 | Write the sample, run it and verify | The first half and the second half are written and were run on one version of Firefox (2026-12-29. `sample/README.md`, section "第 3 段", Japanese). On 2026-12-30 the sample was corrected for review findings and seen again in Firefox (rounds 13 to 18; the last form seen is commit `a9955ee`). Condition 2 (the sample runs end to end) is regarded as met (the owner, 2026-12-29) |
| 7 | When the five conditions are met, release Version 2 (tag `v2.0.0`) | Done (2026-12-30). The user decided to regard conditions 1, 3, 4 and 5 as met as well. What was left (not reviewed by experts; no review after the last corrections; the full English text was compared with the Japanese only once) is in `PROGRESS.md` (Japanese) |

Main points of the Phase 2 design:

- There are two checks: an in-page check (all customers) and a browser extension (customers who volunteer to be watchers, and the shop's staff). The browser extension is a single one, common to many shops.
- The shop signs the manifest of the screen's program and the manifest of the public keys used for sealing, with keys that are outside the outward-facing server.
- The browser extension learns the shop's public key and the destination for reports from the shop registry.
- Reports are sent to two or more report intakes that are separate from the outward-facing server.
- Accepting orders is stopped in three tiers: the person's own screen (automatic); the shop's device re-checks, then the whole shop (automatic); staff, when it does not reproduce.
- What it protects, and how much is lost at the minimum and at the maximum, is written in ADR-025. **The data of the people who used the screen before it was noticed cannot be protected. Even after accepting orders is stopped, some people are expected to have data stolen through a screen that remained on their device (inferred; design skeleton §10.1).**
- What one shop can adopt by itself is: the manifests and signatures, the in-page check, the report intakes, and the flow for stopping accepting orders. The common browser extension and the shop registry need a party outside the shop. The patrol by the shop's device also needs the browser extension.
  **While the common browser extension and the registry do not exist, the only means of noticing a wholesale swap is the patrol by the shop's device, with a comparing tool the shop prepares itself.** The shop's device is expected to be recognisable by the server, and if it is recognised, the patrol does not work (the review of 2026-12-29).

What the reference does not decide: who builds and distributes the common browser extension; who administers the shop registry; who runs the report intakes. Only the conditions are written.

## Postponed and excluded

- Decided (2026-12-29): no majority vote is used. A form in which users' devices compare what they saw directly with each other (P2P) is postponed.
- Decided (2026-12-29): a form in which shops patrol each other is postponed (ADR-027). Mechanisms that judge by voting or reputation, and a watch over the whole Web, are excluded.
- Found in the review and postponed (2026-12-29): a form in which the browser extension fetches the manifests ahead of time, or from somewhere other than the shop's server (to make devices with the browser extension harder to recognise). A means of revoking signatures. How unfinished patrols are counted. The handling of response headers (at present, the sample treats only a reload header (`Refresh`) as a mismatch; other headers are not compared; unfinished patrols are still counted consecutively). A measure to clear what remains on customers' devices when resuming. The browser extension looking at which page a request came from (ADR-027).
- Postponed by decision (2026-12-30): a form that does not put paths missing from the manifest into reports; a form in which responses from sites not in the registry do not go through the browser extension; separating the credential to stop from the credential to resume; a form that discards only the shipping keys while accepting orders is stopped; a form in which the desk accepts patrol results even while it waits for a reply from an intake; carrying both the old and the new keys in the public-key manifest; including, in the range of people informed of a swap, those who used a page left on their device after the stop; comparing a path that carries `?` with the `?` part removed; an upper limit on the size of fetched responses and held bodies (ADR-027).

## Candidates for Phase 3

They are listed under "What is not included in Version 2" in `docs/en/ADR-027-phase2-version2-definition.md`: a review by an outside expert, dealing with the places written as "not decided" (those items of "What is not included in Version 1" in ADR-019 that are not the watch), and others.
Which of them is taken up, and when, is not decided. What is not verified is listed under "What is not verified" in `sample/README.md` (Japanese).
