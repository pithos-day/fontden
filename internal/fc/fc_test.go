package fc

import (
	"fmt"
	"testing"
)

func TestNamesPairsByLang(t *testing.T) {
	cases := []struct {
		p    Pattern
		want string
	}{
		{Pattern{Families: []string{"Fira Code", "Fira Code Light"}, FamilyLangs: []string{"en", "en"},
			Styles: []string{"Light", "Regular"}, StyleLangs: []string{"en", "en"}},
			"[fira code / light fira code light / regular]"},
		{Pattern{Families: []string{"KH Dot 16", "KHドット16"}, FamilyLangs: []string{"en", "ja"},
			Styles: []string{"Regular"}, StyleLangs: []string{"en"}},
			"[kh dot 16 / regular khドット16 / regular]"},
		{Pattern{Families: []string{"DejaVu Sans", "DejaVu Sans Light"}, FamilyLangs: []string{"en", "en"},
			Styles: []string{"ExtraLight"}, StyleLangs: []string{"en"}},
			"[dejavu sans / extralight dejavu sans light / extralight]"},
		{Pattern{Families: []string{"Cantarell"}, FamilyLangs: []string{"en"}, Variable: true}, "[]"},
	}
	for _, c := range cases {
		if got := fmt.Sprint(c.p.Names()); got != c.want {
			t.Errorf("got %s, want %s", got, c.want)
		}
	}
}

func TestParse(t *testing.T) {
	line := "/a.ttf" + rs + "0" + rs + "False" + rs + "A" + us + "A Light" + us + rs + "Light" + us + "Regular" + us + rs + "en" + us + "en" + us + rs + "en" + us + "en" + us + "\n"
	ps := parse([]byte(line))
	if len(ps) != 1 || len(ps[0].Names()) != 2 || ps[0].Names()[1] != (Name{"a light", "regular"}) {
		t.Fatalf("%+v", ps)
	}
}
