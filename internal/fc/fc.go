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
	File        string
	Index       int
	Variable    bool
	Families    []string // 全言語の名前
	Styles      []string
	FamilyLangs []string // Families と同じ順の言語（en・ja など）
	StyleLangs  []string
}

// Name は（ファミリー名, スタイル）の組を正規化した文字列。
type Name struct{ Family, Style string }

func (n Name) String() string { return n.Family + " / " + n.Style }

func norm(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// Names はパターンの（ファミリー名, スタイル）の組をすべて返す。
//
// fontconfig はファミリー名とスタイルを、言語付きの並びで別々に返す。
// たとえば Fira Code Light は family = [Fira Code, Fira Code Light]、style = [Light, Regular] で、
// 前が typographic な名前、後ろが従来の（RIBBI の）名前になっている。
// すべての組み合わせを作ると（Fira Code, Regular）のような偽の組ができるので、
// 同じ言語の中で同じ順番のものを組にする。同じ言語のスタイルがなければ、最初のスタイルと組にする。
// スタイルが空のもの（可変フォントの全体を表すパターン）は返さない。
func (p Pattern) Names() []Name {
	if len(p.Styles) == 0 {
		return nil
	}
	lang := func(langs []string, i int) string {
		if i < len(langs) {
			return langs[i]
		}
		return ""
	}
	stylesByLang := map[string][]string{}
	for i, s := range p.Styles {
		l := lang(p.StyleLangs, i)
		stylesByLang[l] = append(stylesByLang[l], s)
	}
	seenLang := map[string]int{}
	var out []Name
	for i, f := range p.Families {
		l := lang(p.FamilyLangs, i)
		k := seenLang[l]
		seenLang[l]++
		style := p.Styles[0]
		if ss := stylesByLang[l]; len(ss) > 0 {
			style = ss[min(k, len(ss)-1)]
		}
		if norm(f) == "" || norm(style) == "" {
			continue
		}
		out = append(out, Name{norm(f), norm(style)})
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
	"%{[]family{%{family}" + us + "}}" + rs + "%{[]style{%{style}" + us + "}}" + rs +
	"%{[]familylang{%{familylang}" + us + "}}" + rs + "%{[]stylelang{%{stylelang}" + us + "}}\n"

// formatFields は format が 1 行に出す項目の数。
const formatFields = 7

func parse(out []byte) []Pattern {
	var ps []Pattern
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Split(line, rs)
		if len(f) != formatFields {
			continue
		}
		idx, _ := strconv.Atoi(f[1])
		ps = append(ps, Pattern{
			File:        f[0],
			Index:       idx,
			Variable:    f[2] == "True",
			Families:    split(f[3]),
			Styles:      split(f[4]),
			FamilyLangs: split(f[5]),
			StyleLangs:  split(f[6]),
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
