package app

import (
	"errors"
	"fmt"
	"os"
	"path"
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
		for _, p := range []string{a.Paths.Fonts(id), a.Paths.Sources(id), a.Paths.Licenses(id)} {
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
	if o.License != "" {
		if err := validLicense(o.License); err != nil {
			return err
		}
	}
	for _, lf := range o.LicenseFiles {
		if st, err := os.Stat(lf); err != nil || !st.Mode().IsRegular() {
			return fmt.Errorf("ライセンスファイル %s を読めません", lf)
		}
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
		var backup string
		if len(o.LicenseFiles) > 0 {
			stage, err := os.MkdirTemp(a.Paths.Root(), ".stage-")
			if err != nil {
				return err
			}
			defer os.RemoveAll(stage)
			newDir := filepath.Join(stage, "licenses")
			names, err := copyLicenseFiles(o.LicenseFiles, newDir)
			if err != nil {
				return err
			}
			// 古いライセンスを退避してから入れ替える。
			dir := a.Paths.Licenses(o.ID)
			if _, err := os.Stat(dir); err == nil {
				backup = filepath.Join(stage, "old")
				if err := os.Rename(dir, backup); err != nil {
					return err
				}
			}
			if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
				return err
			}
			if err := os.Rename(newDir, dir); err != nil {
				if backup != "" {
					os.Rename(backup, dir)
				}
				return err
			}
			e.License.Files = nil
			for _, n := range names {
				e.License.Files = append(e.License.Files, path.Join("licenses", o.ID, n))
				a.logf("ライセンスファイル: %s", n)
			}
		}
		if err := m.Save(a.Paths.Manifest()); err != nil {
			if backup != "" {
				dir := a.Paths.Licenses(o.ID)
				os.RemoveAll(dir)
				os.Rename(backup, dir)
			}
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
