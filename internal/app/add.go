package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/pithos-day/fontden/internal/archive"
	"github.com/pithos-day/fontden/internal/fetch"
	"github.com/pithos-day/fontden/internal/fsutil"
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
	if err := validateLicenseOptions(o.License, o.LicenseFiles); err != nil {
		return err
	}
	if err := selection.ValidateGlobs(slices.Concat(o.Include, o.Exclude)); err != nil {
		return err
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
		for _, p := range a.Paths.EntryDirs(o.ID) {
			if _, err := os.Lstat(p); err == nil {
				return fmt.Errorf("%s が残っています。マニフェストに載っていないので、中身を確かめて手で消してください", p)
			}
		}
		if err := os.MkdirAll(a.Paths.Root(), 0o755); err != nil {
			return err
		}
		stageDir, err := os.MkdirTemp(a.Paths.Root(), ".stage-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(stageDir)

		entry, err := a.buildEntry(o, stageDir)
		if err != nil {
			return err
		}
		if err := a.commit(o.ID, stageDir); err != nil {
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

// buildEntry は一時ディレクトリ stageDir に source / fonts / licenses を組み立て、
// マニフェストに書くエントリを返す。
func (a *App) buildEntry(o AddOptions, stageDir string) (*manifest.Entry, error) {
	e := &manifest.Entry{AddedAt: a.Now().Format(time.RFC3339)}
	original, err := a.storeOriginal(o, filepath.Join(stageDir, "source"), e)
	if err != nil {
		return nil, err
	}

	// 中のフォントとライセンスを取り出す。
	files, err := archive.Open(original, filepath.Join(stageDir, "extract"))
	if err != nil {
		return nil, a.dropUnusableCache(o.Input, err)
	}
	fonts := archive.Fonts(files)
	if len(fonts) == 0 {
		return nil, a.dropUnusableCache(o.Input, errors.New("フォント（ttf / otf / ttc / otc / woff / woff2）が見つかりません"))
	}
	selected, err := a.selectFonts(fonts, o)
	if err != nil {
		return nil, err
	}

	isSingleURLFont := e.Source.Type == manifest.SourceURL && !archive.IsZip(original)
	e.Files, err = a.placeFonts(selected, filepath.Join(stageDir, "fonts"), isSingleURLFont)
	if err != nil {
		return nil, err
	}
	e.License, err = a.collectLicenses(o, files, filepath.Join(stageDir, "licenses"))
	if err != nil {
		return nil, err
	}
	return e, nil
}

// storeOriginal は元のファイルを手に入れて srcDir に保管し、そのパスを返す。
// e の Source と Original を埋める。
func (a *App) storeOriginal(o AddOptions, srcDir string, e *manifest.Entry) (string, error) {
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		return "", err
	}
	var original string
	switch {
	case fetch.IsURL(o.Input):
		e.Source = manifest.Source{Type: manifest.SourceURL, Location: o.Input}
		// いったんキャッシュに落とし、そこからコピーする。キャッシュは add が成功してから消すので、
		// 重複などで止まっても、--include / --exclude を付けてやり直すときに落とし直さない。
		cached, err := fetch.FetchToCache(a.Paths.Cache(), o.Input, a.Log)
		if err != nil {
			return "", err
		}
		original = filepath.Join(srcDir, filepath.Base(cached))
		if err := fsutil.LinkOrCopy(cached, original); err != nil {
			return "", err
		}
	default:
		st, err := os.Stat(o.Input)
		if err != nil {
			return "", err
		}
		original = filepath.Join(srcDir, filepath.Base(o.Input))
		if st.IsDir() {
			e.Source = manifest.Source{Type: manifest.SourceDir, Location: o.Input}
			if err := fsutil.CopyDir(o.Input, original); err != nil {
				return "", err
			}
		} else {
			e.Source = manifest.Source{Type: manifest.SourceFile, Location: o.Input}
			if err := fsutil.CopyFile(o.Input, original); err != nil {
				return "", err
			}
		}
	}
	if st, err := os.Stat(original); err == nil && st.Mode().IsRegular() {
		sum, err := fsutil.SHA256(original)
		if err != nil {
			return "", err
		}
		e.Source.SHA256 = sum
	}
	e.Original = a.Paths.Rel(filepath.Join(a.Paths.Sources(o.ID), filepath.Base(original)))
	return original, nil
}

// selectFonts は --include / --exclude と重複の規則で入れるフォントを選び、
// インストール済みのフォントと重ならないことを確かめる。
func (a *App) selectFonts(fonts []archive.File, o AddOptions) ([]selection.Candidate, error) {
	res, err := selection.Select(a.candidates(fonts, true), o.Include, o.Exclude)
	for _, l := range res.Log {
		a.logf("%s", l)
	}
	if err != nil {
		return nil, err
	}
	if len(res.Selected) == 0 {
		return nil, errors.New("入れるフォントが 1 つも残りませんでした（--include / --exclude を確かめてください）")
	}

	installed, err := a.Prober.List()
	if err != nil {
		return nil, err
	}
	if c := selection.Conflicts(res.Selected, installed); len(c) > 0 {
		return nil, fmt.Errorf("インストール済みのフォントと（ファミリー名, スタイル）が重なるので止めます:\n  %s",
			strings.Join(c, "\n  "))
	}
	return res.Selected, nil
}

// placeFonts はフォントを fontDir に平らに置き、置いた名前を返す。名前がぶつかったものだけ相対パスを保つ。
// isSingleURLFont なら、URL から落とした単体のフォントとして PostScript 名から名前を付ける。
func (a *App) placeFonts(selected []selection.Candidate, fontDir string, isSingleURLFont bool) ([]string, error) {
	baseNameCount := map[string]int{}
	for _, c := range selected {
		baseNameCount[path.Base(c.Rel)]++
	}
	var names []string
	for _, c := range selected {
		name := path.Base(c.Rel)
		if baseNameCount[name] > 1 {
			name = c.Rel
		}
		if isSingleURLFont {
			if n := psFileName(c.Path, name); n != name {
				a.logf("URL から付いた名前 %s の代わりに、PostScript 名から %s とします", name, n)
				name = n
			}
		}
		if err := fsutil.CopyFile(c.Path, filepath.Join(fontDir, filepath.FromSlash(name))); err != nil {
			return nil, err
		}
		names = append(names, name)
		a.logf("フォント: %s", name)
	}
	return names, nil
}

// collectLicenses はライセンスの SPDX 式を決め、本文のファイルを licDir に置く。
// --license-file がなければ、入力の中のライセンスらしいファイルを置く。
func (a *App) collectLicenses(o AddOptions, files []archive.File, licDir string) (manifest.License, error) {
	lic := manifest.License{ID: o.License, Files: []string{}}
	if o.License == "" {
		lic.ID = "NOASSERTION"
		a.logf("警告: --license がないので、ライセンスを NOASSERTION として記録します（fontden edit %s --license <SPDX式> で直せます）", o.ID)
	}
	if len(o.LicenseFiles) > 0 {
		names, err := copyLicenseFiles(o.LicenseFiles, licDir)
		if err != nil {
			return lic, err
		}
		for _, n := range names {
			lic.Files = append(lic.Files, a.licenseRel(o.ID, n))
		}
		return lic, nil
	}
	for _, f := range archive.Licenses(files) {
		if err := fsutil.CopyFile(f.Path, filepath.Join(licDir, filepath.FromSlash(f.Rel))); err != nil {
			return lic, err
		}
		lic.Files = append(lic.Files, a.licenseRel(o.ID, f.Rel))
		a.logf("ライセンスらしいファイルを保管: %s", f.Rel)
	}
	if len(lic.Files) == 0 {
		a.logf("警告: ライセンスのファイルが見つかりません（--license-file で指定できます）")
	}
	return lic, nil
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
		if err := fsutil.CopyFile(s, filepath.Join(dir, name)); err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, nil
}

// commit は組み立てたものを所定の場所へ移す。
func (a *App) commit(id, stageDir string) error {
	moves := [][2]string{
		{filepath.Join(stageDir, "source"), a.Paths.Sources(id)},
		{filepath.Join(stageDir, "fonts"), a.Paths.Fonts(id)},
		{filepath.Join(stageDir, "licenses"), a.Paths.Licenses(id)},
	}
	for _, mv := range moves {
		if _, err := os.Stat(mv[0]); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(mv[1]), 0o755); err != nil {
			a.rollback(id)
			return err
		}
		if err := fsutil.Move(mv[0], mv[1]); err != nil {
			a.rollback(id)
			return err
		}
	}
	return nil
}

// rollback はエントリのファイルを消す。
func (a *App) rollback(id string) {
	for _, p := range a.Paths.EntryDirs(id) {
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
