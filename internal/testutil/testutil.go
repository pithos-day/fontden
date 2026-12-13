// Package testutil はテスト用の環境とフォントを用意する。
package testutil

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/goregular"
)

// Env はテスト用の XDG ディレクトリ。
type Env struct {
	Root      string
	DataHome  string
	CacheHome string
}

// Setup は一時ディレクトリに XDG_DATA_HOME / XDG_CACHE_HOME / HOME を向け、
// fontconfig もそのディレクトリだけを見るようにする。
// 本物の ~/.local/share/fonts や ~/.local/share/fontden には触らない。
func Setup(t *testing.T) Env {
	t.Helper()
	root := t.TempDir()
	e := Env{Root: root, DataHome: filepath.Join(root, "data"), CacheHome: filepath.Join(root, "cache")}
	for _, d := range []string{e.DataHome, e.CacheHome, filepath.Join(root, "home")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	conf := filepath.Join(root, "fonts.conf")
	xml := `<?xml version="1.0"?>
<!DOCTYPE fontconfig SYSTEM "urn:fontconfig:fonts.dtd">
<fontconfig>
  <dir>` + filepath.Join(e.DataHome, "fonts") + `</dir>
  <dir>` + filepath.Join(root, "system-fonts") + `</dir>
  <cachedir>` + filepath.Join(e.CacheHome, "fontconfig") + `</cachedir>
</fontconfig>
`
	if err := os.WriteFile(conf, []byte(xml), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_DATA_HOME", e.DataHome)
	t.Setenv("XDG_CACHE_HOME", e.CacheHome)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("FONTCONFIG_FILE", conf)
	t.Setenv("FONTCONFIG_PATH", root)
	return e
}

// SystemFonts は fontconfig が「システムのフォント」として見るテスト用のディレクトリ。
func (e Env) SystemFonts() string { return filepath.Join(e.Root, "system-fonts") }

// RequireFontconfig は fc-query などがなければテストを飛ばす。
func RequireFontconfig(t *testing.T) {
	t.Helper()
	for _, c := range []string{"fc-query", "fc-list", "fc-cache"} {
		if _, err := exec.LookPath(c); err != nil {
			t.Skipf("%s がありません", c)
		}
	}
}

// Go フォント（BSD-3-Clause）の TTF。
var (
	GoRegular = goregular.TTF
	GoBold    = gobold.TTF
	GoItalic  = goitalic.TTF
)

// WOFF は SFNT を、圧縮しない WOFF 1.0 に包む。
func WOFF(sfnt []byte) []byte {
	numTables := int(binary.BigEndian.Uint16(sfnt[4:]))
	type rec struct {
		tag, sum, off, length uint32
	}
	recs := make([]rec, numTables)
	for i := range recs {
		b := sfnt[12+16*i:]
		recs[i] = rec{binary.BigEndian.Uint32(b), binary.BigEndian.Uint32(b[4:]), binary.BigEndian.Uint32(b[8:]), binary.BigEndian.Uint32(b[12:])}
	}
	var body bytes.Buffer
	dir := make([]byte, 20*numTables)
	off := 44 + len(dir)
	for i, r := range recs {
		d := dir[20*i:]
		binary.BigEndian.PutUint32(d, r.tag)
		binary.BigEndian.PutUint32(d[4:], uint32(off+body.Len()))
		binary.BigEndian.PutUint32(d[8:], r.length)
		binary.BigEndian.PutUint32(d[12:], r.length)
		binary.BigEndian.PutUint32(d[16:], r.sum)
		body.Write(sfnt[r.off : r.off+r.length])
		for body.Len()%4 != 0 {
			body.WriteByte(0)
		}
	}
	h := make([]byte, 44)
	copy(h, "wOFF")
	copy(h[4:], sfnt[0:4])
	binary.BigEndian.PutUint32(h[8:], uint32(44+len(dir)+body.Len()))
	binary.BigEndian.PutUint16(h[12:], uint16(numTables))
	binary.BigEndian.PutUint32(h[16:], uint32(len(sfnt)))
	binary.BigEndian.PutUint16(h[20:], 1)
	return append(append(h, dir...), body.Bytes()...)
}

// Zip は name → 中身 の zip を作る。
func Zip(t *testing.T, path string, files map[string][]byte) {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, b := range files {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		f.Write(b)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}
