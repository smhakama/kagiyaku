# ADR-026 The watch mechanism: two checks, a common browser extension, signed manifests, a shop registry, redundant report paths, and stopping accepting orders in three tiers

> English translation of [ADR-026-watch-mechanism.md](../decisions/ADR-026-watch-mechanism.md), translated on 2026-12-29 by the AI assistant that drafted the documents. The Japanese version is the source; if the two differ, the Japanese version is correct.

- Date: 2026-12-29
- Status: decided (the owner). The proposals were put forward by the drafter, and the owner gave an OK to each item. The section "Proposals for details" has not received individual OKs
- Position: a design under consideration. Not reviewed by a human expert. **When this was written there was no sample. On 2026-12-29 a sample for the chain and for the in-page check was written (`sample/README.md`, section "第 3 段", Japanese; it has only been run on one version of Firefox)**

The thinking, and what it protects = [ADR-025](ADR-025-watch-by-users-what-it-protects.md). Discussion notes = [../research/ideas/20261229-町会の見守り.md](../research/ideas/20261229-町会の見守り.md).

## Decision

1. **Combine two checks.**

   | | In-page check | Browser extension |
   |---|---|---|
   | Who uses it | All customers | Customers who volunteer to be watchers, and staff on the shop's inner side |
   | What it can notice | A swap of the public key alone; mistakes in updates on the shop's side; rewriting of only some files that leaves the check untouched | A wholesale swap of the screen's program and the public keys |
   | What it cannot notice | When the check itself is removed; when the correct files are returned only to the re-fetch (added on 2026-12-29 after it was seen in the sample. ADR-028) | When the key that signs the manifests, the browser extension itself, or the shop registry is taken |

   We accept asking some of the customers to install a browser extension.
2. **Make the browser extension a single one, common to many shops.** If each shop builds its own, customers would have to install as many as there are shops, and it would be hard to spread.
3. **Make two reference manifests, and sign them with keys that are outside the outward-facing server.** The signing keys are also split into two.

   | Manifest | Content | When it changes | Who signs | Where the key is kept |
   |---|---|---|---|---|
   | Program | For each file that makes up the screen: hash, version, date and time, expiry | When the screen is updated | A person. Signs after confirming the update | A place that is not normally connected |
   | Public keys | The public keys used for sealing (which month, which use, which key, expiry) | Every month | A program on the inner side. Signs when the key is created | The inner side. Cannot be touched from the outward-facing server |

   The signing key on the inner side is itself signed with the person's key, saying "this key is approved until this expiry". Even if the inner-side key is taken, the program manifest is expected not to be forgeable.
   (Corrected after the review of 2026-12-29: this used to say the key "is expected to be revocable with the person's key". A means of revoking it is not decided. An old endorsement is accepted while it is within its term. Design skeleton §7 item 35)
   **The signing key on the inner side is not given to the opener.** It is kept in a place with the same conditions as the keys that open the seals (it cannot be extracted; every use leaves a record under an administration separate from the opener. [ADR-016](../decisions/ADR-016-aggregate-path-open-scope-key-holder.md)).
4. **Set up a shop registry.** It is a list of the shops (domains) taking part in the watch and each shop's root public key (the public key of the person's key). It is not a roster of customers.
   - The registry is signed by its administrator and distributed to the browser extension separately, by a path that does not go through the shop's server.
   - Registration of a shop, replacement of a key, and cancellation of a registration take effect after a waiting time.
   - The history of changes is published so that anyone can check it.
5. **Place the report intakes separately from the outward-facing server. Making them redundant is mandatory (the owner).**
   - The report intakes are separated from the outward-facing server in location and in credentials.
   - The destinations of the report intakes are listed in the shop registry. They are not received from the shop's server.
   - The shop's inner side goes to the report intakes to fetch. No path is made that connects from outside to the inner side (§2 of the design skeleton).
   - There is not to be only one report intake.
6. **Make the flow of stopping accepting orders three tiers.**

   | Tier | Trigger | Action | Who decides |
   |---|---|---|---|
   | 1. The person's own screen | The browser extension or the in-page check found a mismatch | Stop that screen and tell the person. Send a report to the intakes | Automatic |
   | 2. The whole shop | The shop received a report | The shop's device re-checks. If the same mismatch appears, stop accepting orders | Automatic |
   | 3. Does not reproduce | On the shop's device, the correct screen appeared | Investigate which it is: a targeted attack, a false report, or a mismatch in the middle of an update | Staff |

   Customer reports alone do not stop the whole shop. This is because that would allow an attack that stops the shop with false reports.

## What the reference does not decide

This reference shows a design; it is not a service that operates a watch ([ADR-001](../decisions/ADR-001-purpose-public-design-reference.md)). For the following three, who takes them on is not decided, and only the conditions are written.

