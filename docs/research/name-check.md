# 名前の調査 (2026-12-25・2026-12-27)

**今の名前は kagiyaku (鍵役)。2026-12-27 に決めた ([ADR-022](../decisions/ADR-022-name-kagiyaku.md))。調べた結果は §「2026-12-27 の調べ」。**
以下の始めの部分は、最初の名前 sealed-shelf について 2026-12-25 に調べた記録である。

## 結論

- この調査の後、名前は sealed-checkout に決まった ([ADR-004](../decisions/ADR-004-name-sealed-checkout.md))。以下の「結論」と表は前の名前についてのもの。
- **ソフトウェアの分野では、同じ名前は見つからなかった。**
- **別の分野に同じ名前の店がある。** sealedshelf.com は「Sealed Shelf」という、ポケモンカードの未開封品を売る通販の店である
  (ドメインの登録は 2026-08-20)。分野は違うが、このプロジェクトも EC を扱うため、検索では混ざる。
- 法律上使えるかどうかの判断ではない。商標のデータベースは直接調べていない。

## 調べた場所

| 場所 | sealed-shelf | sealedshelf |
|---|---|---|
| npm・PyPI・crates.io・RubyGems | 無し | 無し |
| GitHub の利用者・組織の名前 | 無し | 無し |
| GitHub のリポジトリの名前と説明の検索 | 15 件。上位 10 件を見て、同じ名前は無し | 0 件 |
| Docker Hub | 無し | 無し |
| .com | 登録無し | **登録あり (上の店)** |
| .dev・.app | 登録無し | 登録無し |
| .io | DNS の登録が見つからない (未登録とは断定できない) | 同じ |
| Web 検索 (英語、2 回) | 同じ名前の製品・会社は出なかった (上の店も出なかった) | 同じ |

## 新しい名前 sealed-checkout

- npm・PyPI・GitHub の利用者名・.com (ハイフンの有無とも) は、どれも登録が無かった。
- GitHub のリポジトリの名前の検索では 1 件。名前の一部に含むもので、同名ではない。
- crates.io・RubyGems・Docker Hub・Web 検索は、この名前では調べていない。

## 調べていないこと

- 商標 (J-PlatPat・USPTO など) の直接の検索
- アプリストアの直接の検索、日本語の表記での検索

## 2026-12-27 の調べ

公開の前に、名前を調べ直した。どれも 2026-12-27 の時点で、下の表の場所だけを見た。**法律上使えるかどうかの判断ではない。**
**商標のデータベース (J-PlatPat・米国特許商標庁・EUIPO・WIPO) は、直接は引けていない** (ブラウザで操作する形で、検索の結果を取れなかった)。

### sealed-checkout

- **`sealedcheckout.com` に、同じ名前のサービスの予告のサイトがある。** 題は「Sealed Checkout: buyer protection for crypto payments」。
  暗号資産での支払いを数日預かる仕組みを、EC の店に向けて示している。始まる前で、運営者の名前は出ていない。
  ドメインの登録は 2026-12-25 23:51 (UTC)。2026-12-25 にこの名前を決めたときの調べでは、未登録だった。
- npm・PyPI・crates.io・RubyGems・Docker Hub (ハイフンあり・なし・下線) は、登録なし。
- Web 検索では、「Sealed Checkout」という商標の記録は出なかった。出たのは、別の商標 (SEALED・CHECKOUT 51 など)。

### 候補

| 候補 | npm・PyPI・crates.io | `.com` | そのほか |
|---|---|---|---|
| envelope・unopened・opaque・enveloped・wrapped・veiled・blind・waxseal・fuin に `-checkout` を付けた形 | どれも登録なし | どれも登録なし | Web 検索はしていない |
| kagi・kura | 登録あり | 登録あり | |
| jou | npm・PyPI に登録あり | 登録あり | |
| fubako | 登録なし | 登録あり | |
| kuramori・kagimori・joumae・kannuki・azukari・okura | 登録なし | 登録あり | kuramori は `.dev` も使われている |
| fuujime・tojime | 登録なし | 登録なし | |
| fumibako・furoshiki・fuin | どれかに登録あり | 登録あり | |
| kagiban | 登録なし (RubyGems・Docker Hub も) | 登録あり (`.net` も) | GitHub の利用者の名前が使われている。名前に含むリポジトリが 1 件 |
| kurayaku | 登録なし (RubyGems・Docker Hub も) | 登録あり | GitHub の利用者・リポジトリは無し |
| **kagiyaku** | **登録なし** (RubyGems・Docker Hub も) | **登録なし** (`.net`・`.org` も) | GitHub の利用者・リポジトリは無し。`.dev`・`.io`・`.app`・`.jp` は DNS に無し |

- Web 検索 (kagiyaku・鍵役): 同じ名前の製品・サービス・商標は出なかった。
- Web 検索 (kagiban・鍵番): 同じ名前の製品は出なかった。日本語では、鍵番号の話が先に出る。
- Web 検索 (kurayaku・蔵役): 同じ名前の製品は出なかった。蔵の字を使う業務のソフトウェアは出た。

### 調べていないこと

- 商標のデータベースの直接の検索。
- アプリストア。
- 「鍵役」が歴史上の役職の名前として使われていたか。
- 登録ありとした場所の、中身 (どんな製品か)。見たのは `sealedcheckout.com` だけ。
