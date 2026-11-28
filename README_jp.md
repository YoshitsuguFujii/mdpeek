# mdpeek

[English](README.md)

`mdpeek <file.md>` は Markdown を静的 HTML に変換し、Google Chrome の新しいタブで開く macOS 向け CLI です。実行のたびに別の HTML を保存するため、前のタブと表示内容を残したまま見比べられます。HTTP サーバーや常駐プロセスは使いません。

Markdown の変換には [goldmark](https://github.com/yuin/goldmark) の GitHub Flavored Markdown 拡張を使います。日本語、表、タスクリスト、コードブロック、リンク、画像に対応します。

## インストール

Go 1.23 以上と、`/Applications/Google Chrome.app` にインストールされた Chrome が必要です。別の macOS でも、リポジトリを clone せずに導入できます。

```sh
go install github.com/YoshitsuguFujii/mdpeek@latest
mdpeek ./notes/design.md
```

`mdpeek: command not found` と表示されたら、Go のインストール先を `PATH` に追加してください。`GOBIN` を設定していない場合、通常は次の場所です。

```sh
export PATH="$(go env GOPATH)/bin:$PATH"
```

`GOBIN` を設定している場合は、そのディレクトリを `PATH` に追加します。`go env GOBIN` で確認できます。

新しい公開版へ更新するときも、同じ `go install github.com/YoshitsuguFujii/mdpeek@latest` を実行します。タグより後の `main` を明示的に使いたい場合は `@main` を指定できます。バージョンを固定したい場合は、公開済みのタグまたはコミットを `@<version>` に指定してください。

ソースからインストール・ビルドする場合は、リポジトリのルートで実行します。

```sh
go install .
go build -o mdpeek .
```

## 使い方

```sh
mdpeek README.md
mdpeek ./docs/仕様.md
mdpeek /absolute/path/to/notes.markdown
mdpeek --title "レビュー資料" ./notes/design.md
```

引数には UTF-8 の `.md` または `.markdown` ファイルを1つ指定します。コマンドは生成した HTML のパスを表示して終了します。Markdownを編集して再実行すると、**毎回新しいタブ**と HTML が作られます。前のタブを再読み込みしても、当時の Markdown 本文が残ります。

`--title` をファイルの前に指定すると、ブラウザのタブに表示する HTML のタイトルを変更できます。省略した場合はファイル名を使います。プレビュー上部には常に元のファイル名を表示します。

Chromeが未起動、またはウィンドウがない場合は、背景でChromeを開きます。起動済みなら新しいタブを追加します。初回は macOS が Chrome の操作許可を求める場合があります。

プレビューには元ファイル名とパスを表示します。相対リンクと画像は Markdown ファイルの場所を基準に解決し、ページ内リンクはプレビュー内で移動します。長いページを下へスクロールすると、右下に先頭へ戻る「↑」が現れます。

## 保存先と表示履歴

生成した HTML は `~/.cache/mdpeek/preview-*.html` に残ります。保存先は `MDPEEK_OUTPUT_DIR` で変更できます。

```sh
MDPEEK_OUTPUT_DIR=/tmp/mdpeek-previews mdpeek ./notes/design.md
```

過去の HTML は自動削除しません。不要なファイルは手動で整理してください。削除した HTML を開いているタブは、その後再読み込みすると表示できなくなります。画像は元ファイルを参照するため、元画像を変更・削除すると過去のタブでも表示が変わります。HTMLにはMarkdown本文が含まれるので、保存先の共有やバックアップにも注意してください。

CSSと、先頭へ戻るボタンに必要な短いスクリプトはHTML内に含めています。変換時に外部CDNを呼ばず、プレビュー用サーバーも起動しません。

## mermaid の図

` ```mermaid ` のコードブロックを、プレビュー上で図（SVG）として描画します。`~~~mermaid` や ` ```Mermaid `、リスト・引用の中のブロックも図になります。mermaid のブロックが無い文書の HTML は、これまでと変わりません。

- OS がダークモードのときは、図もダークの配色で描画します（表示中に切り替えた場合は、開き直すと反映されます）。
- 横長の図は縮小せず、図のブロックの中で横にスクロールします。
- 構文が誤っているブロックは、そのブロックだけに元のソースと失敗の理由を表示します。他の図と本文は表示されます。
- 描画は HTML に同梱した mermaid で行い、外部へは通信しません。CSP は緩めず、図のソースに書いた HTML や `%%{init}%%` の設定でスクリプトが動くことはありません。

同梱しているのは `@mermaid-js/tiny@12.3.0`（mermaid 12.3.0 の小型版）で、`assets/mermaid.min.js` に配布物をそのまま置いています。版・取得元・整合性値・SHA-256 は `assets/MERMAID_VERSION` に記録しています。

### 対応しない図と機能

同梱の小型版は、次の図と機能に対応しません。書いた場合は、そのブロックだけがエラー表示になります。

- マインドマップ（`mindmap`）
- アーキテクチャ図（`architecture-beta`）
- ELK レイアウト
- 数式の描画
- アイコンパックなど、外部からの取得が必要なもの（CSP で外部通信を禁止しているため）

### ファイルの大きさ

mermaid のブロックがある文書のプレビューには、mermaid 本体とライセンス表記を埋め込むため、HTML 1 つが約 3MB（本体 約 2.9MB と、0.1MB 未満の表記）になります。プレビューの HTML は自動では削除されないので、図を含む文書を開くたびに `~/.cache/mdpeek`（または `MDPEEK_OUTPUT_DIR`）に約 3MB ずつ残ります。図を含まない文書の大きさは変わりません。

### ライセンス

mermaid と、それに同梱されているパッケージのライセンス表記は次の場所にあります。

- `assets/mermaid.LICENSE`: mermaid 本体のライセンス（MIT）
- `assets/mermaid.NOTICE.txt`: 同梱されている全パッケージの名前・版・ライセンス全文。DOMPurify は `(MPL-2.0 OR Apache-2.0)` のうち Apache-2.0 を選んでいます
- `assets/mermaid.bundled.txt`: 同梱されているパッケージの一覧（`名前@版`）

`mermaid.NOTICE.txt` はバイナリにも埋め込み、図を含むプレビューの HTML には、スクリプトの先頭のコメントとして含めます。ビルドしたバイナリだけを第三者へ再配布するときは、`assets/` のライセンス表記を添えてください。

### 更新と脆弱性の確認（保守者向け）

更新と確認のスクリプトは、保守者の PC で Node と npm を使って動かします。mdpeek を使うだけなら Node は不要です。

同梱の mermaid の版を更新するときは、次の順に進めます。

1. `node scripts/update-mermaid.mjs update <版>` を実行する（例: `update 12.3.0`）。取得物の整合性の照合、ライセンスの許可リストの検査、`npm audit` のどれかが失敗すると、`assets/` を変えずに止まります
2. GitHub Advisory で新しい版の公開済みの脆弱性を確かめ、`assets/mermaid.NOTICE.txt` の差分を目で確かめる
3. `go test ./...` とブラウザテストを実行する
4. `assets/` をコミットする

同梱している版の脆弱性は、`node scripts/update-mermaid.mjs audit` でいつでも確かめられます。同梱の全パッケージに対して `npm audit` を実行し、脆弱性があればパッケージと修正版を表示して、0 以外の終了コードで終わります。CI が無いので、手で実行してください。

## 安全性と制限

- HTML は一時ファイルへ書き終えてから公開し、同時実行はロックで順序を決めます。入力エラー時に途中までのHTMLを公開しません。
- Markdown中の生HTMLと危険なURLは goldmark の既定設定で無効です。ファイル名と元パスは HTML エスケープし、プレビューには Content Security Policy を設定します。
- 入力ファイルと参照先のローカル画像・リンクは、そのPCに存在する必要があります。Markdown本文はスナップショットとして残りますが、画像そのものは複製しません。
- Chromeのインストール先を `/Applications/Google Chrome.app` として扱います。Linux・Windows のブラウザ起動には対応していません。
- Chromeを開けなかった場合も、エラーメッセージに保存済みHTMLのパスを示します。

## 開発時の確認

```sh
go test ./...
go vet ./...
go build -o mdpeek .
```

mermaid の図を実際の Chrome で確かめるブラウザテストは、本体とは別の Go モジュール（Go 1.25 以上が必要）にあり、明示したときだけ実行します。

```sh
cd browsertest && go test ./...
```

Chrome は `/Applications/Google Chrome.app` のものを使います。別の場所にある場合は `MDPEEK_TEST_CHROME` に実行ファイルのパスを指定します。Chrome が見つからないときは、理由を示してテストを skip します（`go test -v` で表示されます）。
