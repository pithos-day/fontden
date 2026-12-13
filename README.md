# fontden

パッケージ管理の外で試しに入れるフォントを、出どころ・ライセンス・ファイルごと記録して管理する CLI。Void Linux（xbps）と fontconfig の環境で動く。
入れる前に URL や zip のフォントをブラウザで見比べられ、要らなくなったら `remove` 1 回で元ファイルやライセンスまでまとめて消せる。
詳しくは[ドキュメント](docs/README.md)を参照。

## インストール

必要なもの: Go、fontconfig（`fc-query` / `fc-list` / `fc-cache`）、preview でブラウザを開くなら xdg-utils。

```sh
go install github.com/pithos-day/fontden@latest
```

## 使い方

```sh
fontden <コマンド> [オプション] [引数]
```

| コマンド | 説明 |
| --- | --- |
| `add <URL\|path> --name <id>` | URL・ファイル（zip を含む）・ディレクトリからフォントを入れる |
| `edit <id>` | ライセンスの SPDX 式やライセンスファイルを変える |
| `list` | 入れたフォントを一覧にする |
| `remove <id>` | フォント・元ファイル・ライセンス・マニフェストの記録をまとめて消す |
| `preview [<id>... \| <URL\|path>]` | ブラウザでフォントを見比べる。引数なしなら入れた全フォント |
| `orphans` | fontden にも xbps にも記録のないフォントを一覧にする（消さない） |

- `--name <id>`: エントリの ID（必須、`[a-z0-9-]+`）
- `--license <SPDX式>`: ライセンス（既定 `NOASSERTION`）。独自ライセンスは `LicenseRef-<名前>`
- `--license-file <path>`: ライセンス本文のファイル（繰り返し可）。省くと zip 内から拾う。詳しくは [docs/usage.md](docs/usage.md#ライセンス)
- `--include <glob>` / `--exclude <glob>`: 入れるフォントを絞る（繰り返し可）。詳しくは [docs/usage.md](docs/usage.md#重複の扱い)
- `--no-open`: preview でブラウザを開かず URL だけを出す
- `--port <番号>`: preview のポート（既定 12354）

例:

```sh
fontden preview https://example.com/Font_v1.0.zip                       # 入れる前に見比べる
fontden add https://example.com/Font_v1.0.zip --name font --license OFL-1.1  # 入れる
fontden edit font --license-file ~/Downloads/LICENSE.txt                 # ライセンス本文を差し替える
fontden remove font                                                      # まとめて消す
```

## 開発

```sh
go test ./...
```

## ライセンス

MIT
