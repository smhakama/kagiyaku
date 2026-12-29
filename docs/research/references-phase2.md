# フェイズ 2 (見守り) で参考にした文献とサイト

- 日付: 2026-12-29
- 位置づけ: 調べの記録。**どこまで読んだかを、1 件ずつ書く。** 読んでいないものを、読んだように使わない。
- 使った所: [ADR-025](../decisions/ADR-025-watch-by-users-what-it-protects.md)・[ADR-026](../decisions/ADR-026-watch-mechanism.md)・
  [骨組み](../spec/design-skeleton.md) の §10・[議論の記録](ideas/20261229-町会の見守り.md)

議論の始めの材料は、ユーザーの構想の資料 (公開していない) と、別の AI のアシスタント (ChatGPT) が作った文献の一覧である。
一覧にあった 8 本 (下の表の 1 と 5〜11) は、DOI の登録 (Crossref) と arXiv で、題名・著者・年・掲載先が合うことを確かめた。1 の著者の名前は、論文の本文の表記による。7 の DOI は、題名で Crossref を引いて得た。
「調べ方」の欄の言葉: **本文** = 本文を読んだ。**一部** = 要旨と、本文の一部を読んだ。**書誌** = 題名・著者・年が実在することだけを確かめた。
**要約** = 検索の結果の要約か、別の AI のアシスタント (GPT) の調べで見ただけで、原文を開いていない。

## 1. 論文

