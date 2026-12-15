package app

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/pithos-day/fontden/internal/archive"
	"github.com/pithos-day/fontden/internal/fetch"
	"github.com/pithos-day/fontden/internal/manifest"
	"github.com/pithos-day/fontden/internal/preview"
	"github.com/pithos-day/fontden/internal/selection"
	"github.com/pithos-day/fontden/internal/sfnt"
)

// woff2 などで機能を読めないときに出す、よく使う機能。
var commonFeatures = []string{
	"calt", "case", "dlig", "frac", "kern", "liga", "lnum", "onum", "palt", "pnum",
	"salt", "smcp", "ss01", "ss02", "ss03", "ss04", "ss05", "tnum", "zero",
}

// Preview はフォントを見比べるページを開き、Ctrl-C まで配信する。
// port が 0 なら preview.DefaultPort を使う。
func (a *App) Preview(args []string, open bool, port int) error {
	fonts, cleanup, err := a.PreviewFonts(args)
	defer cleanup()
	if err != nil {
		return err
	}
	if len(fonts) == 0 {
		return errors.New("プレビューするフォントがありません")
	}
	srv, err := preview.Listen(fonts, port)
	if err != nil {
		return err
	}
	defer srv.Close()
	if port == 0 && srv.Port() != preview.DefaultPort {
		a.logf("警告: ポート %d が使われているので %d を使います。ページで保存した設定は引き継がれません", preview.DefaultPort, srv.Port())
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve() }()
	a.logf("%d ファイルをプレビューしています: %s", len(fonts), srv.URL())
	a.logf("Ctrl-C で終了します")
	if open {
		cmd := exec.Command("xdg-open", srv.URL())
		if err := cmd.Start(); err != nil {
			a.logf("警告: xdg-open を起動できません: %v", err)
		} else {
			go cmd.Wait()
		}
	}
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)
	select {
	case <-sig:
		return nil
	case err := <-errc:
		return err
	}
}

// PreviewFonts は preview の引数からフォントの一覧を作る。
// 返した cleanup で、zip を展開した一時ディレクトリを消す。
func (a *App) PreviewFonts(args []string) ([]preview.Font, func(), error) {
	var tmps []string
	cleanup := func() {
		for _, t := range tmps {
			os.RemoveAll(t)
		}
	}
	m, err := manifest.Load(a.Paths.Manifest())
	if err != nil {
		return nil, cleanup, err
	}
	if len(args) == 0 {
		args = m.IDs()
		if len(args) == 0 {
			return nil, cleanup, errors.New("エントリがありません。URL かパスを指定してください")
		}
	}
	track := func(tmp string) { tmps = append(tmps, tmp) }
	var fonts []preview.Font
	for _, arg := range args {
		var group string
		var files []archive.File
		if e, ok := m.Entries[arg]; ok {
			group, files = arg, a.entryFonts(arg, e)
		} else if group, files, err = a.inputFonts(arg, track); err != nil {
			return nil, cleanup, err
		}
		for _, f := range files {
			fonts = append(fonts, a.describe(len(fonts), group, f))
		}
	}
	return fonts, cleanup, nil
}

// entryFonts はエントリに入っているフォントを返す。
func (a *App) entryFonts(id string, e *manifest.Entry) []archive.File {
	var files []archive.File
	for _, f := range e.Files {
		files = append(files, archive.File{Rel: f, Path: filepath.Join(a.Paths.Fonts(id), filepath.FromSlash(f))})
	}
	return files
}

// inputFonts は URL かパスの入力からフォントを取り出し、グループ名とともに返す。
// zip を展開した一時ディレクトリは track に渡す。
func (a *App) inputFonts(arg string, track func(tmp string)) (string, []archive.File, error) {
	p := arg
	if fetch.IsURL(arg) {
		cached, err := fetch.FetchToCache(a.Paths.Cache(), arg, a.Log)
		if err != nil {
			return "", nil, err
		}
		p = cached
	} else if _, err := os.Stat(p); err != nil {
		return "", nil, fmt.Errorf("%s はエントリの ID でも、読めるパスでもありません", arg)
	}
	tmp, err := os.MkdirTemp("", "fontden-preview-")
	if err != nil {
		return "", nil, err
	}
	track(tmp)
	all, err := archive.Open(p, tmp)
	if err != nil {
		return "", nil, a.dropUnusableCache(arg, err)
	}
	fonts := archive.Fonts(all)
	if len(fonts) == 0 {
		// ほかの引数のフォントは見せたいので止めず、警告だけ出す。
		a.logf("警告: %v", a.dropUnusableCache(arg, fmt.Errorf("%s にフォントが見つかりません", arg)))
	}
	return filepath.Base(p), a.previewSelect(fonts), nil
}

// previewSelect は add と同じ規則で重複を除く。選べないときはすべて出す。
func (a *App) previewSelect(files []archive.File) []archive.File {
	res, err := selection.Select(a.candidates(files, false), nil, nil)
	if err != nil {
		return files
	}
	var out []archive.File
	for _, c := range res.Selected {
		out = append(out, archive.File{Rel: c.Rel, Path: c.Path})
	}
	return out
}

func (a *App) describe(index int, group string, f archive.File) preview.Font {
	pf := preview.Font{
		ID: index, Group: group, File: f.Rel, Path: f.Path,
		Format:   strings.TrimPrefix(strings.ToLower(path.Ext(f.Rel)), "."),
		Family:   strings.TrimSuffix(path.Base(f.Rel), path.Ext(f.Rel)),
		Features: []string{}, Axes: []sfnt.Axis{},
	}
	if ps, err := a.Prober.Query(f.Path); err == nil && len(ps) > 0 {
		p := ps[0]
		if len(p.Families) > 0 {
			pf.Family = p.Families[0]
		}
		if len(p.Styles) > 0 {
			pf.Style = p.Styles[0]
		}
		for _, q := range ps {
			pf.Variable = pf.Variable || q.Variable
		}
	}
	b, err := os.ReadFile(f.Path)
	if err == nil {
		if info, err := sfnt.Parse(b); err == nil {
			if info.Features != nil {
				pf.Features = info.Features
			}
			if info.Axes != nil {
				pf.Axes = info.Axes
			}
		} else {
			pf.Features = commonFeatures
			pf.Guessed = true
		}
	}
	return pf
}
