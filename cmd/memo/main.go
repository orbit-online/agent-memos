// Command memo is the CLI transport of memo: it answers lookups over the
// stores it is given.
package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/cli/browser"
	"github.com/docopt/docopt-go"

	agentmemos "github.com/orbit-online/agent-memos"
	"github.com/orbit-online/agent-memos/lsp"
	"github.com/orbit-online/agent-memos/store"
	"github.com/orbit-online/agent-memos/transport"
	"github.com/orbit-online/agent-memos/web"
)

const usage = `memo - instructions selected by what the work is about

Usage:
  memo get [options] [--store=PATH]... [--] [NOTIFICATION...]
  memo list [options] [--store=PATH]... [--] [NAME]
  memo check [options] [--store=PATH]... [--format=FMT]
  memo lint [options] [--store=PATH]... [--format=FMT]
  memo mcp [options] [--store=PATH]...
  memo lsp [options] [--store=PATH]...
  memo serve [options] [--no-open] [--store=PATH]...
  memo show injected [options] [--store=PATH]...
  memo show disabled [options]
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
  serve  Serve a page to browse, explain and edit memos on 127.0.0.1
  show   Print what memo knows without a lookup:
           injected  the attributes a get injects here, one NAME=VALUE a line
           disabled  the memos the config disables, one STORE SLUG a line
  dump   Print the embedded store STORE, written embed:NAME

Options:
  --store=PATH     A store to load in place of the config's, in store order
  --config=PATH    The config file, by default ` + "$CONFIG" + `
  --format=FMT     text, or github for GitHub Actions [default: text]
  --no-open        Don't open the page in a browser
  -h --help        Show this help
  --version        Show memo's version

New to memo? An agent can set it up with you: have it run
memo get -- 'doc=setup/setting-up-memo' and follow the answer.
`

// version is set at release builds (-X main.version=...).
var version = "dev"

// Exit codes from sysexits.h, beside 0 and 1 (check, lint or show
// found something).
const (
	exUsage = 64 // EX_USAGE
	exIOErr = 74 // EX_IOERR
)

// parser is docopt's default parser, except that a usage error exits
// exUsage instead of 1, which check, lint and show use.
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
	opts, err := parser.ParseArgs(strings.ReplaceAll(usage, "$CONFIG", def), nil, version)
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
		os.Stdout.Write(src)
		return
	}
	given, _ := opts["--store"].([]string)
	config, _ := opts["--config"].(string)
	svc := transport.New(transport.Stores(given, config))
	svc.Config = config
	if config == "" {
		svc.Config, _ = transport.DefaultConfig()
	}
	if opts["mcp"] == true || opts["lsp"] == true || opts["serve"] == true {
		svc.Resolve = func() transport.Setup { return transport.Stores(given, config) }
	}
	switch {
	case opts["get"] == true:
		// Several arguments are one notification, joined by spaces: they
		// read the same as the quoted form, since a space in a value is
		// written escaped.
		n, _ := opts["NOTIFICATION"].([]string)
		os.Stdout.Write(svc.Get([]byte(strings.Join(n, " "))))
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
	case opts["show"] == true && opts["injected"] == true:
		attrs, ps := svc.Injected()
		for _, a := range attrs {
			fmt.Println(a.Name + "=" + a.Value)
		}
		if len(ps) > 0 {
			os.Stderr.Write(transport.Text.Lines("error", ps))
			os.Exit(1)
		}
	case opts["show"] == true && opts["disabled"] == true:
		ms, ps := svc.Disabled()
		for _, m := range ms {
			fmt.Println(m.Store + " " + m.Slug)
			for _, n := range m.Notes {
				fmt.Fprintln(os.Stderr, "# "+n)
			}
		}
		if len(ps) > 0 {
			os.Stderr.Write(transport.Text.Lines("error", ps))
			os.Exit(1)
		}
	case opts["lsp"] == true:
		if err := lsp.Serve(context.Background(), svc, stdio{os.Stdin, os.Stdout}); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(exIOErr)
		}
	case opts["serve"] == true:
		ln, err := web.Listen(0)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(exIOErr)
		}
		port := ln.Addr().(*net.TCPAddr).Port
		token := web.NewToken()
		url := fmt.Sprintf("http://127.0.0.1:%d/#token=%s", port, token)
		fmt.Println(url)
		if opts["--no-open"] != true {
			// Only the URL goes to stdout; what the browser prints goes
			// to stderr.
			browser.Stdout = os.Stderr
			go func() {
				if err := browser.OpenURL(url); err != nil {
					fmt.Fprintln(os.Stderr, "Can't open a browser:", err)
				}
			}()
		}
		// Handlers read the body before they run injectors, so only
		// writing waits on them: no WriteTimeout.
		srv := &http.Server{
			Handler:           web.Handler(svc, token, port),
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       time.Minute,
			IdleTimeout:       2 * time.Minute,
		}
		if err := srv.Serve(ln); err != nil {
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
