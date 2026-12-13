package fetch

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDownloadLimit(t *testing.T) {
	old := maxDownloadSize
	maxDownloadSize = 4
	t.Cleanup(func() { maxDownloadSize = old })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := strings.TrimPrefix(r.URL.Path, "/")
		if r.URL.Query().Get("chunked") != "" {
			w.(http.Flusher).Flush() // Content-Length を付けずに送る
		}
		w.Write([]byte(body))
	}))
	defer srv.Close()

	for _, u := range []string{"/1234", "/12345", "/12345?chunked=1"} {
		_, err := Download(srv.URL+u, t.TempDir(), io.Discard)
		tooBig := len(strings.Split(strings.TrimPrefix(u, "/"), "?")[0]) > 4
		if tooBig != (err != nil) {
			t.Fatalf("%s: err = %v", u, err)
		}
	}
}
