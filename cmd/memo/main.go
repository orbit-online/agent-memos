// Command memo is the memo CLI, MCP server and language server.
package main

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"syscall"

	"github.com/docopt/docopt-go"

	agentmemos "github.com/orbit-online/agent-memos"
	"github.com/orbit-online/agent-memos/internal/lsp"
	"github.com/orbit-online/agent-memos/internal/store"
	"github.com/orbit-online/agent-memos/internal/transport"
)

const usage = `memo - instructions selected by what the work is about

Usage:
  memo get [options] [--store=PATH]... [--] [NOTIFICATION...]
  memo list [options] [--store=PATH]... [--] [NAME]
  memo check [options] [--store=PATH]... [--format=FMT] [--no-injectors]
  memo lint [options] [--store=PATH]... [--format=FMT]
  memo mcp [options] [--store=PATH]...
  memo lsp [options] [--store=PATH]...
  memo show injected [options] [--store=PATH]...
  memo show excluded [options]
  memo dump STORE
  memo hook claude-code
  memo -h | --help
  memo --version

Commands:
  get    The memos that cover NOTIFICATION, as ` + "`memo:get:N`" + `
  list   Attribute names, or the values of NAME, as ` + "`memo:list[:N]`" + `
  check  Report the stores' problems
  lint   Report likely mistakes in the stores
  mcp    Serve lookups and memo editing over MCP on stdio
  lsp    Serve a language server for stores on stdio
  show   Print what memo knows without a lookup:
           injected  the attributes a get injects here, one NAME=VALUE a line
           excluded  the memos the config excludes, one STORE SLUG a line
  dump   Print the embedded store STORE, written embed:NAME
  hook   Handle Claude Code PreToolUse events on stdin

Options:
  --store=PATH     A store to load in place of the config's, in store order
  --config=PATH    The config file, by default ` + "$CONFIG" + `
  --format=FMT     text, or github for GitHub Actions [default: text]
  --no-injectors   Check without running the injectors of the stores
  -h --help        Show this help
  --version        Show memo's version

New to memo? An agent can set it up with you: have it run
memo get -- 'doc=setup/setting-up-memo' and follow the answer.
`

// version is set by release and Nix builds (-X main.version=...).
var version string

// buildVersion is the version that --version and the servers report.
func buildVersion(set string, bi *debug.BuildInfo) string {
	switch {
	case set != "":
		return set
	case bi != nil:
		return bi.Main.Version
	}
	return "(devel)"
}

const (
	exUsage = 64 // EX_USAGE
	exIOErr = 74 // EX_IOERR
)

// docopt exits 1 on a usage error, the code check, lint and show exit with
// when they find something.
var parser = &docopt.Parser{HelpHandler: func(err error, usage string) {
	if err != nil {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(exUsage)
	}
	write([]byte(usage + "\n"))
	os.Exit(0)
}}

func write(p []byte) {
	if _, err := os.Stdout.Write(p); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(exIOErr)
	}
}

func main() {
	// An injector runs in a process group of its own, so the signal that
	// ends memo has to end the injectors it is running too: it ends ctx.
	ctx, cancel := context.WithCancel(context.Background())
	sigs := make(chan os.Signal, 1)
	// Windows never delivers SIGHUP or SIGQUIT. The re-raised SIGQUIT
	// gets the goroutine dump of Go and exit status 2.
	for _, s := range []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT} {
		// Go keeps an inherited ignored SIGINT or SIGHUP (nohup) ignored,
		// and Notify would end that, after which the re-raise would leave
		// memo hanging. Go handles SIGTERM and SIGQUIT even when they are
		// inherited ignored.
		if !signal.Ignored(s) {
			signal.Notify(sigs, s)
		}
	}
	go func() {
		s := <-sigs
		store.Interrupt(cancel)
		signal.Reset()
		if p, err := os.FindProcess(os.Getpid()); err == nil && p.Signal(s) == nil {
			return
		}
		os.Exit(130)
	}()
	def, _ := transport.DefaultConfig()
	bi, _ := debug.ReadBuildInfo()
	ver := buildVersion(version, bi)
	setTitle(ver)
	opts, err := parser.ParseArgs(strings.ReplaceAll(usage, "$CONFIG", cmp.Or(def, "none")), nil, ver)
	if err != nil {
		panic(err) // the usage text is broken
	}
	if opts["hook"] == true {
		if err := claudeHook(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(exIOErr)
		}
		return
	}
	if opts["dump"] == true {
		arg := opts["STORE"].(string)
		name, ok := strings.CutPrefix(arg, transport.Embed)
		src, err := agentmemos.Store(name)
		if !ok || err != nil {
			fmt.Fprintln(os.Stderr, "memo ships no store "+arg)
			os.Exit(exUsage)
		}
		write(src)
		return
	}
	given, _ := opts["--store"].([]string)
	config, _ := opts["--config"].(string)
	setup := func() transport.Setup { return transport.Stores(given, config) }
	svc := transport.New(transport.Setup{})
	svc.Config = cmp.Or(config, def)
	svc.Version = ver
	// The servers read the config anew for every call.
	if opts["mcp"] != true && opts["lsp"] != true {
		svc.Setup = setup()
	}
	switch {
	case opts["get"] == true:
		// A space in a value is written escaped, so joining loses nothing.
		n, _ := opts["NOTIFICATION"].([]string)
		write(svc.Get(ctx, []byte(strings.Join(n, " "))))
	case opts["list"] == true:
		name, _ := opts["NAME"].(string)
		if err := transport.CheckName(name); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(exUsage)
		}
		write(svc.List(ctx, name))
	case opts["check"] == true, opts["lint"] == true:
		format := transport.Format(opts["--format"].(string))
		if format != transport.Text && format != transport.GitHub {
			fmt.Fprintln(os.Stderr, "Unknown format "+string(format))
			os.Exit(exUsage)
		}
		level := "error"
		if opts["lint"] == true {
			level = "warning"
		}
		svc.NoInjectors = opts["--no-injectors"] == true
		ps, _ := svc.Findings(ctx, level == "warning", "")
		write(format.Lines(level, ps))
		if len(ps) > 0 {
			os.Exit(1)
		}
	case opts["show"] == true && opts["injected"] == true:
		attrs, ps := svc.Injected(ctx)
		for _, a := range attrs {
			write([]byte(a.Name + "=" + a.Value + "\n"))
		}
		if len(ps) > 0 {
			os.Stderr.Write(transport.Text.Lines("error", ps))
			os.Exit(1)
		}
	case opts["show"] == true && opts["excluded"] == true:
		ms, ps := svc.Excluded()
		for _, m := range ms {
			write([]byte(m.Source + " " + m.Slug + "\n"))
			for _, n := range m.Notes {
				fmt.Fprintln(os.Stderr, "# "+n)
			}
		}
		if len(ps) > 0 {
			os.Stderr.Write(transport.Text.Lines("error", ps))
			os.Exit(1)
		}
	case opts["lsp"] == true:
		// LSP 3.17 asks for 1 when the server exits without shutdown.
		if err := lsp.Serve(context.Background(), svc, setup, os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case opts["mcp"] == true:
		err := transport.ServeMCP(ctx, svc, setup, os.Stdin, os.Stdout)
		if ctx.Err() != nil {
			select {} // the signal ends memo
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(exIOErr)
		}
	}
}
