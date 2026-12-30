# 索引

索引だけを置く。状態・数値・手順は書かない。

| 話題 | 答えられる問い | 本文 | 最終確認日 |
|---|---|---|---|
| 入口 | このプロジェクトは何か・何が弱いか・どの順に読むか・ライセンスは何か | [README.md](../../README.md)・[LICENSE](../../LICENSE) | 2026-12-29 |
| 進み具合と未決事項 | 今どこまで進んだか・何が決まっていないか | [PROGRESS.md](../../PROGRESS.md) | 2026-12-29 |
| 見通し (ロードマップ) | これから何を、どの順で進めるか・何が決まっていないか | [ROADMAP.md](../../ROADMAP.md) | 2026-12-29 |
| 英語版 | 英語で読める文書はどれか・どれが元か | [README.en.md](../../README.en.md)・[ROADMAP.en.md](../../ROADMAP.en.md)・[en/README.md](../en/README.md) | 2026-12-29 |
| 決まり | 何をしてよく、何をしてはいけないか | [CLAUDE.md](../../CLAUDE.md) | 2026-12-29 |
| 設計の骨組み | 全体がどう組み合わさるか・どの鍵で何を守るか・何を守らないか・何を決めていないか・何が仮決めで、何を確かめていないか・見守り (フェイズ 2) がどう動くか | [spec/design-skeleton.md](../spec/design-skeleton.md) | 2026-12-29 |
| 見本 (注文 1 件の流れ・鍵を捨てる流れ・見守り) | 何が動くか・どう動かすか・鍵をいつ捨てられるか・見守りの鎖と画面に入れる検査がどう動くか・何を確かめ、何を確かめていないか・細部で仮に選んだことは何か | [sample/README.md](../../sample/README.md) | 2026-12-29 |
| 目的の決定 | なぜ「設計の手本を公開する」を選んだか | [decisions/ADR-001-purpose-public-design-reference.md](../decisions/ADR-001-purpose-public-design-reference.md) | 2026-12-27 |
| 4 区分の決定 | なぜ「誰が読めるか」で分け、EC を例にするか | [decisions/ADR-002-four-reader-classes.md](../decisions/ADR-002-four-reader-classes.md) | 2026-12-27 |
| 鍵とログインの決定 | なぜ鍵を復元せず、パスワードを使わないか | [decisions/ADR-003-no-key-recovery-passwordless.md](../decisions/ADR-003-no-key-recovery-passwordless.md) | 2026-12-27 |
| 前の名前の決定 | なぜ sealed-checkout にしたか (2026-12-27 に kagiyaku に変えた) | [decisions/ADR-004-name-sealed-checkout.md](../decisions/ADR-004-name-sealed-checkout.md) | 2026-12-27 |
| 内側の守りの決定 | なぜ内側でも封をしたまま保管し、開封係が 1 件ずつ開くか (届け先を捨てる日数は、次の行の決定で置き換えた) | [decisions/ADR-005-inner-sealed-store-and-opener.md](../decisions/ADR-005-inner-sealed-store-and-opener.md) | 2026-12-27 |
| 配送の鍵の寿命と長期の控えの決定 | なぜ届け先を捨てる日数を店が決め、長期の控えを切り替え式にするか | [decisions/ADR-006-shipping-key-lifetime-and-archive.md](../decisions/ADR-006-shipping-key-lifetime-and-archive.md) | 2026-12-27 |
| 一斉のメールの決定 | なぜ販促を同意した人の分だけにし、大事なお知らせを 2 人の承認で送るか | [decisions/ADR-007-bulk-mail-consent-key.md](../decisions/ADR-007-bulk-mail-consent-key.md) | 2026-12-27 |
| 差し替え・照合値・決済の鍵の決定 | 届け先の差し替え・照合値の漏れ・決済会社の鍵に、どう手当てし何を受け入れたか | [decisions/ADR-008-envelope-swap-match-leak-payment-key.md](../decisions/ADR-008-envelope-swap-match-leak-payment-key.md) | 2026-12-27 |
| 重さ「中」の 7 件の決定 | 本人へ戻す道・メールの本文・記録の保存・回復後の制限・端末を足すとき・会員登録をしない人を、どう決めたか | [decisions/ADR-009-medium-gaps-from-review.md](../decisions/ADR-009-medium-gaps-from-review.md) | 2026-12-27 |
| 骨組みで見つかった 5 件の決定 | 配送の鍵の月・件数の上限の分け方・署名できない会員・会員登録をしない人のアドレス・販促の封を、どう決めたか | [decisions/ADR-010-fixes-from-skeleton.md](../decisions/ADR-010-fixes-from-skeleton.md) | 2026-12-27 |
| 骨組みへの OK | 骨組みのどこまでに OK が出たか・案だったどの項目が決定になったか・何が含まれないか | [decisions/ADR-011-skeleton-approved.md](../decisions/ADR-011-skeleton-approved.md) | 2026-12-27 |
| 届け先の住所の保存の義務の仮決め | 何を仮に置いたか・根拠はどこまでか・外れたらどうするか | [decisions/ADR-012-provisional-no-retention-duty-for-address.md](../decisions/ADR-012-provisional-no-retention-duty-for-address.md) | 2026-12-27 |
| 見本の言語・封の方式・置き場の決定 | なぜ Go と HPKE か・外の部品をどう扱うか・見本のコードをどこに置くか・何が含まれないか | [decisions/ADR-013-sample-go-hpke.md](../decisions/ADR-013-sample-go-hpke.md) | 2026-12-27 |
| 手本の主張の軸の決定 | 侵入を防ぎきることより何を目指すか・攻撃する側の狙いがどこへ移ると見たか・今の設計でどこまで言えるか | [decisions/ADR-014-claim-less-loot-notice-early.md](../decisions/ADR-014-claim-less-loot-notice-early.md) | 2026-12-29 |
| 見本の第 2 段の決定 | 第 2 段で何を示すか・なぜ注文用と発送用の鍵を分けるか・鍵を捨てる日数をいつから数えるか | [decisions/ADR-015-sample-key-lifecycle.md](../decisions/ADR-015-sample-key-lifecycle.md) | 2026-12-27 |
| 集計の道・開ける対象の縛り・鍵を置く所の決定 | D で足りない集計をどうするか・開封を何で縛るか・上限の数字をどう決めるか・鍵を置く所に何を求めるか | [decisions/ADR-016-aggregate-path-open-scope-key-holder.md](../decisions/ADR-016-aggregate-path-open-scope-key-holder.md) | 2026-12-27 |
| 不正の検知の決定 | 読めない値の比べで何ができて何ができないか・似た値をどこまで拾うか・印が付いた注文を誰が見るか | [decisions/ADR-017-fraud-check-normalized-match-review-role.md](../decisions/ADR-017-fraud-check-normalized-match-review-role.md) | 2026-12-27 |
| 定期購入・2 人の鍵・長期の控えの作り方の決定 | 定期購入の届け先をどう持つか・2 人がそろわないと開かない封をどう作るか・1 人で営む店はどうするか・長期の控えの封を誰がいつ作るか | [decisions/ADR-018-subscription-key-double-seal-archive-at-shipping.md](../decisions/ADR-018-subscription-key-double-seal-archive-at-shipping.md) | 2026-12-27 |
| フェイズ 1 とバージョン 1 の決定 | どこで完成とするか・バージョン 1 の条件は何か・何をフェイズ 2 に回すか・いつ公開するか | [decisions/ADR-019-phase1-version1-definition.md](../decisions/ADR-019-phase1-version1-definition.md) | 2026-12-29 |
| 小さな未決の決定 | 届け先の知らせに何を載せるか・IP アドレスの記録と端末の台数と問い合わせの鍵の値を誰が決めるか・外から起こる開封の上限を使い切られたらどうなるか・本人が開封の記録を見られるか・同意の記録をどこに置くか | [decisions/ADR-020-close-small-open-items.md](../decisions/ADR-020-close-small-open-items.md) | 2026-12-27 |
| ライセンスの決定 | 文書とコードをそれぞれ何のライセンスで公開するか・著作権の表示をどう書くか・何を確かめていないか | [decisions/ADR-021-license-ccby-mit.md](../decisions/ADR-021-license-ccby-mit.md) | 2026-12-27 |
| 名前を kagiyaku にする決定 | なぜ名前を変えたか・どの候補と比べたか・何を確かめていないか | [decisions/ADR-022-name-kagiyaku.md](../decisions/ADR-022-name-kagiyaku.md) | 2026-12-27 |
| 2026-12-27 の点検への手当ての決定 | 封をいつ開くか・どの係がどの封を開くか・請求の封を誰が作るか・まとめて開く作業は何か・何を受け入れたか | [decisions/ADR-023-fixes-from-review-20261227.md](../decisions/ADR-023-fixes-from-review-20261227.md) | 2026-12-27 |
| 2 回目の点検の扱いの決定 | ADR-023 で変えた形を残すか・どの食い違いを文言で解いたか・何を決めていないか・条件 2 と条件 4 をどう読むか | [decisions/ADR-024-second-review-keep-shape-write-undecided.md](../decisions/ADR-024-second-review-keep-shape-write-undecided.md) | 2026-12-27 |
| 見守りの考え方と、守るものの決定 (フェイズ 2) | なぜ利用者の端末を見張りにするか・何を守り、最小と最大でどこまで失うか・何を確かめていないか・フェイズ 2 の線は決まっているか | [decisions/ADR-025-watch-by-users-what-it-protects.md](../decisions/ADR-025-watch-by-users-what-it-protects.md) | 2026-12-29 |
| 見守りの仕組みの決定 (フェイズ 2) | 検査を誰の端末でどう行うか・一覧に誰が署名するか・店の登録簿とは何か・知らせをどこへ送るか・誰が受付を止めるか・手本では何を決めないか | [decisions/ADR-026-watch-mechanism.md](../decisions/ADR-026-watch-mechanism.md) | 2026-12-29 |
| 見守りの細部の決定 (フェイズ 2) | 受付をどこで止め、誰が再開を決めるか・知らせに何を載せるか・見張りの同意をどう取るか・どの値を店が決めるか・手本では何を決めないか | [decisions/ADR-028-watch-details-sorted.md](../decisions/ADR-028-watch-details-sorted.md) | 2026-12-29 |
| フェイズ 2 とバージョン 2 の決定 | フェイズ 2 をどこで完成とするか・バージョン 2 の条件は何か・見本に何を入れるか・何をフェイズ 3 に回すか | [decisions/ADR-027-phase2-version2-definition.md](../decisions/ADR-027-phase2-version2-definition.md) | 2026-12-29 |
| フェイズ 2 で参考にした文献とサイト | どの文献とサイトを、どこまで読んで、何に使ったか・何が見つからなかったか | [research/references-phase2.md](../research/references-phase2.md) | 2026-12-29 |
| 町会の見守りの議論の記録 (2026-12-29) | 議論で何が出て、どれが決まった方向で、どれが案のままか・設計に入れなかった考えは何か | [research/ideas/20261229-町会の見守り.md](../research/ideas/20261229-町会の見守り.md) | 2026-12-29 |
| 先行のプロジェクトの知見 | 同じ考え方で作ったとき、何がうまくいき何に苦労したか | [research/lessons-from-prior-project.md](../research/lessons-from-prior-project.md) | 2026-12-27 |
| データの仕分け | どのデータを誰が読めるようにするか・注文がどう流れるか・どこが弱いか | [research/data-classification-ec.md](../research/data-classification-ec.md) | 2026-12-27 |
| ログインと登録し直し | どうログインするか・鍵や端末をなくしたらどうなるか・どこが弱いか | [research/login-and-recovery.md](../research/login-and-recovery.md) | 2026-12-27 |
| 会社の内側の守り | 内側で誰がどう封を開くか・保存の義務と届け先の関係はどこまで分かったか・どこが弱いか | [research/inner-defense.md](../research/inner-defense.md) | 2026-12-27 |
| 鍵を置く所の調べ | 鍵の管理サービスと専用の装置が見本の封の方式を扱えるか・回数の制限を製品に任せられるか・秘密鍵を置く所の 3 段の例は何か・何を確かめていないか | [research/key-holder-survey.md](../research/key-holder-survey.md) | 2026-12-27 |
| 攻撃する側の目での点検 | 文書どうしがどこで食い違うか・どんな攻撃の道が書かれていないか | [research/review-attacker-view-20261225.md](../research/review-attacker-view-20261225.md) | 2026-12-25 |
| 文書の通しの点検 (2026-12-27) | 公開の前の点検で何が見つかり、どう手当てしたか・何を見ていないか | [research/review-attacker-view-20261227.md](../research/review-attacker-view-20261227.md) | 2026-12-27 |
| ADR-023 で変えた所の点検 (2026-12-27 の 2 回目) | 出荷のときに開く形と、請求の封を開封係が作る形に、何が見つかり、どう扱ったか | [research/review-attacker-view-20261227-2.md](../research/review-attacker-view-20261227-2.md) | 2026-12-27 |
| 見守りの点検: 攻撃する側の目 (2026-12-29) | 見守りの設計と見本に、どんな攻撃の道が見つかったか・どれが推測か・どう扱ったか | [research/review-attacker-view-20261229.md](../research/review-attacker-view-20261229.md) | 2026-12-29 |
| 文書の通しの点検 (2026-12-29) | 見守りを足した後の文書に、どんな食い違いと言いすぎが見つかり、どう扱ったか・何を見ていないか | [research/review-full-20261229.md](../research/review-full-20261229.md) | 2026-12-29 |
| 見守りの点検の 2 回目と、英語版の突き合わせ (2026-12-29) | 1 回目の直しの後に何が見つかり、どう扱ったか・英語版は日本語とどこが違っていたか・何を直していないか | [research/review-round2-20261229.md](../research/review-round2-20261229.md) | 2026-12-29 |
| 見守りの点検の 4 回目・5 回目と、最後のレビューと点検 (2026-12-30) | 3 回目の後に変えた所から何が見つかり、どう扱ったか・何を直していないか・この後に何が要るか | [research/review-round4-20261230.md](../research/review-round4-20261230.md) | 2026-12-30 |
| 見本が受けたレビューと監査の経緯 | 見本のコードが、何回・どんなレビューを受け、何を指摘され、どう直したか | [research/sample-review-history.md](../research/sample-review-history.md) | 2026-12-27 |
| 文書の通しの点検 (2026-12-27 の仕上げ) | 公開の前に文書を通しで点検して、何が見つかり、どう扱ったか・何を見ていないか | [research/review-full-20261227.md](../research/review-full-20261227.md) | 2026-12-27 |
| Windows での確認の結果の置き場 | 見本を Windows で動かして見た結果をどこにどう置くか・何を書くか | [research/verification/README.md](../research/verification/README.md) | 2026-12-26 |
| 画面の確認 (2026-12-26) | 見本の画面を Windows のブラウザで動かして何を見たか・何を確かめられなかったか | [research/verification/20261226-画面の確認.md](../research/verification/20261226-画面の確認.md) | 2026-12-26 |
| 画面の知らせと第 2 段の確認 (2026-12-27) | プログラムを読み込めないときの知らせが出るか・第 2 段を足した後の注文と発送と鍵を捨てる命令を動かして何を見たか・何を確かめられなかったか | [research/verification/20261227-画面の知らせと第2段の確認.md](../research/verification/20261227-画面の知らせと第2段の確認.md) | 2026-12-27 |
| 名前の付け替えと仕上げの直しの後の画面の確認 (2026-12-27) | 名前を付け替えて直した後の画面で、注文・使えない文字の知らせ・読み込めないときの知らせ・送れなかったときの文言がどう見えたか・何に気づき、何を確かめられなかったか | [research/verification/20261227-改名と仕上げの直しの後の画面の確認.md](../research/verification/20261227-改名と仕上げの直しの後の画面の確認.md) | 2026-12-27 |
| 送れなかったときの文言の確認 (2026-12-27) | 注文を送る前と後のどこで失敗したかで、画面の文がどう変わるか・サーバーに届いた後で応答だけが落ちた場合にどう見えたか・何を確かめられなかったか | [research/verification/20261227-送れなかったときの文言の確認.md](../research/verification/20261227-送れなかったときの文言の確認.md) | 2026-12-27 |
| 画面に入れる検査の確認 (2026-12-29) | 見本の第 3 段の後半 (画面に入れる検査) を、拡張の無い Firefox で動かして何を見たか・確認で見つかった誤りと直し・見逃す形・何を確かめられなかったか | [research/verification/20261229-画面に入れる検査の確認.md](../research/verification/20261229-画面に入れる検査の確認.md) | 2026-12-29 |
| 見守りの通しの確認 (2026-12-29) | 見本の第 3 段 (見守り) を Firefox に拡張を入れて動かして何を見たか・確認で見つかった誤りと直し・残った弱み・何を確かめられなかったか | [research/verification/20261229-見守りの通しの確認.md](../research/verification/20261229-見守りの通しの確認.md) | 2026-12-29 |
| 見守りの直しの確認 (2026-12-30。13〜18 回目) | 点検の後に入れた直し (知らせの道・再開の直後の見回り・取りに行く上限・同意の画面の文) を Firefox で動かして何を見たか・手順の外で何が見つかったか・何を見ていないか | [research/verification/20261230-見守りの直しの確認.md](../research/verification/20261230-見守りの直しの確認.md) | 2026-12-30 |
| 思いつきのメモの置き場 | 思いついたことのメモをどこにどう置くか・決定とどう違うか | [research/ideas/README.md](../research/ideas/README.md) | 2026-12-26 |
| 名前の調査 | これまでの名前と候補がほかで使われていないか・どこまで調べたか・何を調べていないか | [research/name-check.md](../research/name-check.md) | 2026-12-27 |
| 最初の議論の論点 | EC に持ち込むと何が難しいか・どこから移すか | [research/first-discussion-20261225.md](../research/first-discussion-20261225.md) | 2026-12-25 |
