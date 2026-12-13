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
