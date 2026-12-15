package preview

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func get(t *testing.T, h http.Handler, host, path string) *http.Response {
	t.Helper()
	r := httptest.NewRequest("GET", path, nil)
	r.Host = host
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Result()
}

func TestHandler(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.woff2")
	os.WriteFile(p, []byte("wOF2"), 0o644)
	s := New([]Font{{ID: 0, File: "a.woff2", Path: p}}, "127.0.0.1:4321")
	h := s.Handler()
	host := "127.0.0.1:4321"

	res := get(t, h, host, "/")
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != 200 || !strings.Contains(string(body), "app.js") {
		t.Fatalf("/: %d", res.StatusCode)
	}
	// 外部のリソースを読まない。
	for _, f := range []string{"/", "/app.js", "/theme.js", "/style.css"} {
		b, _ := io.ReadAll(get(t, h, host, f).Body)
		if strings.Contains(string(b), "http://") || strings.Contains(string(b), "https://") || strings.Contains(string(b), "//cdn") {
			t.Errorf("%s が外部の URL を含んでいます", f)
		}
	}

	res = get(t, h, host, "/api/fonts")
	var fonts []map[string]any
	if err := json.NewDecoder(res.Body).Decode(&fonts); err != nil || len(fonts) != 1 || fonts[0]["file"] != "a.woff2" {
		t.Fatalf("/api/fonts: %v %v", err, fonts)
	}
	if _, ok := fonts[0]["Path"]; ok {
		t.Fatal("ディスク上のパスを出しています")
	}

	res = get(t, h, host, "/font/0")
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "font/woff2" {
		t.Fatalf("/font/0: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	if cc := res.Header.Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("/font/0: Cache-Control = %q", cc)
	}
	for _, path := range []string{"/font/1", "/font/-1", "/font/x"} {
		if get(t, h, host, path).StatusCode != 404 {
			t.Errorf("%s が 404 になりません", path)
		}
	}
	if get(t, h, "evil.example:4321", "/api/fonts").StatusCode != 403 {
		t.Fatal("別のホスト名を断っていません")
	}
}

func TestListenFallsBackFromDefaultPort(t *testing.T) {
	// 既定のポートを先に取っておき、次のポートへ逃げることを確かめる。
	busy, err := net.Listen("tcp", "127.0.0.1:12354")
	if err != nil {
		t.Skipf("ポート 12354 を取れません: %v", err)
	}
	defer busy.Close()

	s, err := Listen(nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.Port() == DefaultPort || s.Port() == 0 {
		t.Fatalf("port = %d", s.Port())
	}
	if !strings.HasPrefix(s.URL(), "http://127.0.0.1:") {
		t.Fatalf("url = %s", s.URL())
	}

	// ポートを指定したときは、逃げずにエラーにする。
	if s2, err := Listen(nil, DefaultPort); err == nil {
		s2.Close()
		t.Fatal("使われているポートで待ち受けました")
	}
}
