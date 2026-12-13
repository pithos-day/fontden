// Package preview はフォントを見比べるページを 127.0.0.1 で配信する。
package preview

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pithos-day/fontden/internal/sfnt"
)

//go:embed web
var webFS embed.FS

// Font はページに出す 1 つのフォントファイル。
type Font struct {
	ID       int         `json:"id"`
	Group    string      `json:"group"` // エントリの ID や、入力の名前
	File     string      `json:"file"`  // 入力の中の相対パス
	Family   string      `json:"family"`
	Style    string      `json:"style"`
	Format   string      `json:"format"`
	Variable bool        `json:"variable"`
	Features []string    `json:"features"`
	Axes     []sfnt.Axis `json:"axes"`
	// Guessed は機能の一覧をフォントから読めず、よく使うものを並べただけのとき true。
	Guessed bool   `json:"guessed"`
	Path    string `json:"-"`
}

var mimeTypes = map[string]string{
	".ttf": "font/ttf", ".otf": "font/otf", ".ttc": "font/collection", ".otc": "font/collection",
	".woff": "font/woff", ".woff2": "font/woff2",
}

// Server は preview の HTTP サーバー。
type Server struct {
	fonts []Font
	ln    net.Listener
	addr  string
}

// DefaultPort は preview の既定のポート。
// ポートを固定してページのオリジンを毎回同じにし、ブラウザに保存した設定を次の起動でも使えるようにする。
const DefaultPort = 12354

// fallbackPorts は、DefaultPort が使われていたときに続けて試すポートの数。
const fallbackPorts = 9

// Listen は 127.0.0.1 で待ち受ける。
// port が 0 なら DefaultPort から順に試し、すべて使われていれば空いているポートを使う。
// port を指定したときは、そのポートだけを使う。
func Listen(fonts []Font, port int) (*Server, error) {
	var ports []int
	if port != 0 {
		ports = []int{port}
	} else {
		for i := range fallbackPorts + 1 {
			ports = append(ports, DefaultPort+i)
		}
		ports = append(ports, 0)
	}
	var lastErr error
	for _, p := range ports {
		ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(p)))
		if err != nil {
			lastErr = err
			continue
		}
		return &Server{fonts: fonts, ln: ln, addr: ln.Addr().String()}, nil
	}
	return nil, lastErr
}

// Port は待ち受けているポート。
func (s *Server) Port() int {
	_, port, _ := net.SplitHostPort(s.addr)
	n, _ := strconv.Atoi(port)
	return n
}

// New は待ち受けずに Server を作る（テスト用）。
func New(fonts []Font, addr string) *Server { return &Server{fonts: fonts, addr: addr} }

// URL はページの URL。
func (s *Server) URL() string { return "http://" + s.addr + "/" }

// Serve はリクエストを受け付ける。
func (s *Server) Serve() error { return http.Serve(s.ln, s.Handler()) }

// Close は待ち受けをやめる。
func (s *Server) Close() error { return s.ln.Close() }

// Handler はページ・フォント一覧・フォントを返すハンドラー。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	web, _ := fs.Sub(webFS, "web")
	mux.Handle("GET /", http.FileServerFS(web))
	mux.HandleFunc("GET /api/fonts", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(s.fonts)
	})
	mux.HandleFunc("GET /font/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.Atoi(r.PathValue("id"))
		if err != nil || id < 0 || id >= len(s.fonts) {
			http.NotFound(w, r)
			return
		}
		f := s.fonts[id]
		if ct, ok := mimeTypes[strings.ToLower(filepath.Ext(f.Path))]; ok {
			w.Header().Set("Content-Type", ct)
		}
		http.ServeFile(w, r, f.Path)
	})
	return s.guard(mux)
}

// guard は、別のホスト名で来たリクエスト（DNS リバインディング）を断る。
func (s *Server) guard(h http.Handler) http.Handler {
	_, port, _ := net.SplitHostPort(s.addr)
	ok := map[string]bool{"127.0.0.1:" + port: true, "localhost:" + port: true}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !ok[r.Host] {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		// ポートが固定なので、/font/0 などの URL は起動ごとに別のフォントを指す。
		// ブラウザが前の起動のフォントを使わないよう、キャッシュさせない。
		w.Header().Set("Cache-Control", "no-store")
		h.ServeHTTP(w, r)
	})
}
