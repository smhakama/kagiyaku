# Literature and sites referred to in Phase 2 (the watch)

> English translation of [references-phase2.md](../research/references-phase2.md), translated on 2026-12-29 by the AI assistant that drafted the documents. The Japanese version is the source; if the two differ, the Japanese version is correct.

- Date: 2026-12-29
- Position: a record of what was looked into. **How far each item was read is written item by item.** What was not read is not used as if it had been read.
- Where it was used: [ADR-025](ADR-025-watch-by-users-what-it-protects.md), [ADR-026](ADR-026-watch-mechanism.md),
  §10 of the [design skeleton](design-skeleton.md), and the [discussion notes](../research/ideas/20261229-町会の見守り.md)

The material at the start of the discussion was the owner's concept document (not published) and a list of literature made by another AI assistant (ChatGPT).
For the 8 papers that were on that list (items 1 and 5–11 in the table below), we confirmed against the DOI registration (Crossref) and arXiv that the title, authors, year and venue match. The author names of item 1 follow the paper itself. The DOI of item 7 was obtained by looking up the title in Crossref.
The words in the "How it was examined" column: **Full text** = read the full text. **Part** = read the abstract and part of the full text. **Bibliographic** = confirmed only that the title, authors and year really exist.
**Summary** = only seen in a summary of search results or in the findings of another AI assistant (GPT); the original was not opened.

## 1. Papers

