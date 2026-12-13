// Package sfnt はフォントから、preview で使う OpenType の機能と可変フォントの軸を読む。
// ttf / otf / ttc / otc / woff に対応する。woff2 は読まない。
package sfnt

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"io"
	"sort"
	"unicode/utf16"
)

// Axis は可変フォントの軸。
type Axis struct {
	Tag     string  `json:"tag"`
	Name    string  `json:"name"`
	Min     float64 `json:"min"`
	Default float64 `json:"default"`
	Max     float64 `json:"max"`
	Hidden  bool    `json:"hidden"`
}

// Info はフォントから読んだ情報。
type Info struct {
	Features []string `json:"features"`
	Axes     []Axis   `json:"axes"`
}

// ErrUnsupported は読めない形式（woff2 など）のときに返す。
var ErrUnsupported = errors.New("この形式は読めません")

var errShort = errors.New("フォントのデータが短すぎます")

type tables map[string][]byte

// Parse はフォントのバイト列から Info を読む。
func Parse(b []byte) (Info, error) {
	ts, err := readTables(b)
	if err != nil {
		return Info{}, err
	}
	var info Info
	set := map[string]bool{}
	for _, t := range []string{"GSUB", "GPOS"} {
		for _, f := range featureTags(ts[t]) {
			set[f] = true
		}
	}
	for f := range set {
		info.Features = append(info.Features, f)
	}
	sort.Strings(info.Features)
	info.Axes = axes(ts["fvar"], ts["name"])
	return info, nil
}

// PostScriptName は name テーブルの PostScript 名（name ID 6）を返す。読めなければ空を返す。
// ttc / otc では最初のフォントの名前を返す。
func PostScriptName(b []byte) string {
	ts, err := readTables(b)
	if err != nil {
		return ""
	}
	return nameTable(ts["name"])[namePostScript]
}

func u16(b []byte, off int) (int, bool) {
	if off < 0 || off+2 > len(b) {
		return 0, false
	}
	return int(binary.BigEndian.Uint16(b[off:])), true
}

func u32(b []byte, off int) (uint32, bool) {
	if off < 0 || off+4 > len(b) {
		return 0, false
	}
	return binary.BigEndian.Uint32(b[off:]), true
}

func slice(b []byte, off, n int) ([]byte, bool) {
	if off < 0 || n < 0 || off+n > len(b) {
		return nil, false
	}
	return b[off : off+n], true
}

func readTables(b []byte) (tables, error) {
	if len(b) < 12 {
		return nil, errShort
	}
	switch string(b[:4]) {
	case "wOF2":
		return nil, ErrUnsupported
	case "wOFF":
		return readWOFF(b)
	case "ttcf":
		off, ok := u32(b, 12)
		if !ok {
			return nil, errShort
		}
		return readSFNT(b, int(off))
	}
	return readSFNT(b, 0)
}

var wanted = map[string]bool{"GSUB": true, "GPOS": true, "fvar": true, "name": true}

func readSFNT(b []byte, base int) (tables, error) {
	n, ok := u16(b, base+4)
	if !ok {
		return nil, errShort
	}
	ts := tables{}
	for i := range n {
		rec, ok := slice(b, base+12+16*i, 16)
		if !ok {
			return nil, errShort
		}
		tag := string(rec[:4])
		if !wanted[tag] {
			continue
		}
		off, length := int(binary.BigEndian.Uint32(rec[8:])), int(binary.BigEndian.Uint32(rec[12:]))
		if t, ok := slice(b, off, length); ok {
			ts[tag] = t
		}
	}
	return ts, nil
}

