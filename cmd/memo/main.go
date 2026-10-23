// Command memo is the CLI transport of memo: it answers lookups over the
// stores it is given.
package main

import (
	"fmt"
	"os"

	"github.com/docopt/docopt-go"

	"github.com/orbit-online/agent-memos/transport"
)

const usage = `memo - instructions selected by what the work is about

Usage:
  memo get [--store=PATH]... [NOTIFICATION]
  memo list [--store=PATH]... [NAME]
  memo check [--store=PATH]...
  memo -h | --help

Commands:
  get    The memos that cover NOTIFICATION, written as N in ` + "`memo:get:N`" + `
  list   Attribute names, or the values of NAME, as ` + "`memo:list[:N]`" + `
  check  Report the stores' problems and likely mistakes

Options:
  --store=PATH  A store to load; repeat it for several, in store order
  -h --help     Show this help
`

func main() {
	opts, err := docopt.ParseDoc(usage)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	stores, _ := opts["--store"].([]string)
	svc := transport.New(stores)
	switch {
	case opts["get"] == true:
		n, _ := opts["NOTIFICATION"].(string)
		os.Stdout.Write(svc.Get([]byte(n)))
	case opts["list"] == true:
		name, _ := opts["NAME"].(string)
		os.Stdout.Write(svc.List(name))
	case opts["check"] == true:
		report, ok := svc.Check()
		os.Stdout.Write(report)
		if !ok {
			os.Exit(1)
		}
	}
}
