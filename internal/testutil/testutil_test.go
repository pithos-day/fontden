package testutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWOFFReadable(t *testing.T) {
	RequireFontconfig(t)
	Setup(t)
	p := filepath.Join(t.TempDir(), "go.woff")
	os.WriteFile(p, WOFF(GoRegular), 0o644)
	out, err := exec.Command("fc-query", "--format", "%{family}|%{style}", p).Output()
	if err != nil || !strings.HasPrefix(string(out), "Go|Regular") {
		t.Fatalf("fc-query: %q %v", out, err)
	}
}

func TestIsolatedFcList(t *testing.T) {
	RequireFontconfig(t)
	Setup(t)
	out, err := exec.Command("fc-list").Output()
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(out)) != "" {
		t.Fatalf("テスト環境の fc-list が空ではありません: %s", out)
	}
}
