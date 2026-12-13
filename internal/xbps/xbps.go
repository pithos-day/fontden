// Package xbps は xbps のパッケージが持っているファイルを調べる。
//
// xbps-query -o を 1 ファイルずつ呼ぶと遅いので、/var/db/xbps/.*-files.plist をまとめて読む。
package xbps

import (
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// DefaultDB は xbps のデータベースのディレクトリ。
const DefaultDB = "/var/db/xbps"

// owned として数える plist の配列。
var ownedKeys = map[string]bool{"files": true, "links": true, "conf_files": true}

// OwnedFiles は、インストール済みのパッケージが持っているファイルのパスの集合を返す。
func OwnedFiles(db string) (map[string]bool, error) {
	plists, err := filepath.Glob(filepath.Join(db, ".*-files.plist"))
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	var mu sync.Mutex
	var firstErr error
	jobs := make(chan string)
	var wg sync.WaitGroup
	for range runtime.NumCPU() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range jobs {
				files, err := parseFile(p)
				mu.Lock()
				if err != nil && firstErr == nil {
					firstErr = err
				}
				for _, f := range files {
					out[f] = true
				}
				mu.Unlock()
			}
		}()
	}
	for _, p := range plists {
		jobs <- p
	}
	close(jobs)
	wg.Wait()
	return out, firstErr
}

func parseFile(p string) ([]string, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Parse(f)
}

// Parse は files.plist を読み、files / links / conf_files にあるパスを返す。
//
// 形はおおよそ次のとおり:
//
//	<dict><key>files</key><array><dict><key>file</key><string>/usr/...</string>...</dict></array>...</dict>
func Parse(r io.Reader) ([]string, error) {
	dec := xml.NewDecoder(r)
	var (
		out      []string
		depth    int    // dict / array の深さ
		section  string // いま中にいるトップレベルの配列（files など）
		lastKey  string
		inKey    bool
		inString bool
		text     strings.Builder
	)
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return out, nil
		}
		if err != nil {
			return out, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "dict", "array":
				depth++
				if depth == 2 && t.Name.Local == "array" {
					section = lastKey
				}
			case "key":
				inKey = true
				text.Reset()
			case "string":
				inString = true
				text.Reset()
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "dict", "array":
				if depth == 2 {
					section = ""
				}
				depth--
			case "key":
				inKey = false
				lastKey = text.String()
			case "string":
				inString = false
				if depth == 3 && lastKey == "file" && ownedKeys[section] {
					out = append(out, text.String())
				}
			}
		case xml.CharData:
			if inKey || inString {
				text.Write(t)
			}
		}
	}
}
