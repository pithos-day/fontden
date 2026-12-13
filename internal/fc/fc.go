// Package fc は fontconfig のコマンド（fc-query / fc-list / fc-cache）を呼ぶ。
package fc

import (
	"bytes"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// Pattern は fontconfig が返す 1 つのフォントのパターン。
// TTC や可変フォントでは 1 ファイルから複数のパターンが出る。
type Pattern struct {
	File     string
	Index    int
	Variable bool
	Families []string // 全言語の名前
	Styles   []string
}

// Name は（ファミリー名, スタイル）の組を正規化した文字列。
type Name struct{ Family, Style string }

func (n Name) String() string { return n.Family + " / " + n.Style }

func norm(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// Names はパターンの（ファミリー名, スタイル）の組をすべて返す。
// スタイルが空のもの（可変フォントの全体を表すパターン）は返さない。
func (p Pattern) Names() []Name {
	var out []Name
	for _, f := range p.Families {
		for _, s := range p.Styles {
			if norm(f) == "" || norm(s) == "" {
				continue
			}
			out = append(out, Name{norm(f), norm(s)})
		}
	}
	return out
}

// Display は表示用の名前（最初のファミリー名とスタイル）を返す。
func (p Pattern) Display() string {
	f, s := "", ""
	if len(p.Families) > 0 {
		f = p.Families[0]
	}
	if len(p.Styles) > 0 {
		s = p.Styles[0]
	}
	if s == "" {
		return f
	}
	return f + " " + s
}

const (
	us = "\x1f" // 配列の要素の区切り
	rs = "\x1e" // 項目の区切り
)

// format は file・index・variable・family・style を 1 行で出す fc の書式。
var format = "%{file}" + rs + "%{index}" + rs + "%{variable}" + rs +
	"%{[]family{%{family}" + us + "}}" + rs + "%{[]style{%{style}" + us + "}}\n"

func parse(out []byte) []Pattern {
	var ps []Pattern
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Split(line, rs)
		if len(f) != 5 {
			continue
		}
		idx, _ := strconv.Atoi(f[1])
		ps = append(ps, Pattern{
			File:     f[0],
			Index:    idx,
			Variable: f[2] == "True",
			Families: split(f[3]),
			Styles:   split(f[4]),
		})
	}
	return ps
}

func split(s string) []string {
	var out []string
	for _, v := range strings.Split(s, us) {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

func run(name string, args ...string) ([]byte, error) {
	var stderr bytes.Buffer
	cmd := exec.Command(name, args...)
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return out, fmt.Errorf("%s: %w: %s", name, err, msg)
		}
		return out, fmt.Errorf("%s: %w", name, err)
	}
	return out, nil
}

// Prober はフォントの情報を調べる。テストで差し替えられるようにインターフェイスにする。
type Prober interface {
	// Query はファイルのパターンを返す（fc-query）。
	Query(file string) ([]Pattern, error)
	// List は fontconfig が見ているすべてのパターンを返す（fc-list）。
	List() ([]Pattern, error)
}

// Command は fontconfig のコマンドを使う Prober。
type Command struct{}

// Query は fc-query でファイルを調べる。
func (Command) Query(file string) ([]Pattern, error) {
	out, err := run("fc-query", "--format", format, file)
	if err != nil {
		return nil, err
	}
	ps := parse(out)
	if len(ps) == 0 {
		return nil, fmt.Errorf("fc-query: %s をフォントとして読めません", file)
	}
	return ps, nil
}

// List は fc-list で fontconfig が見ているフォントを列挙する。
func (Command) List() ([]Pattern, error) {
	out, err := run("fc-list", "--format", format)
	if err != nil {
		return nil, err
	}
	return parse(out), nil
}

// Cache は dir を対象に fc-cache を実行する。
func Cache(dir string) error {
	_, err := run("fc-cache", dir)
	return err
}
