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
  fontden preview [--no-open] [<id>... | <URL|path>]
  fontden orphans
`

// multi は繰り返し指定できるフラグ。カンマで分けない。
type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

// parse はフラグと位置引数を、順番を問わずに読む。
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		if args[0] == "--" {
			return append(pos, args[1:]...), nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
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
		pos, err := parse(fs, rest)
		if err != nil {
			return usageErr(err)
		}
		if len(pos) != 1 {
			return usageErr(errors.New("add には URL かパスを 1 つ指定してください"))
		}
		o.Input, o.LicenseFiles, o.Include, o.Exclude = pos[0], lic, inc, exc
		return a.Add(o)
	case "edit":
		var o app.EditOptions
		var lic multi
		fs.StringVar(&o.License, "license", "", "")
		fs.Var(&lic, "license-file", "")
		pos, err := parse(fs, rest)
		if err != nil {
			return usageErr(err)
		}
		if len(pos) != 1 {
			return usageErr(errors.New("edit には ID を 1 つ指定してください"))
		}
		o.ID, o.LicenseFiles = pos[0], lic
		return a.Edit(o)
	case "list":
		pos, err := parse(fs, rest)
		if err != nil {
			return usageErr(err)
		}
		if len(pos) != 0 {
			return usageErr(errors.New("list は引数を取りません"))
		}
		return a.List()
	case "remove":
		pos, err := parse(fs, rest)
		if err != nil {
			return usageErr(err)
		}
		if len(pos) != 1 {
			return usageErr(errors.New("remove には ID を 1 つ指定してください"))
		}
		return a.Remove(pos[0])
	case "orphans":
		pos, err := parse(fs, rest)
		if err != nil {
			return usageErr(err)
		}
		if len(pos) != 0 {
			return usageErr(errors.New("orphans は引数を取りません"))
		}
		return a.Orphans()
	case "preview":
		noOpen := fs.Bool("no-open", false, "")
		pos, err := parse(fs, rest)
		if err != nil {
			return usageErr(err)
		}
		return a.Preview(pos, !*noOpen)
	default:
		return usageErr(fmt.Errorf("コマンド %q はありません", cmd))
	}
}

func usageErr(err error) error {
	return fmt.Errorf("%w\n\n%s", err, usage)
}
