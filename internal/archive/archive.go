// Package archive は add / preview の入力（zip・ディレクトリ・単体ファイル）から
// フォントとライセンスらしいファイルを取り出す。
package archive

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/japanese"
)

// File は入力の中の 1 ファイル。
type File struct {
	Rel  string // 入力の中の相対パス（/ 区切り）。単体ファイルならファイル名
	Path string // ディスク上のパス
}

// FontExts は取り出すフォントの拡張子。
var FontExts = map[string]bool{".ttf": true, ".otf": true, ".ttc": true, ".otc": true, ".woff": true, ".woff2": true}

// IsFont は名前の拡張子がフォントなら true を返す。
func IsFont(name string) bool { return FontExts[strings.ToLower(path.Ext(name))] }

// licenseWords は、名前のどこに含まれていてもライセンスとみなす語。
// SIL_Open_Font_License_1.1.txt や FontLicense.txt のように、途中に入っていても拾う。
var licenseWords = []string{
	"license", "licence", "copyright", "ライセンス", "利用規約", "はじめに", "お読みください",
}

// licensePrefixes は、名前を区切り文字で分けた単語のどれかがこれで始まればライセンスとみなす語。
// 短い語は部分一致だと関係ない名前に当たりやすいので、単語の先頭だけを見る。
var licensePrefixes = []string{"copying", "ofl", "readme", "notice", "authors", "fontlog"}

// IsLicense は名前がライセンスや readme らしければ true を返す。
func IsLicense(name string) bool {
	base := path.Base(name)
	if IsFont(base) || strings.HasPrefix(base, ".") {
		return false
	}
	stem := strings.ToLower(strings.TrimSuffix(base, path.Ext(base)))
	for _, w := range licenseWords {
		if strings.Contains(stem, w) {
			return true
		}
	}
	words := strings.FieldsFunc(stem, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	for _, w := range words {
		for _, p := range licensePrefixes {
			if strings.HasPrefix(w, p) {
				return true
			}
		}
	}
	return false
}

// IsZip はファイルの先頭が zip のマジックバイトなら true を返す。
func IsZip(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 4)
	if _, err := io.ReadFull(f, head); err != nil {
		return false
	}
	return bytes.Equal(head, []byte("PK\x03\x04")) || bytes.Equal(head, []byte("PK\x05\x06"))
}

// skip は macOS の付属物など、取り出さないパスなら true を返す。
func skip(rel string) bool {
	for _, part := range strings.Split(rel, "/") {
		if part == "__MACOSX" || strings.HasPrefix(part, "._") || part == ".DS_Store" {
			return true
		}
	}
	return false
}

// wanted は取り出す対象（付属物でない、フォントかライセンスらしいファイル）なら true を返す。
func wanted(rel string) bool {
	return !skip(rel) && (IsFont(rel) || IsLicense(rel))
}

func decodeName(f *zip.File) string {
	name := f.Name
	if utf8.ValidString(name) {
		return name
	}
	if s, err := japanese.ShiftJIS.NewDecoder().String(name); err == nil {
		return s
	}
	return name
}

// cleanRel は zip のエントリ名を安全な相対パスにする。危ないものはエラーにする。
func cleanRel(name string) (string, error) {
	n := strings.ReplaceAll(name, "\\", "/")
	if strings.HasPrefix(n, "/") || (len(n) > 1 && n[1] == ':') {
		return "", fmt.Errorf("zip に絶対パスのエントリがあります: %q", name)
	}
	c := path.Clean(n)
	if c == ".." || strings.HasPrefix(c, "../") {
		return "", fmt.Errorf("zip に外へ出るパスのエントリがあります: %q", name)
	}
	return c, nil
}

// Extract は zip から、フォントとライセンスらしいファイルを dest に取り出す。
func Extract(zipPath, dest string) ([]File, error) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, fmt.Errorf("%s を zip として開けません: %w", zipPath, err)
	}
	defer r.Close()
	var files []File
	seen := map[string]bool{}
	for _, zf := range r.File {
		if zf.FileInfo().IsDir() || !zf.Mode().IsRegular() {
			continue
		}
		rel, err := cleanRel(decodeName(zf))
		if err != nil {
			return nil, err
		}
		if !wanted(rel) || seen[rel] {
			continue
		}
		seen[rel] = true
		out := filepath.Join(dest, filepath.FromSlash(rel))
		if err := writeEntry(zf, out); err != nil {
			return nil, err
		}
		files = append(files, File{Rel: rel, Path: out})
	}
	sortFiles(files)
	return files, nil
}

func writeEntry(zf *zip.File, out string) error {
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	rc, err := zf.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	w, err := os.OpenFile(out, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(w, rc); err != nil {
		w.Close()
		return fmt.Errorf("%s を展開できません: %w", zf.Name, err)
	}
	return w.Close()
}

// Walk はディレクトリの中の、フォントとライセンスらしいファイルを列挙する。
// dir 自体がシンボリックリンクなら、リンク先のディレクトリを読む。
func Walk(dir string) ([]File, error) {
	// filepath.WalkDir は起点のシンボリックリンクをたどらないので、先に解決する。
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	var files []File
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if !wanted(rel) {
			return nil
		}
		files = append(files, File{Rel: rel, Path: p})
		return nil
	})
	sortFiles(files)
	return files, err
}

// Open は入力のパス（ファイルかディレクトリ）を読み、中のファイルを返す。
// zip は tmp に展開する。
func Open(p, tmp string) ([]File, error) {
	st, err := os.Stat(p)
	if err != nil {
		return nil, err
	}
	switch {
	case st.IsDir():
		return Walk(p)
	case IsZip(p):
		return Extract(p, tmp)
	case IsFont(p):
		return []File{{Rel: filepath.Base(p), Path: p}}, nil
	default:
		return nil, fmt.Errorf("%s は zip でもフォント（ttf / otf / ttc / otc / woff / woff2）でもありません", p)
	}
}

func sortFiles(files []File) {
	sort.Slice(files, func(i, j int) bool { return files[i].Rel < files[j].Rel })
}

// Fonts はフォントだけを返す。
func Fonts(files []File) []File {
	var out []File
	for _, f := range files {
		if IsFont(f.Rel) {
			out = append(out, f)
		}
	}
	return out
}

// Licenses はライセンスらしいファイルだけを返す。
func Licenses(files []File) []File {
	var out []File
	for _, f := range files {
		if IsLicense(f.Rel) {
			out = append(out, f)
		}
	}
	return out
}
