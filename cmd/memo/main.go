// Command memo is the CLI transport of memo: it answers lookups over the
// stores it is given.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/docopt/docopt-go"

	agentmemos "github.com/orbit-online/agent-memos"
	"github.com/orbit-online/agent-memos/lsp"
	"github.com/orbit-online/agent-memos/transport"
)

const usage = `memo - instructions selected by what the work is about

Usage:
  memo get [options] [--store=PATH]... [--] [NOTIFICATION]
  memo list [options] [--store=PATH]... [--] [NAME]
  memo check [options] [--store=PATH]...
  memo lint [options] [--store=PATH]...
  memo mcp [options] [--store=PATH]...
  memo lsp [options] [--store=PATH]...
  memo dump STORE
  memo -h | --help

Commands:
  get    The memos that cover NOTIFICATION, written as N in ` + "`memo:get:N`" + `
  list   Attribute names, or the values of NAME, as ` + "`memo:list[:N]`" + `
  check  Report the stores' problems; exit 1 when there are any
  lint   Report likely mistakes in the stores; exit 1 when there are any
  mcp    Serve get and list as MCP tools over stdio
  lsp    Serve a language server for txtar stores over stdio
  dump   Print the embedded store STORE, written embed:NAME, as its txtar
         file: the start of a copy that replaces it in the config

Options:
  --store=PATH     A store to load instead of the config's stores; repeat
                   it for several, in store order. embed:NAME is a store
                   memo ships: core, agent, facets, interface or memos
  --config=PATH    The config file [default: ` + "$CONFIG" + `]
  --format=FMT     How check and lint report: text, or github for GitHub
                   Actions annotations [default: text]
  -h --help        Show this help

The config file is YAML. Its stores are files or globs, relative to the
config file's directory, and stores memo ships, in store order:

  stores:
  - embed:core
  - ~/memos/general.memo
  - work/*.memo
`

func main() {
	def, err := transport.DefaultConfig()
	if err != nil {
		def = "none"
	}
	opts, err := docopt.ParseDoc(strings.ReplaceAll(usage, "$CONFIG", def))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if opts["dump"] == true {
		store := opts["STORE"].(string)
		name, ok := strings.CutPrefix(store, transport.Embed)
		src, found := agentmemos.Store(name)
		if !ok || !found {
			fmt.Fprintln(os.Stderr, "memo ships no store "+store)
			os.Exit(1)
		}
		os.Stdout.Write(src)
		return
	}
	given, _ := opts["--store"].([]string)
	config, _ := opts["--config"].(string)
	svc := transport.New(transport.Stores(given, config))
	switch {
	case opts["get"] == true:
		n, _ := opts["NOTIFICATION"].(string)
		os.Stdout.Write(svc.Get([]byte(n)))
	case opts["list"] == true:
		name, _ := opts["NAME"].(string)
		os.Stdout.Write(svc.List(name))
	case opts["check"] == true, opts["lint"] == true:
		format := transport.Format(opts["--format"].(string))
		if format != transport.Text && format != transport.GitHub {
			fmt.Fprintln(os.Stderr, "Unknown format "+string(format))
			os.Exit(2)
		}
		check := svc.Check
		if opts["lint"] == true {
			check = svc.Lint
		}
		report, ok := check(format)
		os.Stdout.Write(report)
		if !ok {
			os.Exit(1)
		}
	case opts["lsp"] == true:
		if err := lsp.Serve(context.Background(), svc, stdio{os.Stdin, os.Stdout}); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case opts["mcp"] == true:
		if err := transport.ServeMCP(context.Background(), svc); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}

// stdio is stdin and stdout as one stream.
type stdio struct {
	*os.File
	out *os.File
}

func (s stdio) Write(p []byte) (int, error) { return s.out.Write(p) }

func (s stdio) Close() error { return s.out.Close() }
