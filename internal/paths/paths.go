// Package paths は fontden が使う XDG ベースのパスを決める。
package paths

import (
	"errors"
	"os"
	"path/filepath"
)

// Paths は fontden が読み書きするディレクトリとファイルの場所。
type Paths struct {
	DataHome  string // $XDG_DATA_HOME
	CacheHome string // $XDG_CACHE_HOME
}

// FromEnv は環境変数から Paths を作る。未設定なら XDG の既定値を使う。
func FromEnv() (Paths, error) {
	home, _ := os.UserHomeDir()
	data := xdg("XDG_DATA_HOME", home, ".local/share")
	cache := xdg("XDG_CACHE_HOME", home, ".cache")
	if data == "" || cache == "" {
		return Paths{}, errors.New("HOME も XDG_DATA_HOME / XDG_CACHE_HOME も設定されていません")
	}
	return Paths{DataHome: data, CacheHome: cache}, nil
}

func xdg(env, home, def string) string {
	// XDG Base Directory の仕様では、相対パスの値は無効として無視する。
	if v := os.Getenv(env); v != "" && filepath.IsAbs(v) {
		return v
	}
	if home == "" {
		return ""
	}
	return filepath.Join(home, def)
}

// Root は $XDG_DATA_HOME/fontden。マニフェストからの相対パスの基準になる。
func (p Paths) Root() string { return filepath.Join(p.DataHome, "fontden") }

// Manifest は manifest.json のパス。
func (p Paths) Manifest() string { return filepath.Join(p.Root(), "manifest.json") }

// Lock はマニフェストの排他に使うロックファイルのパス。
func (p Paths) Lock() string { return filepath.Join(p.Root(), ".lock") }

// Sources は元ファイルを保管するディレクトリ。
func (p Paths) Sources(id string) string { return filepath.Join(p.Root(), "sources", id) }

// Licenses はライセンス本文を保管するディレクトリ。
func (p Paths) Licenses(id string) string { return filepath.Join(p.Root(), "licenses", id) }

// FontsRoot は fontden が入れたフォントを置く $XDG_DATA_HOME/fonts/fontden。
func (p Paths) FontsRoot() string { return filepath.Join(p.DataHome, "fonts", "fontden") }

// Fonts はエントリのフォントを置くディレクトリ。
func (p Paths) Fonts(id string) string { return filepath.Join(p.FontsRoot(), id) }

// EntryDirs はエントリが持つディレクトリ（フォント・元ファイル・ライセンス）。
func (p Paths) EntryDirs(id string) []string {
	return []string{p.Fonts(id), p.Sources(id), p.Licenses(id)}
}

// Cache は add / preview で URL から落としたファイルのキャッシュのディレクトリ。
func (p Paths) Cache() string { return filepath.Join(p.CacheHome, "fontden") }

// Rel は Root からの相対パスを返す（マニフェストに書く形）。
func (p Paths) Rel(abs string) string {
	r, err := filepath.Rel(p.Root(), abs)
	if err != nil {
		return abs
	}
	return filepath.ToSlash(r)
}

// Abs はマニフェストに書いた相対パスを絶対パスに戻す。
func (p Paths) Abs(rel string) string { return filepath.Join(p.Root(), filepath.FromSlash(rel)) }
