# fontden 仕様

## 目的

デザインのお試しでフォントを気軽に入れたり消したりするためのツール。
パッケージ管理（xbps）の外で入れたフォントについて、出どころ・ライセンス・ファイルを必ず記録し、まとめて消せるようにする。

- 使い続けるフォントは、ユーザーが手動で xbps の template にする（promote 機能は作らない）。
- 更新機能は作らない。

## コマンド

```
fontden add <URL|path> --name <id> [--license <SPDX式>] [--license-file <path>]... [--include <glob>]... [--exclude <glob>]...
fontden edit <id> [--license <SPDX式>] [--license-file <path>]...
fontden list
fontden remove <id>
fontden preview [<id>... | <URL|path>]
fontden orphans
```

- `--name` は必須。`[a-z0-9-]+` に制限する。既存の ID と重複したら拒否する。
- add が受け付けるもの：URL、ローカルのファイル（zip を含む）、ローカルのディレクトリ。zip / ディレクトリ 1 つで 1 エントリ。zip 以外のアーカイブ形式は扱わない。
- 取り出すフォント形式：ttf / otf / ttc / otc / woff / woff2。
- remove は、展開したフォント・保管した元ファイル・ライセンスファイル・マニフェストのエントリをまとめて消す。
- orphans は一覧を出すだけ（削除しない）。fontconfig が見るフォントのうち、マニフェストにも xbps パッケージにも載っていないファイルを出す。
  - xbps の所有判定は `xbps-query -o` を 1 ファイルずつ呼ぶと非常に遅い（約 580 ファイルで 2 分以上）ので、`/var/db/xbps/.*-files.plist` をまとめて読む。
- add / remove / edit のあとは `fc-cache` を実行する。

## 配置（XDG）

```
$XDG_DATA_HOME/fontden/manifest.json                  # マニフェスト（JSON）
$XDG_DATA_HOME/fontden/sources/<id>/<元のファイル名>   # 元の zip・ファイル（URL・ローカルどちらも保管する）
$XDG_DATA_HOME/fontden/licenses/<id>/...              # ライセンス本文（ファイルのまま。変換しない）
$XDG_DATA_HOME/fonts/fontden/<id>/                    # 展開したフォント
$XDG_CACHE_HOME/fontden/                              # preview で落としたファイルのキャッシュ（URL のハッシュをキーにする）
```

- マニフェストは state ではなく data に置く（唯一の情報源だから）。書き込みは一時ファイルに書いて rename し、アトミックにする。
- preview で URL から落としたものはキャッシュし、同じ URL の add ではそこから `sources/` へ移して使う。キャッシュを消すコマンドは用意しない。
- ライセンス本文は Shift_JIS や PDF のこともあるので、文字コード変換などはしない。

## マニフェスト

```json
{
  "version": 1,
  "entries": {
    "udev-gothic": {
      "source": { "type": "url", "location": "https://...", "sha256": "..." },
      "original": "sources/udev-gothic/UDEVGothic_NF_v2.1.0.zip",
      "license": { "id": "OFL-1.1", "files": ["licenses/udev-gothic/LICENSE"] },
      "added_at": "2026-12-14T12:00:00+09:00",
      "files": ["UDEVGothicNF-Regular.ttf"]
    }
  }
}
```

- ライセンス ID は原則 SPDX ID。独自ライセンスは SPDX の慣例どおり `LicenseRef-<名前>` で書く。
- 本文はマニフェストに埋め込まず、ファイルとして保管してパスで参照する。
- add と edit で `--license` / `--license-file` により設定・変更できる。

## 重複の扱い

- **既存フォントとの重複**：`fc-query` で取った（ファミリー名, スタイル）の組を、`fc-list` にある全フォント（xbps 由来を含む）と比べる。重複したら add を止める（上書きオプションはない）。
- **同じ zip 内での重複**（同じフォントの ttf と woff2 が両方入っている、など）：既定では otf > ttf > woff2 > woff の優先順で 1 つだけ選ぶ。
  - 可変フォントと静的フォントは別のものとして扱う。
  - 自動選択をしたときは、何を選んで何を外したかを add のログに出す。
  - `--include` / `--exclude`（glob）で選択を上書きできる。