func readWOFF(b []byte) (tables, error) {
	n, ok := u16(b, 12)
	if !ok {
		return nil, errShort
	}
	ts := tables{}
	for i := range n {
		rec, ok := slice(b, 44+20*i, 20)
		if !ok {
			return nil, errShort
		}
		tag := string(rec[:4])
		if !wanted[tag] {
			continue
		}
		off := int(binary.BigEndian.Uint32(rec[4:]))
		comp := int(binary.BigEndian.Uint32(rec[8:]))
		orig := int(binary.BigEndian.Uint32(rec[12:]))
		data, ok := slice(b, off, comp)
		if !ok {
			continue
		}
		if comp < orig {
			r, err := zlib.NewReader(bytes.NewReader(data))
			if err != nil {
				continue
			}
			out, err := io.ReadAll(io.LimitReader(r, int64(orig)))
			r.Close()
			if err != nil {
				continue
			}
			data = out
		}
		ts[tag] = data
	}
	return ts, nil
}

// featureTags は GSUB / GPOS の FeatureList にある機能のタグを返す。
func featureTags(t []byte) []string {
	flOff, ok := u16(t, 6)
	if !ok || flOff == 0 {
		return nil
	}
	n, ok := u16(t, flOff)
	if !ok {
		return nil
	}
	var out []string
	for i := range n {
		tag, ok := slice(t, flOff+2+6*i, 4)
		if !ok {
			break
		}
		out = append(out, string(tag))
	}
	return out
}

func fixed(v uint32) float64 { return float64(int32(v)) / 65536 }

func axes(fvar, name []byte) []Axis {
	arrOff, ok1 := u16(fvar, 4)
	count, ok2 := u16(fvar, 8)
	size, ok3 := u16(fvar, 10)
	if !ok1 || !ok2 || !ok3 || size < 20 {
		return nil
	}
	names := nameTable(name)
	var out []Axis
	for i := range count {
		rec, ok := slice(fvar, arrOff+size*i, 20)
		if !ok {
			break
		}
		flags := binary.BigEndian.Uint16(rec[16:])
		nameID := int(binary.BigEndian.Uint16(rec[18:]))
		out = append(out, Axis{
			Tag:     string(rec[:4]),
			Name:    names[nameID],
			Min:     fixed(binary.BigEndian.Uint32(rec[4:])),
			Default: fixed(binary.BigEndian.Uint32(rec[8:])),
			Max:     fixed(binary.BigEndian.Uint32(rec[12:])),
			Hidden:  flags&1 != 0,
		})
	}
	return out
}

// name テーブルの値。
const (
	namePostScript = 6 // name ID: PostScript 名

	platformWindows     = 3
	encodingUnicodeBMP  = 1
	encodingUnicodeFull = 10
	langEnglishUS       = 0x409

	// 同じ name ID が複数あるときの優先度。大きいほど優先する。
	prioOtherLang = 1
	prioEnglish   = 2
)

// nameTable は name テーブルから、Windows・Unicode の名前を読む。英語（0x409）を優先する。
func nameTable(t []byte) map[int]string {
	out := map[int]string{}
	count, ok1 := u16(t, 2)
	strOff, ok2 := u16(t, 4)
	if !ok1 || !ok2 {
		return out
	}
	prio := map[int]int{}
	for i := range count {
		rec, ok := slice(t, 6+12*i, 12)
		if !ok {
			break
		}
		platform := int(binary.BigEndian.Uint16(rec))
		enc := int(binary.BigEndian.Uint16(rec[2:]))
		lang := int(binary.BigEndian.Uint16(rec[4:]))
		id := int(binary.BigEndian.Uint16(rec[6:]))
		length := int(binary.BigEndian.Uint16(rec[8:]))
		off := int(binary.BigEndian.Uint16(rec[10:]))
		if platform != platformWindows || (enc != encodingUnicodeBMP && enc != encodingUnicodeFull) {
			continue
		}
		p := prioOtherLang
		if lang == langEnglishUS {
			p = prioEnglish
		}
		if prio[id] >= p {
			continue
		}
		raw, ok := slice(t, strOff+off, length)
		if !ok {
			continue
		}
		u := make([]uint16, len(raw)/2)
		for j := range u {
			u[j] = binary.BigEndian.Uint16(raw[2*j:])
		}
		out[id] = string(utf16.Decode(u))
		prio[id] = p
	}
	return out
}
