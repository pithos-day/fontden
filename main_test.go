package main

import (
	"flag"
	"io"
	"strings"
	"testing"
)

func TestParseInterspersed(t *testing.T) {
	fs := flag.NewFlagSet("add", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	name := fs.String("name", "", "")
	var inc multi
	fs.Var(&inc, "include", "")
	pos, err := parse(fs, []string{"https://example.com/a.zip", "--name", "a", "--include", "*.ttf,x", "--include=b/*"})
	if err != nil {
		t.Fatal(err)
	}
	if len(pos) != 1 || pos[0] != "https://example.com/a.zip" || *name != "a" || strings.Join(inc, "|") != "*.ttf,x|b/*" {
		t.Fatalf("pos=%v name=%s inc=%v", pos, *name, inc)
	}
}

func TestParseDashDash(t *testing.T) {
	tests := []struct {
		args []string
		pos  string
		name string
	}{
		{[]string{"--", "a", "-b"}, "a|-b", ""},
		{[]string{"a", "--", "b", "-c"}, "a|b|-c", ""},
		{[]string{"--name", "x", "a", "--", "--name"}, "a|--name", "x"},
		{[]string{"--name", "--", "a"}, "a", "--"},
		{[]string{"--no-open", "--", "-a"}, "-a", ""},
	}
	for _, tt := range tests {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		name := fs.String("name", "", "")
		fs.Bool("no-open", false, "")
		pos, err := parse(fs, tt.args)
		if err != nil {
			t.Fatalf("%q: %v", tt.args, err)
		}
		if strings.Join(pos, "|") != tt.pos || *name != tt.name {
			t.Fatalf("%q: pos=%q name=%q", tt.args, pos, *name)
		}
	}
}
