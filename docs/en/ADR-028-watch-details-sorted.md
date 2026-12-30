# ADR-028 Sort the details of the watch into decisions, values the shop decides, and what the reference does not decide

> English translation of [ADR-028-watch-details-sorted.md](../decisions/ADR-028-watch-details-sorted.md), translated on 2026-12-29 by the AI assistant that drafted the documents. The Japanese version is the source; if the two differ, the Japanese version is correct.

- Date: 2026-12-29
- State: decided (the owner). The drafter put forward the proposals and the owner approved them together (they were not compared and chosen one item at a time)
- Status of this document: a design under consideration. It has not been reviewed by a human expert. **When this was written there was no sample. On 2026-12-29 a sample for the chain and for the in-page check was written (`sample/README.md`, section "第 3 段", Japanese; it has only been run on one version of Firefox)**

The "proposals for details" in [ADR-026](ADR-026-watch-mechanism.md) are sorted to fit condition 1 of Version 2 ([ADR-027](ADR-027-phase2-version2-definition.md)).

## Decisions

1. The operation of stopping accepting orders is not carried out inside the outward-facing server. It is cut in front of the server, and the inner side stops going to fetch envelopes. The authority to stop is kept separate from the credentials of the outward-facing server.
2. Resuming is not automatic. A person decides after the outward-facing server has been rebuilt from a trusted source, the shipping public keys have been replaced, and agreement with the manifests has been confirmed.
3. The browser extension is also put on the shop's device, which opens the page at a set interval (patrol). Even without a report, if it finds a mismatch, it enters tier 2 of the flow for stopping accepting orders.
   When re-checking, it looks several times, changing location and network. Even if the correct page appears once, that is not taken as "nothing abnormal".
4. What a report includes is only the name of the mismatched file, the hash, the version and the time. The contents of orders and the history of pages viewed are not sent. The program file that arrived is attached only when the person consents.
5. People who become watchers are shown what is looked at and what is sent, and their consent is obtained. Even if they decline, they can still shop.
6. At an update, the new manifest is distributed first, and for a while both the new and the old are treated as correct.
7. People who used the page during the swap are informed. The range is taken to be from the time of the last patrol that "matched" to the time of the stop. People who used a page left on their device after the stop are not in this range (design skeleton §7 item 40; widening the range is a candidate for Phase 3; the owner, 2026-12-30).
8. The in-page check also checks against the program manifest and the public-key manifest, and on a mismatch it tells the person and sends a report to the intakes.
   **(Added on 2026-12-29. Three points that the side writing the sample proposed and the owner approved.)** For programs, it fetches the files in the manifest again and compares them (a page cannot read what actually arrived and is running).
   Whether to let the person order when the check cannot be completed (the manifest cannot be fetched, or the signature cannot be verified) is decided by the shop (the table below). The sample does not let them order.
   The in-page check runs on everyone's device, so the consent in item 5 is not asked for. The page shows what it compares and what it sends.
   (The form in the sample: for the public key, it compares the value actually used for sealing. What it sends is the same as in item 4. The owner decided on 2026-12-30 that these two points stand as they are. Which failures are reported and which are not, how many reports one check may send, and how the configuration is served where there is no watch: the owner decided on 2026-12-29 that these stay as they are in the sample. The content is under "仮の選び" in `sample/README.md`, Japanese.)
9. The following are also counted as reports of an abnormality: a report that arrived at only one of the intakes; an envelope that arrived at the inner side and cannot be opened; the inner signature that should be used once a month being used twice.
10. The form of redundancy: the intakes are kept separate from each other in location, credentials and operator. The browser extension sends the same report to all the intakes, and if it cannot send, it keeps the report locally and sends it again later.
    Reports carry a number, and duplicates are removed on the inner side. The shop's device sends a test report to each intake regularly. The intakes do not judge the contents; they only limit the volume.
11. **(Added on 2026-12-29. Decided by the owner)** If the patrol of the shop's device fails to finish a set number of times in a row, accepting orders is stopped.
    "Fails to finish" means that the load of the page does not finish within a set time, or that the body of the page cannot be compared. A patrol that did not finish is not counted as one that matched.
    The reason: running the sample showed that, in an attack that sends the whole swapped page and never ends the response, the extension cannot get as far as comparing, and no report comes from the customers' devices.

