package app

import (
	"fmt"
	"path/filepath"
	"sort"

	"github.com/pithos-day/fontden/internal/manifest"
	"github.com/pithos-day/fontden/internal/xbps"
)

// Orphans は、fontconfig が見るフォントのうち、マニフェストにも xbps のパッケージにも
// 載っていないファイルを一覧にする。消しはしない。
func (a *App) Orphans() error {
	m, err := manifest.Load(a.Paths.Manifest())
	if err != nil {
		return err
	}
	known := map[string]bool{}
	for _, id := range m.IDs() {
		for _, f := range m.Entries[id].Files {
			known[filepath.Join(a.Paths.Fonts(id), filepath.FromSlash(f))] = true
		}
	}
	db := a.XbpsDB
	if db == "" {
		db = xbps.DefaultDB
	}
	owned, err := xbps.OwnedFiles(db)
	if err != nil {
		return fmt.Errorf("xbps のデータベース %s を読めません: %w", db, err)
	}
	ps, err := a.Prober.List()
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	var orphans []string
	for _, p := range ps {
		f := p.File
		if seen[f] {
			continue
		}
		seen[f] = true
		if known[f] || owned[f] {
			continue
		}
		if resolved, err := filepath.EvalSymlinks(f); err == nil && (known[resolved] || owned[resolved]) {
			continue
		}
		orphans = append(orphans, f)
	}
	sort.Strings(orphans)
	for _, f := range orphans {
		fmt.Fprintln(a.Out, f)
	}
	return nil
}
