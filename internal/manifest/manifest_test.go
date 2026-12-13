package manifest

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveLoad(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "manifest.json")
	m, err := Load(p)
	if err != nil || len(m.Entries) != 0 {
		t.Fatalf("空のマニフェスト: %v", err)
	}
	m.Entries["a"] = &Entry{Source: Source{Type: SourceURL, Location: "https://example.com/a.zip"}, Files: []string{"a.ttf"}}
	if err := m.Save(p); err != nil {
		t.Fatal(err)
	}
	ents, _ := os.ReadDir(filepath.Dir(p))
	if len(ents) != 1 {
		t.Fatalf("一時ファイルが残っています: %v", ents)
	}
	m2, err := Load(p)
	if err != nil || m2.Entries["a"].Files[0] != "a.ttf" {
		t.Fatalf("load: %v", err)
	}
}

func TestValidID(t *testing.T) {
	for _, ok := range []string{"udev-gothic", "a1"} {
		if ValidID(ok) != nil {
			t.Error(ok)
		}
	}
	for _, ng := range []string{"", "A", "a_b", "a/b", "..", "a b"} {
		if ValidID(ng) == nil {
			t.Error(ng)
		}
	}
}

func TestLoadRejectsBadID(t *testing.T) {
	p := filepath.Join(t.TempDir(), "manifest.json")
	os.WriteFile(p, []byte(`{"version":1,"entries":{"..":{}}}`), 0o644)
	if _, err := Load(p); err == nil {
		t.Fatal("ID \"..\" が通りました")
	}
}
