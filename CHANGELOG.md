# Changelog

このプロジェクトの主な変更を記録する。形式は [Keep a Changelog](https://keepachangelog.com/ja/1.1.0/) に、バージョンは [Semantic Versioning](https://semver.org/lang/ja/) に従う。

## [Unreleased]

## [0.3.0] - 2026-12-16

### Added

- `preview`: ページの右上にライト / ダークテーマの切り替えボタンを置く。選んだテーマは次に開いたときも使い、選ぶまでは OS の設定に従う。

### Fixed

- `preview`: GSUB / GPOS のないフォントを開くと、そのフォントのカードで機能の一覧を組み立てられずにエラーになっていたのを直す。

## [0.2.0] - 2026-12-14

### Changed

- `preview`: ポートを 12354 に固定し、ページで保存した設定を次の起動でも使えるようにする。使われていれば 12355〜12363、空いているポートの順に逃げる。`--port` で指定もできる。

### Fixed

- `add` / `preview`: zip の展開と URL のダウンロードに上限がなく、巨大な zip でディスクを使い切るおそれがあったのを直す。フォント 1 ファイル 256 MiB・ライセンスらしいファイル 1 つ 16 MiB・展開の合計 2 GiB・ファイル数 10,000、ダウンロードは 2 GiB までにする。
- `add` / `preview`: シンボリックリンクのディレクトリを渡すと、中のフォントを見つけられなかったのを直す。
- `add` / `preview`: URL が 200 で HTML やフォントのない zip などを返すと、そのキャッシュが残り、やり直しても同じファイルで失敗し続けたのを直す。使えないファイルはキャッシュから消す。
- `preview`: フォントの一覧を読む前に文字を入力すると、選んだフォントの記録が消えていたのを直す。
- `--` の後ろに位置引数が 2 つ以上あると、2 つ目からをフラグとして読んでいたのを直す。
- `add`: ライセンスファイルを名前の先頭だけでなく途中の語でも見分け、`SIL_Open_Font_License_1.1.txt` や `FontLicense.txt` のようなファイルも拾う。
- `add`: URL から入れた単体のフォントのファイル名を、URL の末尾ではなくフォントの PostScript 名から付ける（Google Fonts の URL のように末尾が意味のない文字列でも読める名前になる）。
- `list` / `orphans`: 未知のフラグを渡したとき、「引数を取りません」ではなく、そのフラグのエラーを出す。

## [0.1.0] - 2026-12-14

最初のリリース。

### Added

- `add`: URL・ローカルのファイル（zip を含む）・ディレクトリからフォント（ttf / otf / ttc / otc / woff / woff2）を入れ、出どころ・SHA-256・ライセンス・ファイルをマニフェストに記録する。
  - 元のファイルを `sources/<id>/` に、ライセンス本文を `licenses/<id>/` に保管する。
  - `fc-list` にあるフォントと（ファミリー名, スタイル）が重なったら止める。
  - 同じ zip の中の同じフォントは otf > ttf > woff2 > woff の順で 1 つ選び、選んだものと外したものをログに出す。`--include` / `--exclude` で選択を変えられる。
  - `--license-file` を省くと、zip 内の LICENSE・OFL・readme などを拾って保管する。
  - zip のファイル名が Shift_JIS でも読む。
- `edit`: ライセンスの SPDX 式とライセンスファイルを変える。
- `list`: 入れたフォントを一覧にする。
- `remove`: フォント・元ファイル・ライセンス・マニフェストの記録をまとめて消す。
- `preview`: `127.0.0.1` で HTTP サーバーを立ててブラウザでフォントを見比べる。入れる前の URL・パスも渡せ、URL はキャッシュして add で使い回す。OpenType の機能と可変フォントの軸を触れる。
- `orphans`: fontconfig が見るフォントのうち、マニフェストにも xbps のパッケージにも載っていないものを一覧にする。`/var/db/xbps/.*-files.plist` をまとめて読む。

[Unreleased]: https://github.com/pithos-day/fontden/compare/v0.3.0...HEAD
[0.3.0]: https://github.com/pithos-day/fontden/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/pithos-day/fontden/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/pithos-day/fontden/releases/tag/v0.1.0
