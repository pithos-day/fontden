package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/pithos-day/fontden/internal/archive"
	"github.com/pithos-day/fontden/internal/fetch"
	"github.com/pithos-day/fontden/internal/manifest"
	"github.com/pithos-day/fontden/internal/selection"
	"github.com/pithos-day/fontden/internal/sfnt"
)

// AddOptions は add の引数。
type AddOptions struct {
	Input        string // URL かローカルのパス
	ID           string
	License      string
	LicenseFiles []string
	Include      []string
	Exclude      []string
}

// Add はフォントを入れてマニフェストに記録する。
func (a *App) Add(o AddOptions) error {
	if o.ID == "" {
		return errors.New("--name は必須です")
	}
	if err := manifest.ValidID(o.ID); err != nil {
		return err
	}
	if o.License != "" {
		if err := validLicense(o.License); err != nil {
			return err
		}
	}
	if err := selection.ValidateGlobs(append(append([]string{}, o.Include...), o.Exclude...)); err != nil {
		return err
	}
	for _, lf := range o.LicenseFiles {
		if st, err := os.Stat(lf); err != nil || !st.Mode().IsRegular() {
			return fmt.Errorf("ライセンスファイル %s を読めません", lf)
		}
	}
	if !fetch.IsURL(o.Input) {
		abs, err := filepath.Abs(o.Input)
		if err != nil {
			return err
		}
		if _, err := os.Stat(abs); err != nil {
			return err
		}
		o.Input = abs
	}

	err := a.withManifest(func(m *manifest.Manifest) error {
		if _, ok := m.Entries[o.ID]; ok {
			return fmt.Errorf("ID %q はもう使われています", o.ID)
		}
		for _, p := range []string{a.Paths.Fonts(o.ID), a.Paths.Sources(o.ID), a.Paths.Licenses(o.ID)} {
			if _, err := os.Lstat(p); err == nil {
				return fmt.Errorf("%s が残っています。マニフェストに載っていないので、中身を確かめて手で消してください", p)
			}
		}
		if err := os.MkdirAll(a.Paths.Root(), 0o755); err != nil {
			return err
		}
		stage, err := os.MkdirTemp(a.Paths.Root(), ".stage-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(stage)

		entry, err := a.stage(o, stage)
		if err != nil {
			return err
		}
		if err := a.commit(o.ID, stage); err != nil {
			return err
		}
		m.Entries[o.ID] = entry
		if err := m.Save(a.Paths.Manifest()); err != nil {
			a.rollback(o.ID)
			return err
		}
		if fetch.IsURL(o.Input) {
			os.RemoveAll(fetch.CacheDir(a.Paths.Cache(), o.Input))
		}
		a.logf("%s を追加しました（%d ファイル）", o.ID, len(entry.Files))
		return nil
	})
	if err != nil {
		return err
	}
	a.refreshCache()
	return nil
}

// stage は一時ディレクトリに source / fonts / licenses を組み立てる。
func (a *App) stage(o AddOptions, stage string) (*manifest.Entry, error) {
	srcDir := filepath.Join(stage, "source")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		return nil, err
	}
	e := &manifest.Entry{AddedAt: a.Now().Format(time.RFC3339)}

	// 元のファイルを手に入れて保管する。
	var original string
	switch {
	case fetch.IsURL(o.Input):
		e.Source = manifest.Source{Type: manifest.SourceURL, Location: o.Input}
		// いったんキャッシュに落とし、そこからコピーする。キャッシュは add が成功してから消すので、
		// 重複などで止まっても、--include / --exclude を付けてやり直すときに落とし直さない。
		cached, err := fetch.FetchToCache(a.Paths.Cache(), o.Input, a.Log)
		if err != nil {
			return nil, err
		}
		original = filepath.Join(srcDir, filepath.Base(cached))
		if err := fetch.LinkOrCopy(cached, original); err != nil {
			return nil, err
		}
	default:
		st, err := os.Stat(o.Input)
		if err != nil {
			return nil, err
		}
		original = filepath.Join(srcDir, filepath.Base(o.Input))
		if st.IsDir() {
			e.Source = manifest.Source{Type: manifest.SourceDir, Location: o.Input}
			if err := fetch.CopyDir(o.Input, original); err != nil {
				return nil, err
			}
		} else {
			e.Source = manifest.Source{Type: manifest.SourceFile, Location: o.Input}
			if err := fetch.CopyFile(o.Input, original); err != nil {
				return nil, err
			}
		}
	}
	if st, err := os.Stat(original); err == nil && st.Mode().IsRegular() {
		sum, err := fetch.SHA256(original)
		if err != nil {
			return nil, err
		}
		e.Source.SHA256 = sum
	}
	e.Original = path.Join("sources", o.ID, filepath.Base(original))

	// 中のフォントとライセンスを取り出す。
	files, err := archive.Open(original, filepath.Join(stage, "extract"))
	if err != nil {
		return nil, err
	}
	fonts := archive.Fonts(files)
	if len(fonts) == 0 {
		return nil, errors.New("フォント（ttf / otf / ttc / otc / woff / woff2）が見つかりません")
	}
	var cands []selection.Candidate
	for _, f := range fonts {
		ps, err := a.Prober.Query(f.Path)
		if err != nil {
			a.logf("警告: %s を読めないので外します: %v", f.Rel, err)
			continue
		}
		cands = append(cands, selection.Candidate{Rel: f.Rel, Path: f.Path, Patterns: ps})
	}
	res, err := selection.Select(cands, o.Include, o.Exclude)
	for _, l := range res.Log {
		a.logf("%s", l)
	}
	if err != nil {
		return nil, err
	}
	if len(res.Selected) == 0 {
		return nil, errors.New("入れるフォントが 1 つも残りませんでした（--include / --exclude を確かめてください）")
	}

	// 既存のフォントとの重複を調べる。
	installed, err := a.Prober.List()
	if err != nil {
		return nil, err
	}
	if c := selection.Conflicts(res.Selected, installed); len(c) > 0 {
		return nil, fmt.Errorf("インストール済みのフォントと（ファミリー名, スタイル）が重なるので止めます:\n  %s",
			strings.Join(c, "\n  "))
	}

	// フォントを平らに置く。名前がぶつかったものだけ相対パスを保つ。
	// URL から落とした単体のフォントは、PostScript 名から名前を付ける。
	fontDir := filepath.Join(stage, "fonts")
	urlFont := e.Source.Type == manifest.SourceURL && !archive.IsZip(original)
	count := map[string]int{}
	for _, c := range res.Selected {
		count[path.Base(c.Rel)]++
	}
	for _, c := range res.Selected {
		name := path.Base(c.Rel)
		if count[name] > 1 {
			name = c.Rel
		}
		if urlFont {
			if n := psFileName(c.Path, name); n != name {
				a.logf("URL から付いた名前 %s の代わりに、PostScript 名から %s とします", name, n)
				name = n
			}
		}
		if err := fetch.CopyFile(c.Path, filepath.Join(fontDir, filepath.FromSlash(name))); err != nil {
			return nil, err
		}
		e.Files = append(e.Files, name)
		a.logf("フォント: %s", name)
	}

	// ライセンス。
	if o.License == "" {
		e.License.ID = "NOASSERTION"
		a.logf("警告: --license がないので、ライセンスを NOASSERTION として記録します（fontden edit %s --license <SPDX式> で直せます）", o.ID)
	} else {
		e.License.ID = o.License
	}
	licDir := filepath.Join(stage, "licenses")
	if len(o.LicenseFiles) > 0 {
		names, err := copyLicenseFiles(o.LicenseFiles, licDir)
		if err != nil {
			return nil, err
		}
		for _, n := range names {
			e.License.Files = append(e.License.Files, path.Join("licenses", o.ID, n))
		}
	} else {
		for _, f := range archive.Licenses(files) {
			if err := fetch.CopyFile(f.Path, filepath.Join(licDir, filepath.FromSlash(f.Rel))); err != nil {
				return nil, err
			}
			e.License.Files = append(e.License.Files, path.Join("licenses", o.ID, f.Rel))
			a.logf("ライセンスらしいファイルを保管: %s", f.Rel)
		}
		if len(e.License.Files) == 0 {
			a.logf("警告: ライセンスのファイルが見つかりません（--license-file で指定できます）")
		}
	}
	if e.License.Files == nil {
		e.License.Files = []string{}
	}
	return e, nil
}

