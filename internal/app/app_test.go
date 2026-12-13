package app

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pithos-day/fontden/internal/fc"
	"github.com/pithos-day/fontden/internal/fetch"
	"github.com/pithos-day/fontden/internal/manifest"
	"github.com/pithos-day/fontden/internal/paths"
	"github.com/pithos-day/fontden/internal/testutil"
)

type harness struct {
	*App
	env testutil.Env
	log *bytes.Buffer
	out *bytes.Buffer
}

func setup(t *testing.T) harness {
	t.Helper()
	testutil.RequireFontconfig(t)
	env := testutil.Setup(t)
	p, err := paths.FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(p.DataHome, env.Root) || !strings.HasPrefix(p.CacheHome, env.Root) {
		t.Fatalf("テストの XDG がずれています: %+v", p)
	}
	h := harness{env: env, log: &bytes.Buffer{}, out: &bytes.Buffer{}}
	h.App = &App{
		Paths:   p,
		Prober:  fc.Command{},
		Out:     h.out,
		Log:     h.log,
		Now:     func() time.Time { return time.Date(2026, 12, 14, 12, 0, 0, 0, time.FixedZone("JST", 9*3600)) },
		FcCache: fc.Cache,
	}
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("log:\n%s", h.log)
		}
	})
	return h
}

func (h harness) manifest(t *testing.T) *manifest.Manifest {
	t.Helper()
	m, err := manifest.Load(h.Paths.Manifest())
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func goZip(t *testing.T, dir string) string {
	p := filepath.Join(dir, "GoFonts_v1.zip")
	testutil.Zip(t, p, map[string][]byte{
		"GoFonts/ttf/Go-Regular.ttf":     testutil.GoRegular,
		"GoFonts/woff/Go-Regular.woff":   testutil.WOFF(testutil.GoRegular),
		"GoFonts/ttf/Go-Bold.ttf":        testutil.GoBold,
		"GoFonts/LICENSE":                []byte("BSD-3-Clause"),
		"GoFonts/README.md":              []byte("readme"),
		"GoFonts/specimen.png":           []byte("png"),
		"__MACOSX/GoFonts/._Go-Bold.ttf": []byte("junk"),
	})
	return p
}

func TestAddZipAndRemove(t *testing.T) {
	h := setup(t)
	zip := goZip(t, t.TempDir())
	if err := h.Add(AddOptions{Input: zip, ID: "go-fonts", License: "BSD-3-Clause"}); err != nil {
		t.Fatal(err)
	}
	e := h.manifest(t).Entries["go-fonts"]
	if e == nil {
		t.Fatal("エントリがありません")
	}
	if strings.Join(e.Files, ",") != "Go-Bold.ttf,Go-Regular.ttf" {
		t.Fatalf("files = %v", e.Files)
	}
	if e.Source.Type != "file" || e.Source.Location != zip || len(e.Source.SHA256) != 64 {
		t.Fatalf("source = %+v", e.Source)
	}
	if e.Original != "sources/go-fonts/GoFonts_v1.zip" || e.AddedAt != "2026-12-14T12:00:00+09:00" {
		t.Fatalf("entry = %+v", e)
	}
	if strings.Join(e.License.Files, ",") != "licenses/go-fonts/GoFonts/LICENSE,licenses/go-fonts/GoFonts/README.md" {
		t.Fatalf("license = %+v", e.License)
	}
	for _, rel := range append(e.License.Files, e.Original) {
		if _, err := os.Stat(h.Paths.Abs(rel)); err != nil {
			t.Fatal(err)
		}
	}
	if !strings.Contains(h.log.String(), "Go-Regular.ttf を選び、GoFonts/woff/Go-Regular.woff を外しました") {
		t.Fatalf("自動選択のログがありません:\n%s", h.log)
	}
	// fc-cache のあと、fontconfig から見えている。
	ps, err := fc.Command{}.List()
	if err != nil || len(ps) != 2 {
		t.Fatalf("fc-list: %v %+v", err, ps)
	}

	// 一時ディレクトリが残っていない。
	ents, _ := os.ReadDir(h.Paths.Root())
	for _, en := range ents {
		if strings.HasPrefix(en.Name(), ".stage-") {
			t.Fatalf("%s が残っています", en.Name())
		}
	}

	if err := h.Remove("go-fonts"); err != nil {
		t.Fatal(err)
	}
	if len(h.manifest(t).Entries) != 0 {
		t.Fatal("エントリが残っています")
	}
	for _, p := range []string{h.Paths.Fonts("go-fonts"), h.Paths.Sources("go-fonts"), h.Paths.Licenses("go-fonts")} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("%s が残っています", p)
		}
	}
	if ps, _ := (fc.Command{}).List(); len(ps) != 0 {
		t.Fatalf("remove 後も fc-list に残っています: %+v", ps)
	}
}