| 番号 | 文献 | 調べ方 | この設計での使い方 |
|---|---|---|---|
| 1 | E. Meißner, F. Kargl, B. Erb. "WAIT: Protecting the Integrity of Web Applications with Binary-Equivalent Transparency." 2021. [arXiv:2104.06136](https://arxiv.org/abs/2104.06136) | 本文 | 拡張が、配られたプログラムを公開の記録と照合する形。主な想定は、内部の人が特定の利用者を狙う攻撃。SRI と CSP を組み合わせて、元の文書 1 つのハッシュで全体を確かめる考え方 |
| 2 | C. Reis, S. D. Gribble, T. Kohno, N. C. Weaver. "Detecting In-Flight Page Changes with Web Tripwires." USENIX NSDI, 2008. [PDF](https://homes.cs.washington.edu/~yoshi/papers/tripwires.pdf) | 一部 | ページに入れた検査のプログラムが、閲覧者に届いた中身の変化を調べる先行例。相手は通信の途中の改ざん。検査を外されうることを、論文も書いている。「画面に入れる検査」の限界の根拠 |
| 3 | J. Wilberding, A. Yates, M. Sherr, W. Zhou. "Validating Web Content with Senser." ACSAC, 2013. [doi:10.1145/2523649.2523669](https://doi.org/10.1145/2523649.2523669)・[PDF](https://seclab.cs.georgetown.edu/papers/senser.pdf) | 一部 | 有志の中継点が同じページを取り、多数決で版を決める先行例。相手は通信の途中の改ざんで、サーバーの乗っ取りは対象にしていない。多数決にしない判断の材料 |
| 4 | I. Esiyok, P. Berrang, K. Cohn-Gordon, R. Künnemann. "Accountable Javascript Code Delivery." NDSS, 2023. [arXiv:2202.09795](https://arxiv.org/abs/2202.09795) | 要約 | 署名付きの一覧と公開の記録で、何を配ったかを後から示せるようにする研究。Code Verify の作りの分析を含むという |
| 5 | A. Bartoli, G. Davanzo, E. Medvet. "A Framework for Large-Scale Detection of Web Site Defacements." ACM Transactions on Internet Technology, 2010. [doi:10.1145/1852096.1852098](https://doi.org/10.1145/1852096.1852098) | 書誌 | 外から多くのサイトを見張る先行例として、一覧にあった。設計には使っていない |
| 6 | Cho. "Intelligent On-Off Web Defacement Attacks and Random Monitoring-Based Detection Algorithms." Electronics, 2019. [doi:10.3390/electronics8111338](https://doi.org/10.3390/electronics8111338) | 書誌 | 見張りの時を避けて、改ざんと元に戻すことを繰り返す攻撃。見回りの時を読まれにくくする考えの出どころ。本文は読んでいない |
| 7 | B. Chapuis, O. Omolola, M. Cherubini, M. Humbert, K. Huguenin. "An Empirical Study of the Use of Integrity Verification Mechanisms for Web Subresources." The Web Conference (WWW), 2020. [doi:10.1145/3366423.3380092](https://doi.org/10.1145/3366423.3380092) | 書誌 | SRI の使われ方の調べ。設計には使っていない |
| 8 | W. Zhong ほか. "Byzantine Fault-Tolerant Consensus Algorithms: A Survey." Electronics, 2023. [doi:10.3390/electronics12183801](https://doi.org/10.3390/electronics12183801) | 書誌 | 多数決を採る場合の材料。多数決にしないので、設計には使っていない |
| 9 | M. Platt, P. McBurney. "Sybil in the Haystack: A Comprehensive Review of Blockchain Consensus Mechanisms in Search of Strong Sybil Attack Resistance." Algorithms, 2023. [doi:10.3390/a16010034](https://doi.org/10.3390/a16010034) | 書誌 | 偽の参加者を増やす攻撃の総説。同上 |
| 10 | A. Biryukov, D. Feher. "ReCon: Sybil-resistant consensus from reputation." Pervasive and Mobile Computing, 2020. [doi:10.1016/j.pmcj.2019.101109](https://doi.org/10.1016/j.pmcj.2019.101109) | 書誌 | 評判で参加者を選ぶ合意。同上 |
| 11 | V. Pathak, L. Iftode. "Byzantine fault tolerant public key authentication in peer-to-peer systems." Computer Networks, 2006. [doi:10.1016/j.comnet.2005.07.007](https://doi.org/10.1016/j.comnet.2005.07.007) | 書誌 | P2P での公開鍵の認証。同上 |
| 12 | D. Wendlandt, D. G. Andersen, A. Perrig. "Perspectives: Improving SSH-style Host Authentication with Multi-Path Probing." USENIX Annual Technical Conference, 2008. [ページ](https://www.cs.cmu.edu/~dga/papers/perspectives-usenix2008/) | 要約 | 複数の場所から同じ鍵が見えるかを確かめる考え方。見るのは鍵で、配られたプログラムではない |
| 13 | M. Alicherry, A. D. Keromytis. "DoubleCheck: Multi-path verification against man-in-the-middle attacks." IEEE ISCC, 2009 | 要約 | 別の道から証明書を取り直して比べる考え方 |
| 14 | M. S. Melara ほか. "CONIKS: Bringing Key Transparency to End Users." USENIX Security, 2015. [ページ](https://www.usenix.org/conference/usenixsecurity15/technical-sessions/presentation/melara) | 要約 | 公開鍵の名簿を、利用者と見張りが確かめられるようにする考え方。公開鍵の一覧と、登録簿の履歴の公開に近い |
| 15 | N. Michalakis ほか. "Ensuring Content Integrity for Untrusted Peer-to-Peer Content Distribution Networks" (Repeat and Compare). USENIX NSDI, 2007. [ページ](https://www.usenix.org/legacy/events/nsdi07/tech/full_papers/michalakis/michalakis_html/index.html) | 要約 | P2P の配信で、別の点がやり直して比べる考え方。題名は、開いて確かめていない |

## 2. すでにある仕組みと、その説明

| 番号 | 名前と出どころ | 調べ方 | この設計での使い方 |
|---|---|---|---|
| 16 | Meta "Code Verify"。[リポジトリ](https://github.com/facebookincubator/meta-code-verify) (4.3.0 の時点)・[説明の記事 (2022)](https://engineering.fb.com/2022/03/10/security/code-verify/) | リポジトリの README・設定・ソースの一部を読んだ。記事は開いていない | 届いた JavaScript と CSS を、別の所に置いたハッシュと比べる拡張が、すでに使われていること。対象は 1 つの会社のサービス。食い違いを本人に知らせる文言。店へ自動で知らせる処理と、画面を止める処理は、見た範囲では見つからなかった (無いことを確かめたのではない) |
| 17 | Freedom of the Press Foundation "WEBCAT"。[紹介の記事 (2025-03-19)](https://securedrop.org/news/introducing-webcat-web-based-code-assurance-and-transparency/)・[リポジトリ](https://github.com/freedomofpress/webcat) | 記事の本文と、リポジトリの README を読んだ。ソースと仕様は読んでいない | 登録したサイトだけを検査する共通の拡張・署名の付いた一覧・合わなければ読み込みを止めること・登録の変更に待ち時間を置くこと・登録の一覧を拡張に前もって配ること。README は、試験の段階と書いている |
| 18 | WAICT (Web Application Integrity, Consistency and Transparency)。[説明の文書](https://github.com/beurdouche/explainers/blob/main/waict-explainer.md)・[Mozilla Hacks の記事 (2026-05-05)](https://hacks.mozilla.org/2026/05/trustworthy-javascript-for-the-open-web/)・[Cloudflare の記事 (2025-10-16)](https://blog.cloudflare.com/improving-the-trustworthiness-of-javascript-on-the-web/) | 説明の文書は本文を読んだ。2 つの記事は、別の場で読ませた要約と、短い引用で見た | 拡張なしで、ブラウザ自体が、公開の記録に無いプログラムを拒む方向があること。記事の時点では、試作と標準化の途中。登録の取り消しに待ち時間を置く考え方 |
| 19 | MDN "webRequest.filterResponseData()"。[ページ](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/API/webRequest/filterResponseData) | 本文 | Firefox の拡張には、届いた中身を読む口があること。ほかのブラウザは、確かめていない |
| 20 | スマートフォンのブラウザの拡張の対応についての記事 ([例](https://www.makeuseof.com/android-browsers-that-run-extensions-chrome-keeps-leaving-out/)) | 要約 | スマートフォンでは、拡張を使える人が限られる見込み、という見立て。二次の情報で、ブラウザの公式の文書では確かめていない |

## 3. 仕様

| 番号 | 仕様 | 調べ方 |
|---|---|---|
| 21 | W3C "Subresource Integrity". [https://www.w3.org/TR/SRI/](https://www.w3.org/TR/SRI/) | 開いていない。WAIT と WAICT の説明を通して見た |
| 22 | W3C "Content Security Policy Level 3". [https://www.w3.org/TR/CSP3/](https://www.w3.org/TR/CSP3/) | 同上 |
| 23 | RFC 9162 "Certificate Transparency Version 2.0". [https://www.rfc-editor.org/rfc/rfc9162](https://www.rfc-editor.org/rfc/rfc9162) | 開いていない。履歴を公開して、誰でも確かめられるようにする考え方の元として、名前を挙げる |
| 24 | W3C "Web Authentication" (パスキー). [https://www.w3.org/TR/webauthn-3/](https://www.w3.org/TR/webauthn-3/) | 開いていない。「パスキーは、顧客が本人であることを店に示すもので、店が配った画面が正しいことは示さない」は、文書を起こした側の理解で、仕様に当たって確かめていない |

## 4. 探して、見つからなかったもの

- ふつうの閲覧者の端末が、P2P で投票して、配られた画面の改ざんを見つける仕組み。検索と、別の AI のアシスタントの調べで、見つからなかった。無いことの証明ではない。
- 1 つの店の顧客の端末の気づきを、店の対応 (見直して、受付を止める) につなぐ仕組み。まだ、探していない。

## 5. 調べていないこと

- 見守りが、攻撃を起きる前に抑えるという効果の裏付け (町会の見回りについての研究を含む)。
- 上の表で「書誌」「要約」と書いた文献の本文。
