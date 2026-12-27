# ADR-021 文書は CC BY 4.0、見本のコードは MIT で公開する

- 日付: 2026-12-27
- 状態: 決定 (ユーザー)。案は文書を起こした側が示し、ユーザーが OK した

## 決定

1. 文書 (コードでないもの) は、Creative Commons Attribution 4.0 International (CC BY 4.0) で公開する。
2. 見本のコード (`sample/` の下。`sample/README.md` を除く) は、MIT License で公開する。
3. 著作権の表示は「The kagiyaku authors」とする (始めは「The sealed-checkout authors」。名前を変えたときに直した。[ADR-022](ADR-022-name-kagiyaku.md))。個人の名前は書かない (`CLAUDE.md` の決まり 3)。
4. 置き場: 直下の `LICENSE` (分け方の説明)・`LICENSE-CC-BY-4.0.txt` (全文)・`sample/LICENSE` (MIT の全文)。

## 理由

- 目的は、ほかの開発者が検討に使える手本を公開することである ([ADR-001](ADR-001-purpose-public-design-reference.md))。
  写して使ってもらいやすいように、どちらも制限の少ないものにした。
- 文書とコードでは、よく使われるライセンスが違う。分けておくと、使う側が迷わない。

## 確かめたこと・確かめていないこと

- CC BY 4.0 の全文は、Creative Commons の公式の場所から 2026-12-27 に取得した (`legalcode.txt`)。
- 見本が使う外の部品は、リポジトリに入れていない ([ADR-013](ADR-013-sample-go-hpke.md))。それぞれのライセンスとの相性は、調べていない。
- ライセンスの選び方について、法律の専門家の確認は受けていない。

## 受け入れた弱み

- どちらのライセンスも、無保証である。検討中の設計をそのまま使った人が損をしても、責任を負わない形になる。
  そのぶん、「このまま本番のシステムに使わないこと」を、読む人の目に入る所に書き続ける。
