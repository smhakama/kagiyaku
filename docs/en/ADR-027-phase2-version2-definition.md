# ADR-027 The end of Phase 2 is Version 2; decide the finishing line

> English translation of [ADR-027-phase2-version2-definition.md](../decisions/ADR-027-phase2-version2-definition.md), translated on 2026-12-29 by the AI assistant that drafted the documents. The Japanese version is the source; if the two differ, the Japanese version is correct.

- Date: 2026-12-29
- State: decided (the owner). The drafter put forward the proposal and the owner gave an OK
- Status of this document: a design under consideration. It has not been reviewed by a human expert

The purpose ([ADR-001](../decisions/ADR-001-purpose-public-design-reference.md)) does not change. In the same form as the line for Phase 1 ([ADR-019](../decisions/ADR-019-phase1-version1-definition.md)), this adds "where it ends" to Phase 2.

## Decision

1. **Decide the end of Phase 2.** What is completed is called Version 2.
2. **Version 2 is the state in which nothing is left undecided in the design of the watch ([ADR-025](ADR-025-watch-by-users-what-it-protects.md), [ADR-026](ADR-026-watch-mechanism.md)), a minimal sample runs end to end, and it has been reviewed.**
3. **A minimal browser extension is included in the sample.** Only the browser extension can notice a wholesale swap, so without it, the centre of the claim cannot be run and verified.
   It is only loaded locally and is not distributed. The shop registry is replaced by a local file. One browser is targeted.
4. The detailed scope and procedure of the sample are shown to the owner, and an OK is obtained, before it is written (rule 1 of `CLAUDE.md`).

## Conditions for Version 2

| No. | Condition |
|---|---|
| 1 | Nothing is left undecided in the design of the watch. Each of the "proposals for details" in ADR-026 has been sorted into one of: a decision; a value the shop decides; an accepted weakness; not decided by the reference. A point for which it was decided "this design does not decide it" counts as an accepted weakness (the same as condition 1 of ADR-019) |
| 2 | The sample runs end to end. Swap → notice → report → re-check → stop accepting orders is run through once. It is also checked that it does not stop when nothing has been swapped |
| 3 | It has been reviewed. A review from the attacker's point of view and an end-to-end review of the documents are run, and the findings are fixed. The rule for when to stop repeating the reviews is the same as in condition 4 of ADR-019 |
| 4 | It does not say too much. The range of protection and loss, and "what may be written and what is not written" (ADR-025 and design skeleton §10.1), are aligned across the README, the design skeleton and the description of the sample |
| 5 | The English version is aligned with the Japanese version |

When the five are met, the tag `v2.0.0` is made (made on 2026-12-30; the user decided to regard all five as met. What was left is in `PROGRESS.md`, section "フェイズ 2 の条件", Japanese). The reviews are run by the drafter as a separate pair of eyes; they are not reviews by a human expert.

## What is not included in Version 2 (candidates for Phase 3)

- A form in which users' devices compare what they saw directly with each other (P2P); a form in which shops patrol each other.
- Reports from regular customers; a form in which the browser extension remembers the shop's key; a form that uses passkeys for changes to the shop registry (§12 and §13 of the discussion notes).
- A browser extension of distributable quality; the operation of the shop registry and the report intakes.
- Found in the review of 2026-12-29 and postponed: a form in which the browser extension fetches the manifests ahead of time, or from somewhere other than the shop's server (to make devices with the browser extension harder to recognise); a means of revoking signatures;
  how unfinished patrols are counted; the handling of response headers; a measure to clear what remains on customers' devices when resuming; the browser extension looking at which page a request came from.
  (At present, the sample treats only a reload header (`Refresh`) on a page response as a mismatch; the user decided this on 2026-12-30. Other headers are not compared. Unfinished patrols are still counted consecutively; only the handling of rounds cut off by the time limit, and of rounds that began before a resume, was corrected.)
- Postponed by the owner's decision on 2026-12-30: a form that does not put paths missing from the manifest into reports (now the part before `?` is included); a form in which responses from sites not in the registry do not go through the browser extension at all (now it holds each response until it ends, then hands it to the page);
  separating the credential to stop from the credential to resume; a form that discards only the shipping keys while accepting orders is stopped; a form in which the desk accepts patrol results even while it waits for a reply from an intake; carrying both the old and the new keys in the public-key manifest; including, in the range of people informed of a swap, those who used a page left on their device after the stop; comparing a path that carries `?` with the `?` part removed (now it is stopped as a path missing from the manifest even when the content is the correct one); an upper limit on the size of fetched responses and held bodies.
- A review by an outside expert. Version 2 is also released still described as "a design under consideration".
- Of "What is not included in Version 1" in ADR-019, the items other than the watch.

## Reasons

- Without a line, the design widens every time something undecided is decided (ADR-019). In the Phase 2 discussion too, several ideas that are not put into the design came up in one day.
- Without a sample, "notice early" remains a design on paper only.

## Accepted weaknesses

- Even in Version 2, who holds the common browser extension and the shop registry is not decided. Even if the sample runs, it cannot show that there is a form usable by a real shop.
- The sample's browser extension is for showing the mechanism; the differences between browsers and the behaviour on smartphones are expected not to be verified.
  2026-12-30: they were not verified. The sample has only been run on one version of Firefox. The points that were not verified (other browsers such as Chrome; smartphones) are counted among the "accepted weaknesses" of condition 1 (the owner).

Remaining work = `PROGRESS.md`, `ROADMAP.md`
