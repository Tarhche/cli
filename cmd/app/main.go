// Command app is the app of tarhche alone, without its command line: what
// phones and tablets are given, where there is no terminal to run one in. The
// app of a computer is the tarhche binary itself, started with --desktop.
package main

import (
	"context"
	"io"
	"log"
	"strings"

	"github.com/Tarhche/cli/internal/app"
	"github.com/Tarhche/cli/internal/command"
)

func main() {
	cli := command.NewCli(strings.NewReader(""), io.Discard, io.Discard)
	cli.Globals.ConfigDir = app.Dir()

	if err := app.Run(context.Background(), cli); err != nil {
		log.Fatal(err)
	}
}