| Thing | Conditions |
|---|---|
| Whoever builds and distributes the common browser extension | Has no stake in the shops. Anyone can check the contents of the browser extension. It narrows its targets to registered shops only and does not touch the keys of the seals |
| The administrator of the shop registry | Has no stake in the shops. Publishes the history of changes. Places a waiting time on changes |
| Whoever runs the report intakes | Separates them from the outward-facing server in location and in credentials. Two or more report intakes are also separated from each other |

Whether the common browser extension is built new or rides on something that already exists is not decided either. The number of days of the waiting time, and whether to add a public log (a transparency log), are not decided either.
We do not build a product that can be distributed (rule 1 in `CLAUDE.md`). Whether to build a sample, and its scope, are not decided in this ADR.

## The part a shop can adopt on its own, and the part that needs someone outside the shop

The reader is a developer redesigning their own site (ADR-019). We write separately how much can be adopted by one shop.

| Layer | Content |
|---|---|
| (a) One shop can adopt on its own | The reference manifests and signatures; splitting the signing keys into two; the public-key manifest; the in-page check; the three tiers of stopping accepting orders; redundant report intakes separate from the outward-facing server |
| (b) Needs someone outside the shop | The common browser extension; the shop registry. The patrol by the shop's device also uses the browser extension (moved from (a) after the review of 2026-12-29) |

