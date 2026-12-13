// Package fetch は URL からファイルを落とし、add / preview が共有するキャッシュを扱う。
package fetch

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// IsURL は s が http / https の URL なら true を返す。
func IsURL(s string) bool {
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")
}

// Key は URL のキャッシュのキー（URL の SHA-256）。
func Key(u string) string {
	h := sha256.Sum256([]byte(u))
	return hex.EncodeToString(h[:])
}

// CacheDir は URL のキャッシュを置くディレクトリ。
func CacheDir(cacheRoot, u string) string { return filepath.Join(cacheRoot, Key(u)) }

// Cached はキャッシュにある URL のファイルのパスを返す。なければ "" を返す。
func Cached(cacheRoot, u string) string {
	dir := CacheDir(cacheRoot, u)
	ents, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range ents {
		if e.Type().IsRegular() && !strings.HasPrefix(e.Name(), ".") {
			return filepath.Join(dir, e.Name())
		}
	}
	return ""
}

var client = &http.Client{Timeout: 10 * time.Minute}

// Download は URL を dir に落とし、そのパスを返す。
// ファイル名は Content-Disposition か URL のパスから決める。
func Download(u, dir string, log io.Writer) (string, error) {
	orig, err := url.Parse(u)
	if err != nil {
		return "", err
	}
	resp, err := client.Get(u)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: %s", u, resp.Status)
	}
	name := fileName(resp, orig)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".download-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	fmt.Fprintf(log, "ダウンロード: %s\n", u)
	if _, err := io.Copy(tmp, resp.Body); err != nil {
		tmp.Close()
		return "", fmt.Errorf("%s を落とせません: %w", u, err)
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	out := filepath.Join(dir, name)
	if err := os.Rename(tmp.Name(), out); err != nil {
		return "", err
	}
	return out, nil
}

// fileName はレスポンスから保存するファイル名を決める。
func fileName(resp *http.Response, orig *url.URL) string {
	if cd := resp.Header.Get("Content-Disposition"); cd != "" {
		if _, params, err := mime.ParseMediaType(cd); err == nil {
			if n := safeName(params["filename"]); n != "" {
				return n
			}
		}
	}
	// 指定した URL、リダイレクト後の URL の順に、拡張子のある名前を探す。
	for _, u := range []*url.URL{orig, resp.Request.URL} {
		if n := safeName(path.Base(u.Path)); n != "" && path.Ext(n) != "" {
			return n
		}
	}
	for _, u := range []*url.URL{orig, resp.Request.URL} {
		if n := safeName(path.Base(u.Path)); n != "" {
			return n
		}
	}
	return "download"
}

// safeName はファイル名として使える名前にする。使えなければ空を返す。
// 先頭の - は、シェルでコマンドのオプションと取り違えられるので外す。
func safeName(n string) string {
	n = strings.TrimLeft(filepath.Base(strings.ReplaceAll(n, "\\", "/")), "-")
	if n == "." || n == ".." || n == "/" || n == "" || strings.HasPrefix(n, ".") {
		return ""
	}
	return n
}

// FetchToCache は URL をキャッシュに落とす。キャッシュにあればそれを返す。
func FetchToCache(cacheRoot, u string, log io.Writer) (string, error) {
	if p := Cached(cacheRoot, u); p != "" {
		fmt.Fprintf(log, "キャッシュを使います: %s\n", p)
		return p, nil
	}
	return Download(u, CacheDir(cacheRoot, u), log)
}

// Move は src を dst へ移す。別のファイルシステムならコピーしてから消す。
func Move(src, dst string) error {
	err := os.Rename(src, dst)
	if err == nil {
		return nil
	}
	var le *os.LinkError
	if !errors.As(err, &le) || !errors.Is(le.Err, syscall.EXDEV) {
		return err
	}
	if st, err := os.Stat(src); err == nil && st.IsDir() {
		if err := CopyDir(src, dst); err != nil {
			return err
		}
		return os.RemoveAll(src)
	}
	if err := CopyFile(src, dst); err != nil {
		return err
	}
	return os.Remove(src)
}

// CopyFile はファイルをコピーする。
func CopyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// CopyDir はディレクトリを再帰的にコピーする。通常ファイルとディレクトリ以外は飛ばす。
func CopyDir(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		switch {
		case d.IsDir():
			return os.MkdirAll(target, 0o755)
		case d.Type().IsRegular():
			return CopyFile(p, target)
		}
		return nil
	})
}

// SHA256 はファイルのハッシュを返す。
func SHA256(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// LinkOrCopy は src を dst にハードリンクする。できなければコピーする。
func LinkOrCopy(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.Link(src, dst); err == nil {
		return nil
	}
	return CopyFile(src, dst)
}