## preview

- Electron は使わない。Go 本体が `127.0.0.1` の空いているポートで HTTP サーバーを立て、`xdg-open` でブラウザを開く。
- HTML/JS/CSS は `go:embed` でバイナリに埋め込む。
- フォントは HTTP で配信し、ページ側で `@font-face` / `FontFace` API で読み込む。
- インストール済みのエントリだけでなく、add する前の URL・パスもプレビューできる（入れる前に試す、が主な使い方）。
- 自由に文字を入力でき、複数のフォントを並べて比べられる。OpenType の機能や可変フォントの軸を触れるようにする。

## 実装で決めたこと

仕様で決まっていなかった点について、実装時に次のように決めた。

### 全般

- Go モジュールは `github.com/pithos-day/fontden`。実行時の依存は標準ライブラリと `golang.org/x/text`（zip のファイル名の Shift_JIS を読むため）だけにする。テストでは `golang.org/x/image` の Go フォントを使う。
- サブコマンドのフラグは、位置引数の前後どちらに書いてもよい（`add <URL> --name x` の順で書ける）。
- `XDG_DATA_HOME` / `XDG_CACHE_HOME` が未設定なら、XDG の既定値（`~/.local/share` / `~/.cache`）を使う。
- マニフェストの読み書きは `$XDG_DATA_HOME/fontden/.lock` を flock して、同時に動いた fontden 同士で壊さない。
- マニフェストを読むときに、すべての ID が `[a-z0-9-]+` か確かめる（手で書き換えたマニフェストで remove が外のディレクトリを消さないように）。
- `fc-cache` は `$XDG_DATA_HOME/fonts/fontden` だけを対象に呼ぶ（システム全体は再構築しない）。
- `list` / `orphans` は読むだけで、ディレクトリを作らない（`preview` は URL を落とすときだけキャッシュのディレクトリを作る）。
- `edit` はフォントを変えないが、仕様どおり `fc-cache` を呼ぶ。

### add

- 入力の判定：`http://` / `https://` で始まれば URL、それ以外はローカルのパス。ファイルが zip かどうかは拡張子ではなく先頭のマジックバイト（`PK\x03\x04`）で判定する。
- `source.type` は `url` / `file` / `dir` のどれか。`source.location` は URL か、ローカルパスの絶対パス。
- `source.sha256` は URL とファイルのときに元ファイルのハッシュを入れる。ディレクトリのときは空にする。
- ディレクトリを add したときは、ディレクトリをそのまま `sources/<id>/<ディレクトリ名>/` にコピーして保管する。
- URL のファイル名は `Content-Disposition` → 指定した URL のパスの末尾 → リダイレクト後の URL のパスの末尾の順で決める（拡張子のある名前を優先する）。どれも取れなければ `download` にする。
- URL の add も、いったん `$XDG_CACHE_HOME/fontden/` に落としてから `sources/` へコピーし、add が成功したときだけキャッシュを消す。重複などで止まっても、`--include` / `--exclude` を付けてやり直すときに落とし直さない。
- zip の展開では、`..` や絶対パスを含むエントリを拒否する（zip-slip 対策）。UTF-8 フラグのないエントリ名は、UTF-8 として正しくなければ Shift_JIS（CP932）として読む。
- 展開したフォントは `fonts/fontden/<id>/` の直下に平らに置く。ファイル名がぶつかったときだけ、zip 内の相対パスを保って置く。
- 処理は一時ディレクトリで組み立て、検証がすべて通ってから所定の場所へ移し、最後にマニフェストを書く。途中で失敗したら何も残さない。
- フォントが 1 つも残らなかったら add を止める。

### ライセンス

- `--license` を省略すると、ライセンス ID は SPDX の `NOASSERTION` になり、警告を出す。
- SPDX 式の検証は文字種だけ（英数字・`.`・`-`・`+`・`:`・括弧・空白）にとどめ、SPDX ID の一覧とは照合しない。
- `--license-file` を指定しなかったときは、zip / ディレクトリの中から、ライセンスらしいファイルを自動で拾う。対象はファイル名（拡張子を除く、大文字小文字を無視）が次で始まるもの：
  `license`、`licence`、`copying`、`ofl`、`readme`、`notice`、`copyright`、`authors`、`fontlog`
  および日本語の `ライセンス`、`利用規約`、`はじめに`、`お読みください`。
  拾ったファイルは zip 内の相対パス（最上位のフォルダーも含む）を保って `licenses/<id>/` に置き、ログに出す。中身の文字コードは変えない。