## Values the shop decides

| Item | Default of the reference |
|---|---|
| Patrol interval of the shop's device | The shop decides. The expected maximum loss in an attack on everyone is determined by this (ADR-025). This expectation does not hold when the form that never ends the response is continued, when the shop's device is recognised, nor for a targeted attack (design skeleton §7 items 32 and 40). The people who use a page left on their device after the stop are not included in this expectation (design skeleton §10.1 and §7 item 40) |
| How long both the new and the old manifests are accepted | The shop decides |
| Number of report intakes | Two or more (item 5 of ADR-026) |
| How many patrol devices, and how many means of stopping accepting orders, to have | The shop decides. With only one, the watch stops if that one is blocked |
| After how many unfinished patrols in a row accepting orders is stopped, and after how many seconds one patrol is cut off (item 11) | The shop decides (the sample uses 3 times and 15 seconds) |
| Whether to let the person order when the in-page check cannot be completed (item 8) | The shop decides (the sample does not let them order) |
| After how many matching patrols in a row following a report it is treated as "not reproduced" and passed to staff (item 3); the interval of the test reports from the shop's device (item 10) | The shop decides (the sample uses 3 times; test reports are not in the sample). Added after the second review of 2026-12-29 because it was missing from the sorting (the drafter's proposal; the owner decided on 2026-12-30 that it stands as it is) |
| The length of the term of the manifests and of the endorsement that approves the inner key | The shop decides (the sample uses 30 days for the program manifest and 60 days for the endorsement). Because a means of revoking is not decided, this is the upper limit on how long it continues after a key is taken (the review of 2026-12-29) |

## What the reference does not decide (counted as accepted weaknesses)

- The number of days of the shop registry's waiting time, and whether the route that distributes the registry is made redundant. These are for the registry's administrator to decide.
- Whether a public log (transparency log) is added.
- What remains of this mechanism once the browsers' standard mechanism (WAICT and the like) becomes usable.

## Accepted weaknesses

- What "in front of the server" in item 1 is (the entry point of the traffic, name resolution, and so on) depends on the shop's set-up. If the mechanism in front is taken, it cannot be stopped.
- While "both the new and the old are accepted" in item 6, an attack that serves the old version is not noticed, even if the old program has a weakness.
- The notice in item 7 may not reach people who only opened the page, because they leave no order.
- The report from the in-page check in item 8 is not sent if the whole page is swapped, because its destination arrives together with the page (ADR-026).
- The program check in item 8 compares what was fetched again. If the server returns the correct file only to the second fetch, the check misses the swap.
  What it can notice is a mistake in the shop's own update and a partial rewrite that leaves the check untouched. It is not counted as a protection against swapping (the sample showed that it misses).
- With "do not let the person order when the check cannot be completed" in item 8, orders can be stopped merely by not serving the manifest. In a browser that cannot verify the signature, ordering is not possible.
- The report in item 8 is sent from the customer's device to the intakes without asking for consent. The intakes can see the network address of the device that sent it.
- The wording and presentation of the consent in item 5 are not decided. The sample showed a minimal form (2026-12-29; the wording was corrected on 2026-12-30. `sample/extension/consent.html`).
- Because of item 11, accepting orders stops when the shop's page is merely slow, even without a swap (when the state in which the shop's device cannot open the page continues a set number of times). The owner accepted this (2026-12-29).
- The weaknesses found in the review of 2026-12-29 are written in the design skeleton §7 items 32, 35, 37 and 40 (devices with the browser extension are expected to be recognisable; there is no means of revoking; a third party's page can cause reports; the never-ending attack can be continued; response headers; what remains after the stop; a third party can cause a stop).
- Whether the manifest's version has gone back is not checked. If an old manifest that is still within its term is served again, it is not noticed (the owner, 2026-12-29: not included in the sample either).

Summary document = [design-skeleton.md](design-skeleton.md) §10
