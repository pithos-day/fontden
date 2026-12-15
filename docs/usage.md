# 使い方の詳細

README の「使い方」の続き。

## 配置とマニフェスト

```
$XDG_DATA_HOME/fontden/manifest.json                  # マニフェスト（唯一の情報源）
$XDG_DATA_HOME/fontden/sources/<id>/<元のファイル名>   # 元の zip・ファイル・ディレクトリ
$XDG_DATA_HOME/fontden/licenses/<id>/...              # ライセンス本文（文字コードを変えずに保管）
$XDG_DATA_HOME/fonts/fontden/<id>/                    # 展開したフォント
$XDG_CACHE_HOME/fontden/<URL の SHA-256>/             # preview で落としたファイルのキャッシュ
```

マニフェストの例:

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

- `source.type` は `url` / `file` / `dir`。`sha256` はディレクトリのときは空。
- マニフェストは一時ファイルに書いてから rename する。同時に動いた fontden 同士はロックで待ち合わせる。
- add / remove / edit のあとに `fc-cache $XDG_DATA_HOME/fonts/fontden` を実行する。

## add

- 取り出す形式は ttf / otf / ttc / otc / woff / woff2。zip 以外のアーカイブは扱わない。zip かどうかは中身の先頭で判定する。
- `http://` / `https://` で始まれば URL、それ以外はローカルのパスとして扱う。
- URL はいったんキャッシュに落とし、add が成功したときだけキャッシュを消す。preview で落としたものがあれば落とし直さない。
- 落としたファイルが zip でもフォントでもない、zip にフォントがない、などで使えないときは、add でも preview でもキャッシュを消す。次は落とし直す。
- ファイル名は Content-Disposition、指定した URL、リダイレクト後の URL の順に決める。先頭の `-` は外す。
- URL から落とした単体のフォントは、PostScript 名に元の拡張子を付けた名前（例: `ShipporiAntique-Regular.ttf`）で `fonts/` に置く。Google Fonts のように URL の末尾が意味のない文字列でも、読める名前になる。PostScript 名が読めなければ（woff2 など）URL から付いた名前を使う。`sources/` の元のファイルは URL から付いた名前のまま。
- フォントは `fonts/fontden/<id>/` の直下に置く。ファイル名がぶつかったときだけ zip 内の相対パスを保つ。
- zip のエントリ名が UTF-8 でなければ Shift_JIS として読む。`..` や絶対パスを含む zip は拒否する。
- 展開すると巨大になる zip でディスクを使い切らないよう、上限を超えたら止める: フォント 1 ファイル 256 MiB・ライセンスらしいファイル 1 つ 16 MiB・合計 2 GiB・ファイル数 10,000。URL から落とすファイルも 2 GiB まで。
- 途中で止まったときは何も残さない。

## 重複の扱い

- 入れるフォントの（ファミリー名, スタイル）が、`fc-list` にあるフォント（xbps 由来や fontden で入れたものを含む）と重なったら add を止める。上書きはしない。
- 名前は fontconfig が返す全言語の名前で比べ、大文字小文字は無視する。可変フォントの名前付きインスタンスも比べる。
- 同じ zip の中の同じフォントは、otf / otc > ttf / ttc > woff2 > woff の順で 1 つだけ選び、選んだものと外したものをログに出す。可変フォントと静的フォントは別のものとして扱う。
- 同じ形式どうしが重なるとき、選んだファイルの間で名前が一部だけ重なるとき（ttc とその中身の ttf など）は、自動では選ばずに止める。
- `--include` / `--exclude` の glob は、zip 内の相対パスとファイル名の両方に当てる。`--include` を指定すると自動選択はせず、一致したものだけを入れる。`--exclude` は自動選択の前に当てる。

## ライセンス

- `--license` を省くと `NOASSERTION` で記録し、警告を出す。SPDX 式は使える文字だけを確かめる。
- `--license-file` を省くと、zip・ディレクトリの中から、次の名前のファイルを拾い、相対パスを保って保管する。
  - 名前のどこかに `license`・`licence`・`copyright`・`ライセンス`・`利用規約`・`はじめに`・`お読みください` を含む（例: `SIL_Open_Font_License_1.1.txt`）。
  - 名前を `_`・`-`・`.`・空白などで区切った単語のどれかが `copying`・`ofl`・`readme`・`notice`・`authors`・`fontlog` で始まる（例: `OFL-FAQ.txt`・`misaki_readme.txt`）。
  - フォント名だけの `misaki.txt` のように、これらの語を含まないものは拾えないので、`--license-file` で指定する。
- `edit --license-file` は、保管しているライセンスファイルをすべて置き換える。

## preview

- `127.0.0.1:12354` で HTTP サーバーを立て、`xdg-open` でブラウザを開く。Ctrl-C で止まる。
- ポートを固定しているので、ページの設定（文字・サイズ・選んだフォントなど）はブラウザに残り、次の起動でも使える。
- 12354 が使われていれば 12355〜12363 を順に試し、それも使われていれば空いているポートを使う。このときはオリジンが変わるので、保存した設定は引き継がれない。
- `--port` で別のポートを指定できる。指定したポートが使われていればエラーにする。
- 引数は、マニフェストの ID・URL・ローカルのパスを混ぜて渡せる。zip は一時ディレクトリに展開し、終了時に消す。
- ページでは文字・サイズ・行の高さ・字間・縦書き・2 列表示を変えられ、フォントごとに OpenType の機能と可変フォントの軸を触れる。
- 右上のボタンでライト / ダークテーマを切り替えられる。選ぶまでは OS の設定に従う。
- woff2 からは機能と軸を読めないので、よく使う機能を並べるだけで、軸のスライダーは出ない。
- フォントにない文字は、システムのフォントで表示される。

## orphans

- fontconfig が見るフォントのうち、マニフェストにも xbps のパッケージにも載っていないファイルを出す。
- xbps の所有は `/var/db/xbps/.*-files.plist` の `files`・`links`・`conf_files` をまとめて読んで判定する（`xbps-query -o` を呼ばない）。
- シンボリックリンクは解決したパスでも照合する。
