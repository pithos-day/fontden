package selection

import (
	"strings"
	"testing"

	"github.com/pithos-day/fontden/internal/fc"
)

func cand(rel, family, style string, variable bool) Candidate {
	ps := []fc.Pattern{{File: rel, Families: []string{family}, Styles: []string{style}}}
	if variable {
		ps = append(ps, fc.Pattern{File: rel, Variable: true, Families: []string{family}})
	}
	return Candidate{Rel: rel, Path: "/x/" + rel, Patterns: ps}
}

func rels(cs []Candidate) string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Rel)
	}
	return strings.Join(out, ",")
}

func TestSelectPriority(t *testing.T) {
	cs := []Candidate{
		cand("woff/A-Regular.woff", "A", "Regular", false),
		cand("woff2/A-Regular.woff2", "A", "Regular", false),
		cand("ttf/A-Regular.ttf", "A", "Regular", false),
		cand("otf/A-Regular.otf", "A", "Regular", false),
		cand("ttf/A-Bold.ttf", "A", "Bold", false),
		cand("woff2/A-Bold.woff2", "A", "Bold", false),
	}
	res, err := Select(cs, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := rels(res.Selected); got != "otf/A-Regular.otf,ttf/A-Bold.ttf" {
		t.Fatalf("selected = %s", got)
	}
	if len(res.Log) != 2 {
		t.Fatalf("log = %v", res.Log)
	}
}

func TestSelectVariableIsSeparate(t *testing.T) {
	cs := []Candidate{
		cand("A-Regular.ttf", "A", "Regular", false),
		cand("A[wght].ttf", "A", "Regular", true),
		cand("A[wght].woff2", "A", "Regular", true),
	}
	res, err := Select(cs, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := rels(res.Selected); got != "A-Regular.ttf,A[wght].ttf" {
		t.Fatalf("selected = %s", got)
	}
}

func TestSelectTie(t *testing.T) {
	cs := []Candidate{cand("a/A.ttf", "A", "Regular", false), cand("b/A.ttf", "A", "Regular", false)}
	if _, err := Select(cs, nil, nil); err == nil || !strings.Contains(err.Error(), "--include") {
		t.Fatalf("err = %v", err)
	}
	res, err := Select(cs, nil, []string{"b/*"})
	if err != nil || rels(res.Selected) != "a/A.ttf" {
		t.Fatalf("exclude: %v %s", err, rels(res.Selected))
	}
}

func TestSelectIncludeDisablesAuto(t *testing.T) {
	cs := []Candidate{
		cand("A.ttf", "A", "Regular", false),
		cand("A.woff2", "A", "Regular", false),
		cand("B.ttf", "B", "Regular", false),
	}
	res, err := Select(cs, []string{"*.woff2", "B.*"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := rels(res.Selected); got != "A.woff2,B.ttf" {
		t.Fatalf("selected = %s", got)
	}
}

func TestMatchBasename(t *testing.T) {
	if !Match("*.ttf", "dir/sub/A.ttf") || !Match("dir/*/A.ttf", "dir/sub/A.ttf") || Match("*.otf", "A.ttf") {
		t.Fatal("Match")
	}
}

func TestConflicts(t *testing.T) {
	inst := []fc.Pattern{{File: "/usr/share/fonts/a.ttf", Families: []string{"Foo", "フー"}, Styles: []string{"Bold"}}}
	cs := []Candidate{cand("x.ttf", "フー", "bold", false), cand("y.ttf", "Foo", "Regular", false)}
	got := Conflicts(cs, inst)
	if len(got) != 1 || !strings.HasPrefix(got[0], "x.ttf:") {
		t.Fatalf("conflicts = %v", got)
	}
}

func TestSelectPartialOverlap(t *testing.T) {
	ttc := Candidate{Rel: "A.ttc", Patterns: []fc.Pattern{
		{Families: []string{"A"}, Styles: []string{"Regular"}},
		{Index: 1, Families: []string{"A"}, Styles: []string{"Bold"}},
	}}
	cs := []Candidate{ttc, cand("A-Regular.ttf", "A", "Regular", false)}
	if _, err := Select(cs, nil, nil); err == nil || !strings.Contains(err.Error(), "A-Regular.ttf と A.ttc") {
		t.Fatalf("err = %v", err)
	}
	if _, err := Select(cs, []string{"*.ttf", "*.ttc"}, nil); err == nil {
		t.Fatal("--include でも重なりは止める")
	}
	if res, err := Select(cs, nil, []string{"*.ttf"}); err != nil || rels(res.Selected) != "A.ttc" {
		t.Fatalf("%v %s", err, rels(res.Selected))
	}
}