- `--license-file` を 1 つ以上指定したときは自動で拾わず、指定したファイルだけを保管する。
- `edit --license-file` は、既存のライセンスファイルをすべて置き換える（追加ではない）。`edit --license` だけならファイルはそのまま。

### 重複の判定

- フォントの（ファミリー名, スタイル）は、fontconfig が返すすべての言語の名前を使い、どれか 1 組でも一致したら重複とみなす（大文字小文字は無視）。
  - fontconfig はファミリー名とスタイルを別々の並びで返す（例: Fira Code Light は family = [Fira Code, Fira Code Light]、style = [Light, Regular]）。すべての組み合わせを作ると（Fira Code, Regular）のような偽の組ができるので、同じ言語の中で同じ順番のものを組にし、同じ言語のスタイルがなければ最初のスタイルと組にする。
- 可変フォントの名前付きインスタンス（`fc-query` が返す、インデックスが 0x10000 以上のパターン）も比較に含める。
- zip 内の重複判定では、ファイルごとに「可変フォントかどうか」と「（ファミリー名, スタイル）の組の集合」をキーにし、キーが同じものを同じフォントとみなす。
- 優先順は otf = otc > ttf = ttc > woff2 > woff とする（ttc / otc はそれぞれ ttf / otf と同じ扱い）。
- 同じ優先度のファイルが重なったら、自動では選ばず、`--include` / `--exclude` で絞るように促すエラーで止める。
- 選んだあとのファイルの間で（ファミリー名, スタイル）が一部だけ重なるとき（TTC とその中身の TTF が両方ある、など）も、同じエラーで止める（`--include` を指定したときも同じ）。可変フォントと静的フォントの間は比べない。
- `--include` / `--exclude` の glob（Go の `path.Match` の書式）は、zip / ディレクトリ内の相対パスと、ファイル名の両方に当てる。どちらかに一致すれば一致とみなす。
  - `--include` を 1 つでも指定したら、一致したフォントだけを対象にし、自動選択は行わない。
  - `--exclude` は自動選択の前に当てる。
- 既存フォントとの重複は、fontden で入れたフォントも含めて比べる。

### orphans

- `.*-files.plist` の `files`・`links`・`conf_files` にあるパスを所有ファイルとみなす。
- fontconfig が返すパスと、そのシンボリックリンクを解決したパスの両方で照合する。
- `fonts/fontden/` の下でも、マニフェストに載っていないファイルは orphans に出す。

### preview

- 引数なしなら、インストール済みの全エントリを出す。
- 引数がマニフェストの ID にあればエントリ、`http(s)://` で始まれば URL、それ以外はローカルのパスとして扱う。ID とパスを混ぜて複数渡してもよい。
- URL から落としたファイルは `$XDG_CACHE_HOME/fontden/<URL の SHA-256>/<元のファイル名>` に置く。
- zip のプレビューは一時ディレクトリに展開し、終了時に消す。
- zip / ディレクトリのプレビューでも、add と同じ規則で同じフォントの重複を除く。自動で選べないとき（同じ形式が重なるとき）は、すべて出す。
- `--no-open` を付けると、ブラウザを開かずに URL だけを表示する。
- サーバーは Ctrl-C で止まるまで動く。Host ヘッダーが `127.0.0.1:<port>` / `localhost:<port>` 以外のリクエストは断る（DNS リバインディング対策）。
- ページは外部のリソースを読まない。文字・サイズ・行の高さ・字間・縦書き・2 列表示・名前での絞り込み・比べるフォントの選択ができ、表示の設定はブラウザの localStorage に残す。
- OpenType の機能と可変フォントの軸は、Go 側でフォントの `GSUB` / `GPOS` / `fvar` テーブルを読んでページに渡す。ttf / otf / ttc / otc / woff に対応し、woff2 は読めないので、よく使う機能の一覧を出すだけにする。
