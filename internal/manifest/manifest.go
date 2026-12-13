// Package manifest は fontden のマニフェスト（manifest.json）を読み書きする。
package manifest

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"syscall"
)

// Version はマニフェストの形式のバージョン。
const Version = 1

// Source の type。
const (
	SourceURL  = "url"
	SourceFile = "file"
	SourceDir  = "dir"
)

// Manifest はマニフェスト全体。
type Manifest struct {
	Version int               `json:"version"`
	Entries map[string]*Entry `json:"entries"`
}

// Entry は 1 回の add で入れたフォントの記録。
type Entry struct {
	Source   Source   `json:"source"`
	Original string   `json:"original"`
	License  License  `json:"license"`
	AddedAt  string   `json:"added_at"`
	Files    []string `json:"files"`
}

// Source はフォントの出どころ。
type Source struct {
	Type     string `json:"type"`
	Location string `json:"location"`
	SHA256   string `json:"sha256,omitempty"`
}

// License はライセンスの SPDX 式と、保管した本文のファイル。
type License struct {
	ID    string   `json:"id"`
	Files []string `json:"files"`
}

var idPattern = regexp.MustCompile(`^[a-z0-9-]+$`)

// ValidID は ID が [a-z0-9-]+ に合っていれば nil を返す。
func ValidID(id string) error {
	if !idPattern.MatchString(id) {
		return fmt.Errorf("ID %q は使えません（使えるのは a-z・0-9・- だけです）", id)
	}
	return nil
}

// New は空のマニフェストを返す。
func New() *Manifest { return &Manifest{Version: Version, Entries: map[string]*Entry{}} }

// Load はマニフェストを読む。ファイルがなければ空のマニフェストを返す。
func Load(path string) (*Manifest, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return New(), nil
	}
	if err != nil {
		return nil, err
	}
	m := New()
	if err := json.Unmarshal(b, m); err != nil {
		return nil, fmt.Errorf("%s を読めません: %w", path, err)
	}
	if m.Version != Version {
		return nil, fmt.Errorf("%s のバージョン %d には対応していません", path, m.Version)
	}
	if m.Entries == nil {
		m.Entries = map[string]*Entry{}
	}
	for id := range m.Entries {
		// ID はパスの一部になるので、手で書き換えたマニフェストでも外へ出ないようにする。
		if err := ValidID(id); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	return m, nil
}

// Save はマニフェストを、同じディレクトリの一時ファイルに書いてから rename する。
func (m *Manifest) Save(path string) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".manifest-*.json")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp) // rename に成功していれば何もしない
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	// rename をディスクに確定させる。
	if d, err := os.Open(dir); err == nil {
		d.Sync()
		d.Close()
	}
	return nil
}

// IDs は ID を辞書順で返す。
func (m *Manifest) IDs() []string {
	ids := make([]string, 0, len(m.Entries))
	for id := range m.Entries {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// Lock はロックファイルを排他ロックする。返した関数でロックを外す。
func Lock(path string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		f.Close()
		return nil, err
	}
	return func() {
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
	}, nil
}