// copyLicenseFiles はライセンスファイルを dir に置き、置いた名前を返す。
func copyLicenseFiles(srcs []string, dir string) ([]string, error) {
	var names []string
	used := map[string]bool{}
	for _, s := range srcs {
		name := filepath.Base(s)
		if used[name] {
			return nil, fmt.Errorf("--license-file に同じ名前のファイル %s が複数あります", name)
		}
		used[name] = true
		if err := fetch.CopyFile(s, filepath.Join(dir, name)); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, nil
}

// commit は組み立てたものを所定の場所へ移す。
func (a *App) commit(id, stage string) error {
	moves := [][2]string{
		{filepath.Join(stage, "source"), a.Paths.Sources(id)},
		{filepath.Join(stage, "fonts"), a.Paths.Fonts(id)},
		{filepath.Join(stage, "licenses"), a.Paths.Licenses(id)},
	}
	for _, mv := range moves {
		if _, err := os.Stat(mv[0]); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(mv[1]), 0o755); err != nil {
			a.rollback(id)
			return err
		}
		if err := fetch.Move(mv[0], mv[1]); err != nil {
			a.rollback(id)
			return err
		}
	}
	return nil
}

// rollback はエントリのファイルを消す。
func (a *App) rollback(id string) {
	for _, p := range []string{a.Paths.Fonts(id), a.Paths.Sources(id), a.Paths.Licenses(id)} {
		os.RemoveAll(p)
	}
}

// psFileName は、フォントの PostScript 名に元の拡張子を付けた名前を返す。
// URL の末尾は Google Fonts（fonts.gstatic.com）のように意味のない文字列のことがあるので、
// URL から落とした単体のフォントに使う。PostScript 名が読めなければ fallback を返す。
func psFileName(p, fallback string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return fallback
	}
	// PostScript 名に使える文字（ASCII の 33〜126 から [](){}<>/% を除く）だけを残す。
	// \ もパスの区切りになりうるので外す。
	n := strings.Map(func(r rune) rune {
		if r < 33 || r > 126 || strings.ContainsRune(`[](){}<>/%\`, r) {
			return -1
		}
		return r
	}, sfnt.PostScriptName(b))
	n = strings.TrimLeft(n, "-.")
	if n == "" {
		return fallback
	}
	return n + path.Ext(fallback)
}
