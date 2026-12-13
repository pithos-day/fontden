package archive

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding/japanese"
)

func writeZip(t *testing.T, entries []*zip.FileHeader) string {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, h := range entries {
		f, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		f.Write([]byte("data"))
	}
	w.Close()
	p := filepath.Join(t.TempDir(), "a.zip")
	os.WriteFile(p, buf.Bytes(), 0o644)
	return p
}

func TestExtractRejectsZipSlip(t *testing.T) {
	p := writeZip(t, []*zip.FileHeader{{Name: "../evil.ttf"}})
	if _, err := Extract(p, t.TempDir()); err == nil {
		t.Fatal("zip-slip が通りました")
	}
}

func TestExtractShiftJISNames(t *testing.T) {
	sjis, _ := japanese.ShiftJIS.NewEncoder().String("フォント/はじめにお読みください.txt")
	font, _ := japanese.ShiftJIS.NewEncoder().String("フォント/明朝.otf")
	p := writeZip(t, []*zip.FileHeader{
		{Name: sjis, NonUTF8: true},
		{Name: font, NonUTF8: true},
		{Name: "__MACOSX/._x.ttf"},
		{Name: "docs/manual.pdf"},
	})
	if !IsZip(p) {
		t.Fatal("IsZip")
	}
	files, err := Extract(p, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files[0].Rel != "フォント/はじめにお読みください.txt" || files[1].Rel != "フォント/明朝.otf" {
		t.Fatalf("files = %+v", files)
	}
	if len(Fonts(files)) != 1 || len(Licenses(files)) != 1 {
		t.Fatal("Fonts / Licenses")
	}
}

func TestIsLicense(t *testing.T) {
	for _, n := range []string{"LICENSE", "OFL.txt", "dir/README.md", "License.pdf", "COPYING", "利用規約.txt",
		"SIL_Open_Font_License_1.1.txt", "FontLicense.txt", "misaki_readme.txt", "Font-OFL.txt", "フォントのライセンス.txt"} {
		if !IsLicense(n) {
			t.Errorf("%s はライセンスとみなすべき", n)
		}
	}
	for _, n := range []string{"font.ttf", "specimen.pdf", ".license", "misaki.txt", "profile.txt", "unofficial.txt"} {
		if IsLicense(n) {
			t.Errorf("%s はライセンスではない", n)
		}
	}
}

func TestWalkFollowsSymlinkedRoot(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	os.MkdirAll(filepath.Join(real, "sub"), 0o755)
	os.WriteFile(filepath.Join(real, "sub", "A.ttf"), []byte("font"), 0o644)
	link := filepath.Join(dir, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	files, err := Walk(link)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Rel != "sub/A.ttf" {
		t.Fatalf("files = %+v", files)
	}
}

// setLimits は展開の上限をテストの間だけ差し替える。
func setLimits(t *testing.T, font, license, total int64, entries int) {
	t.Helper()
	f, l, tt, e := maxFontSize, maxLicenseSize, maxTotalSize, maxEntries
	maxFontSize, maxLicenseSize, maxTotalSize, maxEntries = font, license, total, entries
	t.Cleanup(func() { maxFontSize, maxLicenseSize, maxTotalSize, maxEntries = f, l, tt, e })
}

func TestExtractLimits(t *testing.T) {
	// writeZip はどのエントリにも 4 バイト書く。
	two := []*zip.FileHeader{{Name: "A.ttf"}, {Name: "B.ttf"}, {Name: "LICENSE"}}
	tests := []struct {
		name                 string
		font, license, total int64
		entries              int
		wantErr              string
	}{
		{"上限の中", 4, 4, 12, 3, ""},
		{"フォントが大きい", 3, 4, 100, 10, "A.ttf"},
		{"ライセンスが大きい", 4, 3, 100, 10, "LICENSE"},
		{"合計が大きい", 4, 4, 10, 10, "合計"},
		{"ファイルが多い", 4, 4, 100, 2, "個を超える"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setLimits(t, tt.font, tt.license, tt.total, tt.entries)
			files, err := Extract(writeZip(t, two), t.TempDir())
			if tt.wantErr == "" {
				if err != nil || len(files) != 3 {
					t.Fatalf("files = %v, err = %v", files, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want %q", err, tt.wantErr)
			}
		})
	}
}
