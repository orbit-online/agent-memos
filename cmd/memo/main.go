// Command memo is the memo CLI, MCP server and language server.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"runtime/debug"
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
  memo get [options] [--store=PATH]... [--] [NOTIFICATION...]
  memo list [options] [--store=PATH]... [--] [NAME]
  memo check [options] [--store=PATH]... [--format=FMT]
  memo lint [options] [--store=PATH]... [--format=FMT]
  memo mcp [options] [--store=PATH]...
  memo lsp [options] [--store=PATH]...
  memo show injected [options] [--store=PATH]...
  memo show disabled [options]
  memo show excluded [options]
  memo dump STORE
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
           disabled  the memos the config disables, one STORE SLUG a line
           excluded  the memos the config excludes, one STORE SLUG a line
  dump   Print the embedded store STORE, written embed:NAME

Options:
  --store=PATH     A store to load in place of the config's, in store order
  --config=PATH    The config file, by default ` + "$CONFIG" + `
  --format=FMT     text, or github for GitHub Actions [default: text]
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
	// ends memo has to end the injectors it is running too.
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
	bi, _ := debug.ReadBuildInfo()
	ver := buildVersion(version, bi)
	opts, err := parser.ParseArgs(strings.ReplaceAll(usage, "$CONFIG", def), nil, ver)
	if err != nil {
		panic(err) // the usage text is broken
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
	svc.Config = config
	svc.Version = ver
	if config == "" {
		svc.Config, _ = transport.DefaultConfig()
	}
	// The servers read the config anew for every call.
	if opts["mcp"] != true && opts["lsp"] != true {
		svc.Setup = setup()
	}
	switch {
	case opts["get"] == true:
		// A space in a value is written escaped, so joining loses nothing.
		n, _ := opts["NOTIFICATION"].([]string)
		write(svc.Get([]byte(strings.Join(n, " "))))
	case opts["list"] == true:
		name, _ := opts["NAME"].(string)
		if err := transport.CheckName(name); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(exUsage)
		}
		write(svc.List(name))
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
		ps, _ := svc.Findings(level == "warning", "")
		write(format.Lines(level, ps))
		if len(ps) > 0 {
			os.Exit(1)
		}
	case opts["show"] == true && opts["injected"] == true:
		attrs, ps := svc.Injected()
		for _, a := range attrs {
			write([]byte(a.Name + "=" + a.Value + "\n"))
		}
		if len(ps) > 0 {
			os.Stderr.Write(transport.Text.Lines("error", ps))
			os.Exit(1)
		}
	case opts["show"] == true && (opts["disabled"] == true || opts["excluded"] == true):
		chosen := svc.Disabled
		if opts["excluded"] == true {
			chosen = svc.Excluded
		}
		ms, ps := chosen()
		for _, m := range ms {
			write([]byte(m.Store + " " + m.Slug + "\n"))
			for _, n := range m.Notes {
				fmt.Fprintln(os.Stderr, "# "+n)
			}
		}
		if len(ps) > 0 {
			os.Stderr.Write(transport.Text.Lines("error", ps))
			os.Exit(1)
		}
	case opts["lsp"] == true:
		if err := lsp.Serve(context.Background(), svc, setup, stdio{os.Stdin, os.Stdout}); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(exIOErr)
		}
	case opts["mcp"] == true:
		if err := transport.ServeMCP(context.Background(), svc, setup); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(exIOErr)
		}
	}
}

type stdio struct {
	*os.File
	out *os.File
}

func (s stdio) Write(p []byte) (int, error) { return s.out.Write(p) }

func (s stdio) Close() error { return s.out.Close() }
