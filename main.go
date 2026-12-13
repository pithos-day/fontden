// fontden は、パッケージ管理の外で試しに入れるフォントを、出どころ・ライセンス付きで管理する。
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/pithos-day/fontden/internal/app"
	"github.com/pithos-day/fontden/internal/fc"
	"github.com/pithos-day/fontden/internal/paths"
)

const usage = `使い方:
  fontden add <URL|path> --name <id> [--license <SPDX式>] [--license-file <path>]... [--include <glob>]... [--exclude <glob>]...
  fontden edit <id> [--license <SPDX式>] [--license-file <path>]...
  fontden list
  fontden remove <id>
  fontden preview [--no-open] [--port <番号>] [<id>... | <URL|path>]
  fontden orphans
`

// multi は繰り返し指定できるフラグ。カンマで分けない。
type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

// parse はフラグと位置引数を、順番を問わずに読む。-- より後ろはすべて位置引数にする。
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	// fs.Parse は -- を自分で取り除くので、位置引数の後ろにある -- を見分けられない。
	// 先に -- で分けてから、前だけをフラグとして読む。
	args, rest := splitDashDash(fs, args)
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return append(pos, rest...), nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

// splitDashDash は args を、最初の -- より前と後ろに分ける。
// --name -- のように、フラグの値として渡した -- では分けない。
func splitDashDash(fs *flag.FlagSet, args []string) (before, after []string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			return args[:i], args[i+1:]
		}
		if len(a) < 2 || a[0] != '-' || strings.Contains(a, "=") {
			continue
		}
		f := fs.Lookup(strings.TrimLeft(a, "-"))
		if f == nil {
			continue
		}
		if b, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && b.IsBoolFlag() {
			continue
		}
		i++ // 次の引数はこのフラグの値
	}
	return args, nil
}

// parseN は parse して、位置引数がちょうど n 個でなければ msg のエラーを返す。
// エラーには使い方を付ける。
func parseN(fs *flag.FlagSet, args []string, n int, msg string) ([]string, error) {
	pos, err := parse(fs, args)
	if err != nil {
		return nil, usageErr(err)
	}
	if len(pos) != n {
		return nil, usageErr(errors.New(msg))
	}
	return pos, nil
}

func newFlags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet("fontden "+name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "fontden:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Print(usage)
		return nil
	}
	p, err := paths.FromEnv()
	if err != nil {
		return err
	}
	a := &app.App{
		Paths:   p,
		Prober:  fc.Command{},
		Out:     os.Stdout,
		Log:     os.Stderr,
		Now:     time.Now,
		FcCache: fc.Cache,
	}
	cmd, rest := args[0], args[1:]
	fs := newFlags(cmd)
	switch cmd {
	case "add":
		var o app.AddOptions
		var lic, inc, exc multi
		fs.StringVar(&o.ID, "name", "", "")
		fs.StringVar(&o.License, "license", "", "")
		fs.Var(&lic, "license-file", "")
		fs.Var(&inc, "include", "")
		fs.Var(&exc, "exclude", "")
		pos, err := parseN(fs, rest, 1, "add には URL かパスを 1 つ指定してください")
		if err != nil {
			return err
		}
		o.Input, o.LicenseFiles, o.Include, o.Exclude = pos[0], lic, inc, exc
		return a.Add(o)
	case "edit":
		var o app.EditOptions
		var lic multi
		fs.StringVar(&o.License, "license", "", "")
		fs.Var(&lic, "license-file", "")
		pos, err := parseN(fs, rest, 1, "edit には ID を 1 つ指定してください")
		if err != nil {
			return err
		}
		o.ID, o.LicenseFiles = pos[0], lic
		return a.Edit(o)
	case "list":
		if _, err := parseN(fs, rest, 0, "list は引数を取りません"); err != nil {
			return err
		}
		return a.List()
	case "remove":
		pos, err := parseN(fs, rest, 1, "remove には ID を 1 つ指定してください")
		if err != nil {
			return err
		}
		return a.Remove(pos[0])
	case "orphans":
		if _, err := parseN(fs, rest, 0, "orphans は引数を取りません"); err != nil {
			return err
		}
		return a.Orphans()
	case "preview":
		noOpen := fs.Bool("no-open", false, "")
		port := fs.Int("port", 0, "")
		pos, err := parse(fs, rest)
		if err != nil {
			return usageErr(err)
		}
		if *port < 0 || *port > 65535 {
			return usageErr(fmt.Errorf("ポート %d は使えません（1〜65535）", *port))
		}
		return a.Preview(pos, !*noOpen, *port)
	default:
		return usageErr(fmt.Errorf("コマンド %q はありません", cmd))
	}
}

func usageErr(err error) error {
	return fmt.Errorf("%w\n\n%s", err, usage)
}
