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
