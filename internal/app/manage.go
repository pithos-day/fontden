package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"text/tabwriter"

	"github.com/pithos-day/fontden/internal/manifest"
)

// Remove はエントリのフォント・元ファイル・ライセンスとマニフェストの記録を消す。
func (a *App) Remove(id string) error {
	err := a.withManifest(func(m *manifest.Manifest) error {
		e, ok := m.Entries[id]
		if !ok {
			return fmt.Errorf("ID %q はマニフェストにありません", id)
		}
		// ファイルを先に消す。途中で止まっても、もう一度 remove すれば消し切れる。
		for _, p := range a.Paths.EntryDirs(id) {
			if err := os.RemoveAll(p); err != nil {
				return err
			}
		}
		delete(m.Entries, id)
		if err := m.Save(a.Paths.Manifest()); err != nil {
			return err
		}
		a.logf("%s を消しました（フォント %d ファイル）", id, len(e.Files))
		return nil
	})
	if err != nil {
		return err
	}
	a.refreshCache()
	return nil
}

// EditOptions は edit の引数。
type EditOptions struct {
	ID           string
	License      string
	LicenseFiles []string
}

// Edit はエントリのライセンスを変える。--license-file は既存のファイルを置き換える。
func (a *App) Edit(o EditOptions) error {
	if o.License == "" && len(o.LicenseFiles) == 0 {
		return errors.New("--license か --license-file を指定してください")
	}
	if err := validateLicenseOptions(o.License, o.LicenseFiles); err != nil {
		return err
	}
	err := a.withManifest(func(m *manifest.Manifest) error {
		e, ok := m.Entries[o.ID]
		if !ok {
			return fmt.Errorf("ID %q はマニフェストにありません", o.ID)
		}
		if o.License != "" {
			a.logf("ライセンス: %s → %s", e.License.ID, o.License)
			e.License.ID = o.License
		}
		restore := func() {}
		if len(o.LicenseFiles) > 0 {
			stageDir, err := os.MkdirTemp(a.Paths.Root(), ".stage-")
			if err != nil {
				return err
			}
			defer os.RemoveAll(stageDir)
			var names []string
			names, restore, err = a.replaceLicenseDir(o.ID, o.LicenseFiles, stageDir)
			if err != nil {
				return err
			}
			e.License.Files = nil
			for _, n := range names {
				e.License.Files = append(e.License.Files, a.licenseRel(o.ID, n))
				a.logf("ライセンスファイル: %s", n)
			}
		}
		if err := m.Save(a.Paths.Manifest()); err != nil {
			restore()
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	a.refreshCache()
	return nil
}

// replaceLicenseDir はエントリのライセンスのディレクトリを licenseFiles で置き換え、置いた名前を返す。
// 古いディレクトリは stageDir に退避する。返した restore で古いものに戻せる。
func (a *App) replaceLicenseDir(id string, licenseFiles []string, stageDir string) (names []string, restore func(), err error) {
	restore = func() {}
	newDir := filepath.Join(stageDir, "licenses")
	names, err = copyLicenseFiles(licenseFiles, newDir)
	if err != nil {
		return nil, restore, err
	}
	dir := a.Paths.Licenses(id)
	backup := ""
	if _, err := os.Stat(dir); err == nil {
		backup = filepath.Join(stageDir, "old")
		if err := os.Rename(dir, backup); err != nil {
			return nil, restore, err
		}
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return nil, restore, err
	}
	if err := os.Rename(newDir, dir); err != nil {
		if backup != "" {
			os.Rename(backup, dir)
		}
		return nil, restore, err
	}
	if backup != "" {
		restore = func() {
			os.RemoveAll(dir)
			os.Rename(backup, dir)
		}
	}
	return names, restore, nil
}

// List はエントリを一覧にする。
func (a *App) List() error {
	m, err := manifest.Load(a.Paths.Manifest())
	if err != nil {
		return err
	}
	if len(m.Entries) == 0 {
		a.logf("エントリはありません")
		return nil
	}
	w := tabwriter.NewWriter(a.Out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tLICENSE\tFILES\tADDED\tSOURCE")
	for _, id := range m.IDs() {
		e := m.Entries[id]
		added := e.AddedAt
		if len(added) >= 10 {
			added = added[:10]
		}
		fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%s\n", id, e.License.ID, len(e.Files), added, e.Source.Location)
	}
	return w.Flush()
}
