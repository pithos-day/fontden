// Package selection は zip やディレクトリに入っている同じフォントの重複から、
// 入れるファイルを選ぶ。
package selection

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/pithos-day/fontden/internal/fc"
)

// Candidate は選択の候補になるフォントファイル。
type Candidate struct {
	Rel      string // 入力の中の相対パス
	Path     string // ディスク上のパス
	Patterns []fc.Pattern
}

// Variable は可変フォントなら true を返す。
func (c Candidate) Variable() bool {
	for _, p := range c.Patterns {
		if p.Variable {
			return true
		}
	}
	return false
}

// Names は候補のすべての（ファミリー名, スタイル）の組を返す。
func (c Candidate) Names() []fc.Name {
	var out []fc.Name
	for _, p := range c.Patterns {
		out = append(out, p.Names()...)
	}
	return out
}

// key は同じフォントかどうかを判定するキー。
func (c Candidate) key() string {
	set := map[string]bool{}
	for _, n := range c.Names() {
		set[n.Family+"\x00"+n.Style] = true
	}
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return fmt.Sprintf("%v\x01%s", c.Variable(), strings.Join(keys, "\x01"))
}

// Priority は形式の優先度。大きいほど優先する。
func Priority(name string) int {
	switch strings.ToLower(path.Ext(name)) {
	case ".otf", ".otc":
		return 4
	case ".ttf", ".ttc":
		return 3
	case ".woff2":
		return 2
	case ".woff":
		return 1
	}
	return 0
}

// Match は glob が相対パスかファイル名に一致すれば true を返す。
func Match(glob, rel string) bool {
	if ok, _ := path.Match(glob, rel); ok {
		return true
	}
	ok, _ := path.Match(glob, path.Base(rel))
	return ok
}

func matchAny(globs []string, rel string) bool {
	for _, g := range globs {
		if Match(g, rel) {
			return true
		}
	}
	return false
}

// ValidateGlobs は glob の書式が正しいか確かめる。
func ValidateGlobs(globs []string) error {
	for _, g := range globs {
		if _, err := path.Match(g, ""); err != nil {
			return fmt.Errorf("glob %q の書式が正しくありません: %w", g, err)
		}
	}
	return nil
}

// Result は選択の結果。
type Result struct {
	Selected []Candidate
	Log      []string // 自動選択で何を選んで何を外したか
}

// Select は include / exclude を当て、同じフォントの重複から 1 つを選ぶ。
// include を指定したときは、一致したものをすべて選び、自動選択はしない。
func Select(cands []Candidate, include, exclude []string) (Result, error) {
	var res Result
	var pool []Candidate
	for _, c := range cands {
		if len(include) > 0 && !matchAny(include, c.Rel) {
			continue
		}
		if matchAny(exclude, c.Rel) {
			continue
		}
		pool = append(pool, c)
	}
	if len(include) > 0 {
		res.Selected = pool
		return res, overlaps(res.Selected)
	}

	groups := map[string][]Candidate{}
	var order []string
	for _, c := range pool {
		k := c.key()
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], c)
	}
	var ties []string
	for _, k := range order {
		g := groups[k]
		if len(g) == 1 {
			res.Selected = append(res.Selected, g[0])
			continue
		}
		best, dropped, tied := pickBest(g)
		if len(tied) > 0 {
			ties = append(ties, "  "+strings.Join(tied, ", "))
			continue
		}
		res.Selected = append(res.Selected, best)
		kind := "静的"
		if best.Variable() {
			kind = "可変"
		}
		res.Log = append(res.Log, fmt.Sprintf("同じフォント（%s・%s）: %s を選び、%s を外しました",
			best.Patterns[0].Display(), kind, best.Rel, strings.Join(dropped, ", ")))
	}
	if len(ties) > 0 {
		return res, fmt.Errorf("同じ形式で同じフォントのファイルがあり、自動では選べません。--include / --exclude で絞ってください:\n%s",
			strings.Join(ties, "\n"))
	}
	sort.Slice(res.Selected, func(i, j int) bool { return res.Selected[i].Rel < res.Selected[j].Rel })
	return res, overlaps(res.Selected)
}

// pickBest は同じフォントのファイルの中から、形式の優先度がいちばん高いものを選び、
// 外したものの相対パスとともに返す。いちばん高い優先度のものが複数あれば、選ばずに
// それらの相対パスを tied で返す。g は 2 つ以上あるものとし、優先度の順に並べ替える。
func pickBest(g []Candidate) (best Candidate, dropped, tied []string) {
	sort.SliceStable(g, func(i, j int) bool { return Priority(g[i].Rel) > Priority(g[j].Rel) })
	top := Priority(g[0].Rel)
	if Priority(g[1].Rel) == top {
		for _, c := range g {
			if Priority(c.Rel) == top {
				tied = append(tied, c.Rel)
			}
		}
		return Candidate{}, nil, tied
	}
	for _, c := range g[1:] {
		dropped = append(dropped, c.Rel)
	}
	return g[0], dropped, nil
}

// Conflicts は候補の（ファミリー名, スタイル）が installed と重なるものを返す。
// 返す文字列は「候補の相対パス: 名前（既存ファイル）」の形。
func Conflicts(cands []Candidate, installed []fc.Pattern) []string {
	type hit struct{ file, display string }
	owner := map[fc.Name]hit{}
	for _, p := range installed {
		for _, n := range p.Names() {
			if _, ok := owner[n]; !ok {
				owner[n] = hit{p.File, p.Display()}
			}
		}
	}
	var out []string
	for _, c := range cands {
		seen := map[string]bool{}
		for _, n := range c.Names() {
			h, ok := owner[n]
			if !ok || seen[h.file] {
				continue
			}
			seen[h.file] = true
			out = append(out, fmt.Sprintf("%s: %s（%s）", c.Rel, h.display, h.file))
		}
	}
	return out
}

// overlaps は、選んだファイルの間で（ファミリー名, スタイル）が一部だけ重なるものを探す。
// TTC とその中身の TTF が両方ある、名前の表が少し違うビルドが並んでいる、などで起きる。
// 可変フォントと静的フォントは別のものとして扱うので比べない。
func overlaps(sel []Candidate) error {
	var found []string
	for _, variable := range []bool{false, true} {
		owner := map[fc.Name]string{}
		seen := map[string]bool{}
		for _, c := range sel {
			if c.Variable() != variable {
				continue
			}
			for _, n := range c.Names() {
				o, ok := owner[n]
				if !ok {
					owner[n] = c.Rel
					continue
				}
				if o == c.Rel || seen[o+"\x00"+c.Rel] {
					continue
				}
				seen[o+"\x00"+c.Rel] = true
				found = append(found, fmt.Sprintf("  %s と %s（%s）", o, c.Rel, n))
			}
		}
	}
	if len(found) > 0 {
		return fmt.Errorf("（ファミリー名, スタイル）が重なるファイルがあります。--include / --exclude で絞ってください:\n%s",
			strings.Join(found, "\n"))
	}
	return nil
}
