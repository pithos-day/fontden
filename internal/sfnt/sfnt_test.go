package sfnt

import (
	"encoding/binary"
	"slices"
	"testing"

	"github.com/pithos-day/fontden/internal/testutil"
)

func be16(v int) []byte    { return binary.BigEndian.AppendUint16(nil, uint16(v)) }
func be32(v uint32) []byte { return binary.BigEndian.AppendUint32(nil, v) }

// synth は GSUB（liga, ss01）と fvar（wght）だけを持つ SFNT を作る。
func synth() []byte {
	var gsub []byte
	gsub = append(gsub, be16(1)...)
	gsub = append(gsub, be16(0)...)
	gsub = append(gsub, be16(0)...)  // ScriptList
	gsub = append(gsub, be16(10)...) // FeatureList
	gsub = append(gsub, be16(0)...)  // LookupList
	gsub = append(gsub, be16(2)...)
	gsub = append(gsub, []byte("liga")...)
	gsub = append(gsub, be16(0)...)
	gsub = append(gsub, []byte("ss01")...)
	gsub = append(gsub, be16(0)...)

	var fvar []byte
	for _, v := range []int{1, 0, 16, 2, 1, 20, 0, 0} {
		fvar = append(fvar, be16(v)...)
	}
	fvar = append(fvar, []byte("wght")...)
	fvar = append(fvar, be32(100<<16)...)
	fvar = append(fvar, be32(400<<16)...)
	fvar = append(fvar, be32(900<<16)...)
	fvar = append(fvar, be16(0)...)
	fvar = append(fvar, be16(256)...)

	head := append(be32(0x00010000), be16(2)...)
	head = append(head, make([]byte, 6)...)
	off := 12 + 16*2
	dir := append([]byte("GSUB"), be32(0)...)
	dir = append(dir, be32(uint32(off))...)
	dir = append(dir, be32(uint32(len(gsub)))...)
	dir = append(dir, []byte("fvar")...)
	dir = append(dir, be32(0)...)
	dir = append(dir, be32(uint32(off+len(gsub)))...)
	dir = append(dir, be32(uint32(len(fvar)))...)
	out := append(head, dir...)
	out = append(out, gsub...)
	return append(out, fvar...)
}

func TestParse(t *testing.T) {
	for name, b := range map[string][]byte{"ttf": synth(), "woff": testutil.WOFF(synth())} {
		info, err := Parse(b)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !slices.Equal(info.Features, []string{"liga", "ss01"}) {
			t.Errorf("%s: features = %v", name, info.Features)
		}
		if len(info.Axes) != 1 || info.Axes[0] != (Axis{Tag: "wght", Min: 100, Default: 400, Max: 900}) {
			t.Errorf("%s: axes = %+v", name, info.Axes)
		}
	}
}

func TestParseRealFont(t *testing.T) {
	if _, err := Parse(testutil.GoRegular); err != nil {
		t.Fatal(err)
	}
	if _, err := Parse([]byte("wOF2xxxxxxxxxxxx")); err != ErrUnsupported {
		t.Fatal(err)
	}
	if _, err := Parse([]byte("short")); err == nil {
		t.Fatal("短いデータが通りました")
	}
}

func TestPostScriptName(t *testing.T) {
	if n := PostScriptName(testutil.GoRegular); n != "GoRegular" {
		t.Errorf("Go Regular = %q", n)
	}
	if n := PostScriptName(testutil.WOFF(testutil.GoRegular)); n != "GoRegular" {
		t.Errorf("woff = %q", n)
	}
	if n := PostScriptName(synth()); n != "" {
		t.Errorf("name テーブルがないのに %q", n)
	}
	if n := PostScriptName([]byte("wOF2xxxxxxxxxxxx")); n != "" {
		t.Errorf("woff2 = %q", n)
	}
}
