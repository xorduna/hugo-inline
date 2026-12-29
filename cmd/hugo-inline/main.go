// Command hugo-inline edits a Hugo site live, on the rendered page.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"hugo-inline/internal/server"
)

const usage = `hugo-inline edits a Hugo site live, on the rendered page.
For the desktop app, use hugo-inline-gui.

Usage:
  hugo-inline [serve] [flags]

Flags:
`

func main() {
	// "serve" is the only command, so it is optional: "hugo-inline --site x" works too.
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "serve" {
		args = args[1:]
	} else if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		fmt.Fprint(os.Stderr, usage)
		o := server.Defaults()
		server.Flags(&o).PrintDefaults()
		os.Exit(2)
	}
	o := server.Defaults()
	fs := server.Flags(&o)
	fs.Parse(args)
	if fs.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "hugo-inline: unexpected arguments: %v\n", fs.Args())
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := server.Run(ctx, o, os.Stderr, os.Stderr, nil); err != nil {
		fmt.Fprintln(os.Stderr, "hugo-inline:", err)
		os.Exit(1)
	}
}
