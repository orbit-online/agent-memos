// Command memo is the CLI transport of memo: it answers lookups over the
// stores it is given.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/docopt/docopt-go"

	agentmemos "github.com/orbit-online/agent-memos"
	"github.com/orbit-online/agent-memos/lsp"
	"github.com/orbit-online/agent-memos/store"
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
  mcp    Serve get and list as MCP tools over stdio, with show, write_memo,
         delete_memo and set_store, which edit the store files but never
         their injectors or scripts
  lsp    Serve a language server for txtar stores over stdio
  dump   Print the embedded store STORE, written embed:NAME, as its txtar
         file: the start of a copy that replaces it in the config

Options:
  --store=PATH     A store to load instead of the config's stores; repeat
                   it for several, in store order. embed:NAME is a store
                   memo ships: core, agent, facets, interface or memos
  --config=PATH    The config file. By default it is
                   ` + "$CONFIG" + `
                   and without a file there, the stores are those memo
                   ships, in this order: embed:core, embed:agent,
                   embed:facets, embed:interface and embed:memos
  --format=FMT     How check and lint report: text, or github for GitHub
                   Actions annotations [default: text]
  -h --help        Show this help

Exit status:
  0   Success
  1   check or lint found something
  64  A usage error, a NAME that isn't an attribute name, or a STORE memo
      doesn't ship
  74  The MCP or language server failed

The config file is YAML. Its stores are files or globs, relative to the
config file's directory, and stores memo ships, in store order:

  stores:
  - embed:core
  - ~/memos/general.memo
  - work/*.memo
`

// Exit codes from sysexits.h, beside 0 and 1 (check or lint found
// something).
const (
	exUsage = 64 // EX_USAGE
	exIOErr = 74 // EX_IOERR
)

// parser is docopt's default parser, except that a usage error exits
// exUsage instead of 1, which check and lint use.
var parser = &docopt.Parser{HelpHandler: func(err error, usage string) {
	if err != nil {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(exUsage)
	}
	fmt.Println(usage)
	os.Exit(0)
}}

func main() {
	// An injector runs in a process group of its own, so the signal that
	// ends memo has to end the injectors it is running too.
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	go func() {
		s := <-sigs
		store.Interrupt()
		signal.Reset()
		if p, err := os.FindProcess(os.Getpid()); err == nil && p.Signal(s) == nil {
			return
		}
		os.Exit(130)
	}()
	def, err := transport.DefaultConfig()
	if err != nil {
		def = "none"
	}
	opts, err := parser.ParseArgs(strings.ReplaceAll(usage, "$CONFIG", def), nil, "")
	if err != nil {
		panic(err) // the usage text is broken
	}
	if opts["dump"] == true {
		arg := opts["STORE"].(string)
		name, ok := strings.CutPrefix(arg, transport.Embed)
		src, found := agentmemos.Store(name)
		if !ok || !found {
			fmt.Fprintln(os.Stderr, "memo ships no store "+arg)
			os.Exit(exUsage)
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
		if err := transport.CheckName(name); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(exUsage)
		}
		os.Stdout.Write(svc.List(name))
	case opts["check"] == true, opts["lint"] == true:
		format := transport.Format(opts["--format"].(string))
		if format != transport.Text && format != transport.GitHub {
			fmt.Fprintln(os.Stderr, "Unknown format "+string(format))
			os.Exit(exUsage)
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
			os.Exit(exIOErr)
		}
	case opts["mcp"] == true:
		if err := transport.ServeMCP(context.Background(), svc); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(exIOErr)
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
