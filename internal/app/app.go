// Package app は fontden の各コマンドを実装する。
package app

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/pithos-day/fontden/internal/archive"
	"github.com/pithos-day/fontden/internal/fc"
	"github.com/pithos-day/fontden/internal/fetch"
	"github.com/pithos-day/fontden/internal/manifest"
	"github.com/pithos-day/fontden/internal/paths"
	"github.com/pithos-day/fontden/internal/selection"
)

// App はコマンドの実行に必要なものをまとめる。テストでは差し替える。
type App struct {
	Paths  paths.Paths
	Prober fc.Prober
	Out    io.Writer // コマンドの結果（list・orphans）
	Log    io.Writer // 進み具合やログ
	Now    func() time.Time
	// XbpsDB は xbps のデータベースのディレクトリ。空なら /var/db/xbps。
	XbpsDB string
	// FcCache は add / remove / edit のあとに呼ぶ。dir は fonts/fontden。
	FcCache func(dir string) error
}

func (a *App) logf(format string, args ...any) { fmt.Fprintf(a.Log, format+"\n", args...) }

var licensePattern = regexp.MustCompile(`^[A-Za-z0-9.\-+:() ]+$`)

// validLicense は SPDX 式の文字種を確かめる。
func validLicense(expr string) error {
	if !licensePattern.MatchString(expr) {
		return fmt.Errorf("ライセンス %q は SPDX 式として使えない文字を含んでいます（独自ライセンスは LicenseRef-<名前> と書きます）", expr)
	}
	return nil
}

// validateLicenseOptions は --license と --license-file を確かめる。
func validateLicenseOptions(license string, licenseFiles []string) error {
	if license != "" {
		if err := validLicense(license); err != nil {
			return err
		}
	}
	for _, lf := range licenseFiles {
		if st, err := os.Stat(lf); err != nil || !st.Mode().IsRegular() {
			return fmt.Errorf("ライセンスファイル %s を読めません", lf)
		}
	}
	return nil
}

// candidates は fontconfig で読めるフォントを選択の候補にする。
// 読めないものは外し、warn なら警告を出す。
func (a *App) candidates(files []archive.File, warn bool) []selection.Candidate {
	var cands []selection.Candidate
	for _, f := range files {
		ps, err := a.Prober.Query(f.Path)
		if err != nil {
			if warn {
				a.logf("警告: %s を読めないので外します: %v", f.Rel, err)
			}
			continue
		}
		cands = append(cands, selection.Candidate{Rel: f.Rel, Path: f.Path, Patterns: ps})
	}
	return cands
}

// licenseRel は、エントリのライセンスのファイル（/ 区切りの相対パス）をマニフェストに書く形にする。
func (a *App) licenseRel(id, rel string) string {
	return a.Paths.Rel(filepath.Join(a.Paths.Licenses(id), filepath.FromSlash(rel)))
}

// withManifest はロックを取ってマニフェストを読み、fn を呼ぶ。
func (a *App) withManifest(fn func(m *manifest.Manifest) error) error {
	unlock, err := manifest.Lock(a.Paths.Lock())
	if err != nil {
		return err
	}
	defer unlock()
	m, err := manifest.Load(a.Paths.Manifest())
	if err != nil {
		return err
	}
	return fn(m)
}

func (a *App) refreshCache() {
	if a.FcCache == nil {
		return
	}
	a.logf("fc-cache %s", a.Paths.FontsRoot())
	if err := a.FcCache(a.Paths.FontsRoot()); err != nil {
		a.logf("警告: fc-cache に失敗しました: %v", err)
	}
}

// dropUnusableCache は、URL から落としたファイルからフォントを取り出せなかったとき、
// そのキャッシュを消して err に一言添える。残すと、やり直しても同じファイルを使い続けてしまう。
// input が URL でなければ err をそのまま返す。
func (a *App) dropUnusableCache(input string, err error) error {
	if !fetch.IsURL(input) {
		return err
	}
	if rmErr := os.RemoveAll(fetch.CacheDir(a.Paths.Cache(), input)); rmErr != nil {
		a.logf("警告: キャッシュを消せません: %v", rmErr)
		return err
	}
	return fmt.Errorf("%w\n落としたファイルからフォントを取り出せないので、キャッシュを消しました。URL を確かめてください", err)
}