About (b), all this reference writes is the conditions to be met and the weaknesses when they are taken. It does not write the practicalities of distribution, operation or registration.
**While (b) does not exist, the only means of noticing a wholesale swap is the patrol by the shop's device, with a comparing tool the shop prepares itself.** If the shop's device is recognised, it does not work.
The review of 2026-12-29: a device with the browser extension (including the shop's device) is expected to be recognisable by the server from the order in which it fetches the manifests (design skeleton §7 item 32).

A shop can set up the report intakes by itself. However, the browser extension learns the destinations of the intakes from the registry. While (b) does not exist, what reaches the intakes is only the reports from the in-page check and the test reports from the shop's device.
The in-page check also, when it finds a mismatch, tells the person and sends a report to the intakes (made a decision in ADR-028 item 8). Its destination arrives together with the page, so if the whole page is swapped, the report is not sent.
The in-page check cannot read the program that arrived and is running, so it fetches the files again and compares them. It misses a swap when the correct file is returned only to the second fetch (seen in the sample on 2026-12-29; an accepted weakness in ADR-028).

## Proposals for details (have not received individual OKs)

**2026-12-29: the proposals in this section were sorted, in [ADR-028](ADR-028-watch-details-sorted.md), into decisions, values the shop decides, and what the reference does not decide.** What follows was written before that sorting.

These are the drafter's proposals.

From report to response:

- The operation of stopping accepting orders is not performed inside the outward-facing server. This is because whoever took it over could pretend to have stopped. Cut in front of the server, and have the inner side stop going to fetch envelopes. The authority to stop is separated from the credentials of the outward-facing server.
- Install the browser extension on the shop's device too, and open the screen at a set interval (patrol). Even if there is not a single report, tier 2 can be entered. The interval is a value the shop decides.
- The shop's device re-checks several times, changing location and line. Even if the correct screen appears just once, it is not treated as "nothing abnormal".
- What is put in a report is the name, hash, version and time of the mismatched file. The contents of the order and the history of screens viewed are not sent. Only when the person agrees, the program file that arrived is attached.
- So as not to stop by mistake because of a mismatch in the middle of an update, distribute the new manifest first, and for a while treat both the new and the old as correct.
- Resumption is not automatic. Rebuild the outward-facing server from a trusted source, replace the shipping public keys, confirm that it matches the manifests, and then a person decides.
- Notify the people who used the screen during the swap. The range is taken to be from the time of the last patrol that "matched" until the time of the stop. People who used a page left on their device after the stop are not in this range (design skeleton §7 item 40; widening the range is a candidate for Phase 3; the owner, 2026-12-30). People who only opened the screen do not remain in the orders, so the notice may not reach everyone.

Watch over the public keys:

- The in-page check also verifies against the public-key manifest. A swap of the public keys alone is expected to be noticeable even by people without the browser extension.
- If an order whose envelope cannot be opened arrives at the inner side, count it as a report.
- If the inner-side signature, which should be used once a month, is used twice, count it as a report of an abnormality.

The form of the redundancy:

- Make the report intakes two or more, and separate their locations, credentials and operators from each other. Two placed in the same place do not count as redundant.
- The browser extension sends the same report to all the report intakes. Number the reports and remove duplicates on the inner side. If there is a report that arrived at only one of them, tell the staff.
- A report that could not be sent is kept locally by the browser extension and re-sent later.
- The shop's device periodically sends a test report to each report intake.
- The report intakes do not judge the contents. They only limit the number.
- Whether to apply the same thinking to the path that distributes the registry, the shop's patrol devices, and the means of stopping accepting orders is not decided.

The other ideas that came up in the discussion (reports from regular customers; a form in which the browser extension remembers the shop's key; a form that uses passkeys for changes to the registry) are not put into the decision or the design skeleton.
They are left in §12 and §13 of the discussion notes ("The scope and finishing line of Phase 2" in ADR-025).

## Premises

- The screen's program is the same for everyone. The parts that differ by person are separated from the program and fetched as data.
- Passkey login does not substitute for the shop registry. What a passkey shows is that the customer is the person themself, not that the screen the shop served is correct.
  For someone who has taken over the server of the correct domain, the customer's passkey goes through as it is.

## Similar mechanisms, and what we looked into

The check "compare the program that arrived against a manifest kept somewhere else" already exists. The novelty of this design does not lie there.
The list of the literature and sites referred to, and how far each was read = [references-phase2.md](references-phase2.md)

| Name | Content | How it was examined |
|---|---|---|
| [Code Verify](https://github.com/facebookincubator/meta-code-verify) | A browser extension that, for one company's services, compares the JavaScript and CSS that arrived against hashes kept somewhere else | Read part of the source and the description (4.3.0) |
| [WEBCAT](https://github.com/freedomofpress/webcat) | A common browser extension that, for registered sites, compares against a signed manifest and stops the load if it does not match. Places a waiting time on changes to registration. At the trial stage | Read the explanatory document. Did not read the source |
| [WAIT](https://arxiv.org/abs/2104.06136) (2021) | Research in which a browser extension checks the served program against a public log | Read the full text |
| [WAICT](https://hacks.mozilla.org/2026/05/trustworthy-javascript-for-the-open-web/) | A mechanism in which the browser itself refuses a program that is not in a public log. In the middle of standardisation | Read the body of the explainer document. The two articles (2026-05 and 2025-10) were seen through a summary read in a separate session, and short quotations |

We see this design as putting its effort into three places: (1) connecting what one person noticed to the shop's response, and using it also to protect people who have not installed the browser extension;
(2) also watching the public keys used for sealing, which arrive as data rather than as program; (3) pairing it with a design that reduces the amount that can be taken.
Whether the mechanisms above have reports to the shop has not been verified.

When a standard browser mechanism (WAICT and the like) becomes usable, the check part is expected to be something that can be left to it. What remains then is not decided.

What is not verified:

- How reliably a browser extension can read the contents of the program that arrived. It is expected to differ by browser (Firefox has an interface for reading the contents that arrived. Chrome has not been verified).
  2026-12-29: on Firefox 162, the sample's extension could read the responses for the HTML, the scripts, the style sheet and the public key. A style sheet served in a form that may be kept locally was sometimes not visible (`docs/research/verification/20261229-見守りの通しの確認.md`, Japanese).
- How far browser extensions can be used in smartphone browsers (only secondary information was seen).
- The right values for the length of the waiting time, the patrol interval, and the number of report intakes.
- Whether the sample's screen (`sample/web/`) has a form that fits this check. 2026-12-29: for the extension's check, it could be used as it is. The in-page check was added with two more program files and one path that serves its settings (`docs/research/verification/20261229-画面に入れる検査の確認.md`, Japanese).

## Accepted weaknesses

Written in items 31–38 of §7 of the design skeleton (item 39 holds what ADR-028 and the sample showed; item 40 holds what the review of 2026-12-29 showed). The main ones:

- Because who holds the common browser extension and the shop registry is not decided, while they do not exist, the only means of noticing a wholesale swap is the patrol by the shop's device, with a comparing tool the shop prepares itself.
- If only people who have not installed the browser extension are targeted, no report goes out and it is not reproduced on the shop's device either. It may not even enter tier 3, and it does not stop (corrected after the review of 2026-12-29; it used to say "it goes into tier 3 and does not stop until staff judge").
- If any one of the person's key that signs the manifests, the common browser extension, or the key of the administrator of the shop registry is taken, the fake becomes "correct". The latter two affect all shops.
- If the signing key on the inner side is taken, a swap of the public keys cannot be noticed (a means of revoking it is not decided; it lasts until the term of the endorsement runs out. Corrected after the review of 2026-12-29). If the outward-facing server has also been taken, new orders are read with no upper limit on the number of openings.
- During the registry's waiting time, a legitimate replacement of a key does not take effect either.
- The report intakes become a target for false reports. If all the report intakes are blocked, reports do not arrive.

Consolidated document = [design-skeleton.md](design-skeleton.md) §10