func TestAddRejectsDuplicates(t *testing.T) {
	h := setup(t)
	dir := t.TempDir()
	reg := filepath.Join(dir, "Go-Regular.ttf")
	os.WriteFile(reg, testutil.GoRegular, 0o644)
	if err := h.Add(AddOptions{Input: reg, ID: "go"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(h.log.String(), "NOASSERTION") {
		t.Fatal("NOASSERTION の警告がありません")
	}
	// 同じ ID。
	if err := h.Add(AddOptions{Input: reg, ID: "go"}); err == nil || !strings.Contains(err.Error(), "使われています") {
		t.Fatalf("err = %v", err)
	}
	// 別の ID でも、同じ（ファミリー名, スタイル）は止める。woff でも同じ。
	woff := filepath.Join(dir, "Go-Regular.woff")
	os.WriteFile(woff, testutil.WOFF(testutil.GoRegular), 0o644)
	err := h.Add(AddOptions{Input: woff, ID: "go2"})
	if err == nil || !strings.Contains(err.Error(), "重なる") {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(h.Paths.Sources("go2")); !os.IsNotExist(err) {
		t.Fatal("失敗した add のファイルが残っています")
	}
	if len(h.manifest(t).Entries) != 1 {
		t.Fatal("失敗した add がマニフェストに入っています")
	}
}

func TestAddConflictsWithSystemFont(t *testing.T) {
	h := setup(t)
	os.MkdirAll(h.env.SystemFonts(), 0o755)
	os.WriteFile(filepath.Join(h.env.SystemFonts(), "go-bold.ttf"), testutil.GoBold, 0o644)
	zip := goZip(t, t.TempDir())
	err := h.Add(AddOptions{Input: zip, ID: "go"})
	if err == nil || !strings.Contains(err.Error(), "go-bold.ttf") {
		t.Fatalf("err = %v", err)
	}
	// Go-Bold を外せば入る。
	if err := h.Add(AddOptions{Input: zip, ID: "go", Exclude: []string{"*Bold*"}}); err != nil {
		t.Fatal(err)
	}
}

func TestAddDirectoryAndIncludeAndLicenseFile(t *testing.T) {
	h := setup(t)
	dir := filepath.Join(t.TempDir(), "gofonts")
	os.MkdirAll(filepath.Join(dir, "web"), 0o755)
	os.WriteFile(filepath.Join(dir, "Go-Regular.ttf"), testutil.GoRegular, 0o644)
	os.WriteFile(filepath.Join(dir, "web", "Go-Regular.woff"), testutil.WOFF(testutil.GoRegular), 0o644)
	os.WriteFile(filepath.Join(dir, "web", "Go-Italic.woff"), testutil.WOFF(testutil.GoItalic), 0o644)
	lic := filepath.Join(t.TempDir(), "LICENSE.sjis.txt")
	os.WriteFile(lic, []byte{0x83, 0x74, 0x83, 0x48}, 0o644) // Shift_JIS のまま保管する
	err := h.Add(AddOptions{Input: dir, ID: "go-web", License: "LicenseRef-Go", LicenseFiles: []string{lic}, Include: []string{"web/*"}})
	if err != nil {
		t.Fatal(err)
	}
	e := h.manifest(t).Entries["go-web"]
	if strings.Join(e.Files, ",") != "Go-Italic.woff,Go-Regular.woff" {
		t.Fatalf("files = %v", e.Files)
	}
	if e.Source.Type != "dir" || e.Source.SHA256 != "" || e.Original != "sources/go-web/gofonts" {
		t.Fatalf("entry = %+v", e)
	}
	if _, err := os.Stat(filepath.Join(h.Paths.Abs(e.Original), "web", "Go-Italic.woff")); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(h.Paths.Abs(e.License.Files[0]))
	if !bytes.Equal(b, []byte{0x83, 0x74, 0x83, 0x48}) {
		t.Fatal("ライセンスの中身が変わっています")
	}

	// edit: ライセンスファイルを置き換える。
	lic2 := filepath.Join(t.TempDir(), "OFL.txt")
	os.WriteFile(lic2, []byte("ofl"), 0o644)
	if err := h.Edit(EditOptions{ID: "go-web", License: "OFL-1.1", LicenseFiles: []string{lic2}}); err != nil {
		t.Fatal(err)
	}
	e = h.manifest(t).Entries["go-web"]
	if e.License.ID != "OFL-1.1" || strings.Join(e.License.Files, ",") != "licenses/go-web/OFL.txt" {
		t.Fatalf("license = %+v", e.License)
	}
	if _, err := os.Stat(filepath.Join(h.Paths.Licenses("go-web"), "LICENSE.sjis.txt")); !os.IsNotExist(err) {
		t.Fatal("古いライセンスファイルが残っています")
	}
	if err := h.Edit(EditOptions{ID: "go-web", License: "bad;expr"}); err == nil {
		t.Fatal("不正な SPDX 式が通りました")
	}

	if err := h.List(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(h.out.String(), "go-web") || !strings.Contains(h.out.String(), "OFL-1.1") {
		t.Fatalf("list:\n%s", h.out)
	}
}

func TestAddURLUsesPreviewCache(t *testing.T) {
	h := setup(t)
	zip := goZip(t, t.TempDir())
	body, _ := os.ReadFile(zip)
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Write(body)
	}))
	defer srv.Close()
	u := srv.URL + "/releases/download/v1/GoFonts_v1.zip?x=1"

	// preview と同じようにキャッシュへ落とす。
	cached, err := fetch.FetchToCache(h.Paths.Cache(), u, h.log)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(cached) != "GoFonts_v1.zip" || !strings.HasPrefix(cached, h.Paths.Cache()) {
		t.Fatalf("cached = %s", cached)
	}
	if err := h.Add(AddOptions{Input: u, ID: "go-url", License: "BSD-3-Clause"}); err != nil {
		t.Fatal(err)
	}
	if hits != 1 {
		t.Fatalf("キャッシュを使わずに %d 回落としました", hits)
	}
	if _, err := os.Stat(cached); !os.IsNotExist(err) {
		t.Fatal("キャッシュから移されていません")
	}
	e := h.manifest(t).Entries["go-url"]
	if e.Source.Type != "url" || e.Source.Location != u || e.Original != "sources/go-url/GoFonts_v1.zip" {
		t.Fatalf("entry = %+v", e)
	}

	// キャッシュがなければ直接落とす。Content-Disposition の名前を使う。
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="Go-Italic.ttf"`)
		w.Write(testutil.GoItalic)
	}))
	defer srv2.Close()
	if err := h.Add(AddOptions{Input: srv2.URL + "/dl?id=3", ID: "go-italic"}); err != nil {
		t.Fatal(err)
	}
	if e := h.manifest(t).Entries["go-italic"]; e.Original != "sources/go-italic/Go-Italic.ttf" {
		t.Fatalf("entry = %+v", e)
	}
}

// Google Fonts のように URL の末尾が意味のない名前なら、PostScript 名から名前を付ける。
// 元のファイルは URL の名前のまま保管し、先頭の - だけを外す。
func TestAddURLNamesFontByPostScriptName(t *testing.T) {
	h := setup(t)
	srv3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(testutil.GoBold)
	}))
	defer srv3.Close()
	if err := h.Add(AddOptions{Input: srv3.URL + "/s/go/v1/-F6qfid3KC8pdMyzR0qRyF.ttf", ID: "go-bold"}); err != nil {
		t.Fatal(err)
	}
	e := h.manifest(t).Entries["go-bold"]
	if e.Original != "sources/go-bold/F6qfid3KC8pdMyzR0qRyF.ttf" || len(e.Files) != 1 || e.Files[0] != "Go-Bold.ttf" {
		t.Fatalf("entry = %+v", e)
	}
	if _, err := os.Stat(filepath.Join(h.Paths.Fonts("go-bold"), "Go-Bold.ttf")); err != nil {
		t.Fatal(err)
	}
}

func TestAddValidation(t *testing.T) {
	h := setup(t)
	cases := []AddOptions{
		{Input: "x", ID: ""},
		{Input: "x", ID: "Bad_ID"},
		{Input: "x", ID: "ok", License: "MIT; rm"},
		{Input: "/nonexistent", ID: "ok"},
	}
	for _, c := range cases {
		if err := h.Add(c); err == nil {
			t.Errorf("%+v が通りました", c)
		}
	}
	notFont := filepath.Join(t.TempDir(), "a.txt")
	os.WriteFile(notFont, []byte("x"), 0o644)
	if err := h.Add(AddOptions{Input: notFont, ID: "ok"}); err == nil {
		t.Error("フォントでないファイルが通りました")
	}
	if len(h.manifest(t).Entries) != 0 {
		t.Error("エントリが入っています")
	}
}

func TestOrphans(t *testing.T) {
	h := setup(t)
	sys := h.env.SystemFonts()
	os.MkdirAll(sys, 0o755)
	owned := filepath.Join(sys, "owned.ttf")
	os.WriteFile(owned, testutil.GoBold, 0o644)
	stray := filepath.Join(sys, "stray.ttf")
	os.WriteFile(stray, testutil.GoItalic, 0o644)
	db := t.TempDir()
	plist := `<plist version="1.0"><dict><key>files</key><array><dict><key>file</key><string>` + owned + `</string></dict></array></dict></plist>`
	os.WriteFile(filepath.Join(db, ".fonts-test-files.plist"), []byte(plist), 0o644)
	h.XbpsDB = db

	reg := filepath.Join(t.TempDir(), "Go-Regular.ttf")
	os.WriteFile(reg, testutil.GoRegular, 0o644)
	if err := h.Add(AddOptions{Input: reg, ID: "go"}); err != nil {
		t.Fatal(err)
	}
	// fonts/fontden に手で置いたファイルはマニフェストにないので orphans に出る。
	manual := filepath.Join(h.Paths.FontsRoot(), "manual", "m.woff")
	os.MkdirAll(filepath.Dir(manual), 0o755)
	os.WriteFile(manual, testutil.WOFF(testutil.GoItalic), 0o644)
	fc.Cache(h.Paths.FontsRoot())

	if err := h.Orphans(); err != nil {
		t.Fatal(err)
	}
	want := manual + "\n" + stray + "\n"
	if h.out.String() != want {
		t.Fatalf("orphans:\n%s\nwant:\n%s", h.out, want)
	}
}

func TestPreviewFonts(t *testing.T) {
	h := setup(t)
	zip := goZip(t, t.TempDir())
	if err := h.Add(AddOptions{Input: zip, ID: "go", License: "BSD-3-Clause"}); err != nil {
		t.Fatal(err)
	}
	// 入れる前の URL（キャッシュに落とす）とローカルのファイル。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(testutil.WOFF(testutil.GoItalic))
	}))
	defer srv.Close()
	u := srv.URL + "/Go-Italic.woff"
	dir := t.TempDir()
	zip2 := filepath.Join(dir, "two.zip")
	testutil.Zip(t, zip2, map[string][]byte{"a/Go-Italic.ttf": testutil.GoItalic, "b/Go-Italic.woff": testutil.WOFF(testutil.GoItalic)})

	fonts, cleanup, err := h.PreviewFonts([]string{"go", u, zip2})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range fonts {
		got = append(got, f.Group+":"+f.File+":"+f.Family+" "+f.Style+":"+f.Format)
	}
	want := "go:Go-Bold.ttf:Go Bold:ttf|go:Go-Regular.ttf:Go Regular:ttf|Go-Italic.woff:Go-Italic.woff:Go Italic:woff|two.zip:a/Go-Italic.ttf:Go Italic:ttf"
	if strings.Join(got, "|") != want {
		t.Fatalf("fonts:\n%s\nwant:\n%s", strings.Join(got, "|"), want)
	}
	if fetch.Cached(h.Paths.Cache(), u) == "" {
		t.Fatal("URL がキャッシュにありません")
	}
	tmp := filepath.Dir(filepath.Dir(fonts[3].Path))
	cleanup()
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Fatalf("一時ディレクトリ %s が残っています", tmp)
	}

	// 引数なしなら全エントリ。
	fonts, cleanup, err = h.PreviewFonts(nil)
	cleanup()
	if err != nil || len(fonts) != 2 {
		t.Fatalf("%v %d", err, len(fonts))
	}
	if _, _, err := h.PreviewFonts([]string{"nope"}); err == nil {
		t.Fatal("存在しない ID が通りました")
	}
}

func TestAddURLFailureKeepsCache(t *testing.T) {
	h := setup(t)
	os.MkdirAll(h.env.SystemFonts(), 0o755)
	os.WriteFile(filepath.Join(h.env.SystemFonts(), "go-bold.ttf"), testutil.GoBold, 0o644)
	body, _ := os.ReadFile(goZip(t, t.TempDir()))
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Write(body)
	}))
	defer srv.Close()
	u := srv.URL + "/GoFonts_v1.zip"

	// Go-Bold がシステムにあるので止まる。落としたファイルはキャッシュに残る。
	if err := h.Add(AddOptions{Input: u, ID: "go"}); err == nil {
		t.Fatal("重複が通りました")
	}
	if fetch.Cached(h.Paths.Cache(), u) == "" {
		t.Fatal("失敗した add でキャッシュが消えました")
	}
	// --exclude を付けてやり直しても、落とし直さない。成功したらキャッシュは消える。
	if err := h.Add(AddOptions{Input: u, ID: "go", Exclude: []string{"*Bold*"}}); err != nil {
		t.Fatal(err)
	}
	if hits != 1 {
		t.Fatalf("%d 回落としました", hits)
	}
	if fetch.Cached(h.Paths.Cache(), u) != "" {
		t.Fatal("add の後もキャッシュが残っています")
	}
	if _, err := os.Stat(h.Paths.Abs(h.manifest(t).Entries["go"].Original)); err != nil {
		t.Fatal(err)
	}
}

func TestAddSymlinkedDirectory(t *testing.T) {
	h := setup(t)
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "gofonts")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "Go-Regular.ttf"), testutil.GoRegular, 0o644)
	link := filepath.Join(tmp, "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}

	fonts, cleanup, err := h.PreviewFonts([]string{link})
	defer cleanup()
	if err != nil || len(fonts) != 1 {
		t.Fatalf("preview: fonts = %+v, err = %v", fonts, err)
	}

	if err := h.Add(AddOptions{Input: link, ID: "go-link"}); err != nil {
		t.Fatal(err)
	}
	e := h.manifest(t).Entries["go-link"]
	if strings.Join(e.Files, ",") != "Go-Regular.ttf" || e.Original != "sources/go-link/link" {
		t.Fatalf("entry = %+v", e)
	}
	if _, err := os.Stat(filepath.Join(h.Paths.Abs(e.Original), "Go-Regular.ttf")); err != nil {
		t.Fatal(err)
	}
}

func TestAddURLDropsUnusableCache(t *testing.T) {
	h := setup(t)
	body, _ := os.ReadFile(goZip(t, t.TempDir()))
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits <= 2 {
			w.Write([]byte("<html>メンテナンス中</html>")) // 200 で HTML を返す
			return
		}
		w.Write(body)
	}))
	defer srv.Close()
	u := srv.URL + "/GoFonts_v1.zip"

	// preview でも add でも、使えないファイルはキャッシュに残さない。
	_, cleanup, err := h.PreviewFonts([]string{u})
	cleanup()
	if err == nil {
		t.Fatal("HTML がプレビューできました")
	}
	if fetch.Cached(h.Paths.Cache(), u) != "" {
		t.Fatal("preview で使えないキャッシュが残っています")
	}
	if err := h.Add(AddOptions{Input: u, ID: "go"}); err == nil || !strings.Contains(err.Error(), "キャッシュを消しました") {
		t.Fatalf("err = %v", err)
	}
	if fetch.Cached(h.Paths.Cache(), u) != "" {
		t.Fatal("add で使えないキャッシュが残っています")
	}
	// やり直すと落とし直し、成功する。
	if err := h.Add(AddOptions{Input: u, ID: "go"}); err != nil {
		t.Fatal(err)
	}
	if hits != 3 {
		t.Fatalf("%d 回落としました", hits)
	}
}

func TestPreviewURLWithoutFontsDropsCache(t *testing.T) {
	h := setup(t)
	p := filepath.Join(t.TempDir(), "nofont.zip")
	testutil.Zip(t, p, map[string][]byte{"LICENSE": []byte("x")})
	body, _ := os.ReadFile(p)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(body) }))
	defer srv.Close()
	u := srv.URL + "/nofont.zip"

	fonts, cleanup, err := h.PreviewFonts([]string{u})
	cleanup()
	if err != nil || len(fonts) != 0 {
		t.Fatalf("fonts = %v, err = %v", fonts, err)
	}
	if fetch.Cached(h.Paths.Cache(), u) != "" {
		t.Fatal("フォントのない zip のキャッシュが残っています")
	}
}