| No. | Literature | How it was examined | How it is used in this design |
|---|---|---|---|
| 1 | E. Meißner, F. Kargl, B. Erb. "WAIT: Protecting the Integrity of Web Applications with Binary-Equivalent Transparency." 2021. [arXiv:2104.06136](https://arxiv.org/abs/2104.06136) | Full text | A form in which a browser extension checks the served program against a public log. The main assumption is an attack in which an insider targets particular users. The idea of combining SRI and CSP to verify the whole with the hash of the one root document |
| 2 | C. Reis, S. D. Gribble, T. Kohno, N. C. Weaver. "Detecting In-Flight Page Changes with Web Tripwires." USENIX NSDI, 2008. [PDF](https://homes.cs.washington.edu/~yoshi/papers/tripwires.pdf) | Part | A prior example in which a checking program put into the page examines changes in the contents that reached the viewer. The adversary is tampering in transit. The paper also writes that the check can be removed. The grounds for the limits of the "in-page check" |
| 3 | J. Wilberding, A. Yates, M. Sherr, W. Zhou. "Validating Web Content with Senser." ACSAC, 2013. [doi:10.1145/2523649.2523669](https://doi.org/10.1145/2523649.2523669)・[PDF](https://seclab.cs.georgetown.edu/papers/senser.pdf) | Part | A prior example in which volunteer relay points fetch the same page and decide the version by majority vote. The adversary is tampering in transit; takeover of the server is not in its scope. Material for the judgement not to use a majority vote |
| 4 | I. Esiyok, P. Berrang, K. Cohn-Gordon, R. Künnemann. "Accountable Javascript Code Delivery." NDSS, 2023. [arXiv:2202.09795](https://arxiv.org/abs/2202.09795) | Summary | Research that makes it possible to show afterwards what was served, with a signed manifest and a public log. It is said to include an analysis of how Code Verify is built |
| 5 | A. Bartoli, G. Davanzo, E. Medvet. "A Framework for Large-Scale Detection of Web Site Defacements." ACM Transactions on Internet Technology, 2010. [doi:10.1145/1852096.1852098](https://doi.org/10.1145/1852096.1852098) | Bibliographic | It was in the list as a prior example of watching many sites from outside. Not used in the design |
| 6 | Cho. "Intelligent On-Off Web Defacement Attacks and Random Monitoring-Based Detection Algorithms." Electronics, 2019. [doi:10.3390/electronics8111338](https://doi.org/10.3390/electronics8111338) | Bibliographic | An attack that repeats tampering and reverting, avoiding the times of monitoring. The source of the idea of making the times of the patrol hard to predict. The full text was not read |
| 7 | B. Chapuis, O. Omolola, M. Cherubini, M. Humbert, K. Huguenin. "An Empirical Study of the Use of Integrity Verification Mechanisms for Web Subresources." The Web Conference (WWW), 2020. [doi:10.1145/3366423.3380092](https://doi.org/10.1145/3366423.3380092) | Bibliographic | A study of how SRI is used. Not used in the design |
| 8 | W. Zhong et al. "Byzantine Fault-Tolerant Consensus Algorithms: A Survey." Electronics, 2023. [doi:10.3390/electronics12183801](https://doi.org/10.3390/electronics12183801) | Bibliographic | Material for the case where a majority vote is adopted. Since we do not use a majority vote, not used in the design |
| 9 | M. Platt, P. McBurney. "Sybil in the Haystack: A Comprehensive Review of Blockchain Consensus Mechanisms in Search of Strong Sybil Attack Resistance." Algorithms, 2023. [doi:10.3390/a16010034](https://doi.org/10.3390/a16010034) | Bibliographic | A review of attacks that increase fake participants. Same as above |
| 10 | A. Biryukov, D. Feher. "ReCon: Sybil-resistant consensus from reputation." Pervasive and Mobile Computing, 2020. [doi:10.1016/j.pmcj.2019.101109](https://doi.org/10.1016/j.pmcj.2019.101109) | Bibliographic | Consensus that selects participants by reputation. Same as above |
| 11 | V. Pathak, L. Iftode. "Byzantine fault tolerant public key authentication in peer-to-peer systems." Computer Networks, 2006. [doi:10.1016/j.comnet.2005.07.007](https://doi.org/10.1016/j.comnet.2005.07.007) | Bibliographic | Authentication of public keys in P2P. Same as above |
| 12 | D. Wendlandt, D. G. Andersen, A. Perrig. "Perspectives: Improving SSH-style Host Authentication with Multi-Path Probing." USENIX Annual Technical Conference, 2008. [page](https://www.cs.cmu.edu/~dga/papers/perspectives-usenix2008/) | Summary | The idea of confirming whether the same key is seen from several places. What is looked at is the key, not the served program |
| 13 | M. Alicherry, A. D. Keromytis. "DoubleCheck: Multi-path verification against man-in-the-middle attacks." IEEE ISCC, 2009 | Summary | The idea of fetching the certificate again by a different path and comparing |
| 14 | M. S. Melara et al. "CONIKS: Bringing Key Transparency to End Users." USENIX Security, 2015. [page](https://www.usenix.org/conference/usenixsecurity15/technical-sessions/presentation/melara) | Summary | The idea of making a directory of public keys checkable by users and by watchers. Close to the public-key manifest and to publishing the history of the registry |
| 15 | N. Michalakis et al. "Ensuring Content Integrity for Untrusted Peer-to-Peer Content Distribution Networks" (Repeat and Compare). USENIX NSDI, 2007. [page](https://www.usenix.org/legacy/events/nsdi07/tech/full_papers/michalakis/michalakis_html/index.html) | Summary | The idea, in P2P distribution, of another point redoing the work and comparing. The title was not confirmed by opening it |

## 2. Existing mechanisms and their descriptions

| No. | Name and source | How it was examined | How it is used in this design |
|---|---|---|---|
| 16 | Meta "Code Verify". [repository](https://github.com/facebookincubator/meta-code-verify) (as of 4.3.0)・[explanatory article (2022)](https://engineering.fb.com/2022/03/10/security/code-verify/) | Read the repository's README, configuration and part of the source. The article was not opened | That a browser extension comparing the JavaScript and CSS that arrived against hashes kept somewhere else is already in use. Its target is one company's services. The wording that tells the person about a mismatch. Processing that automatically reports to the shop, and processing that stops the screen, were not found in the range we looked at (this is not a confirmation that they do not exist) |
| 17 | Freedom of the Press Foundation "WEBCAT". [introductory article (2025-03-19)](https://securedrop.org/news/introducing-webcat-web-based-code-assurance-and-transparency/)・[repository](https://github.com/freedomofpress/webcat) | Read the body of the article and the repository's README. Did not read the source or the specification | A common browser extension that checks only registered sites; a signed manifest; stopping the load if it does not match; placing a waiting time on changes to registration; distributing the list of registrations to the browser extension in advance. The README says it is at the trial stage |
| 18 | WAICT (Web Application Integrity, Consistency and Transparency). [explainer document](https://github.com/beurdouche/explainers/blob/main/waict-explainer.md)・[Mozilla Hacks article (2026-05-05)](https://hacks.mozilla.org/2026/05/trustworthy-javascript-for-the-open-web/)・[Cloudflare article (2025-10-16)](https://blog.cloudflare.com/improving-the-trustworthiness-of-javascript-on-the-web/) | For the explainer document, read the full text. The two articles were seen through a summary made by having them read in a separate setting, and through short quotations | That there is a direction in which, without a browser extension, the browser itself refuses a program that is not in a public log. At the time of the articles, it is in the middle of prototyping and standardisation. The idea of placing a waiting time on cancellation of registration |
| 19 | MDN "webRequest.filterResponseData()". [page](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/API/webRequest/filterResponseData) | Full text | That Firefox extensions have an interface for reading the contents that arrived. Other browsers have not been verified |
| 20 | Articles about support for browser extensions in smartphone browsers ([example](https://www.makeuseof.com/android-browsers-that-run-extensions-chrome-keeps-leaving-out/)) | Summary | The view that, on smartphones, the people who can use a browser extension are expected to be limited. It is secondary information and has not been verified against the browsers' official documents |

## 3. Specifications

| No. | Specification | How it was examined |
|---|---|---|
| 21 | W3C "Subresource Integrity". [https://www.w3.org/TR/SRI/](https://www.w3.org/TR/SRI/) | Not opened. Seen through the descriptions of WAIT and WAICT |
| 22 | W3C "Content Security Policy Level 3". [https://www.w3.org/TR/CSP3/](https://www.w3.org/TR/CSP3/) | Same as above |
| 23 | RFC 9162 "Certificate Transparency Version 2.0". [https://www.rfc-editor.org/rfc/rfc9162](https://www.rfc-editor.org/rfc/rfc9162) | Not opened. Named as the origin of the idea of publishing a history so that anyone can check it |
| 24 | W3C "Web Authentication" (passkeys). [https://www.w3.org/TR/webauthn-3/](https://www.w3.org/TR/webauthn-3/) | Not opened. "A passkey shows the shop that the customer is the person themself; it does not show that the screen the shop served is correct" is the drafter's understanding and has not been verified against the specification |

## 4. What we looked for and did not find

- A mechanism in which the devices of ordinary viewers vote over P2P and find tampering with the served screen. It was not found by searching or in the findings of another AI assistant. This is not proof that it does not exist.
- A mechanism that connects what the devices of one shop's customers notice to the shop's response (re-check, and stop accepting orders). We have not searched for it yet.

## 5. What has not been looked into

- Supporting evidence for the effect that a watch holds attacks down before they happen (including research on chōkai (neighbourhood association) patrols).
- The full text of the literature marked "Bibliographic" or "Summary" in the tables above.
