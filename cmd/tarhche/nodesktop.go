//go:build nodesktop || 386 || arm

package main

import (
	"context"
	"errors"

	"github.com/Tarhche/cli/internal/command"
)

// errNoDesktop is a build of the CLI alone: as its image is, where one that
// never loads a window is a static binary, which runs where no C library is,
// and as those of 32-bit machines are, which FluidUI is not made for.
var errNoDesktop = errors.New("this build of tarhche has no desktop app: use the release binary of a 64-bit machine for --desktop")

// openDesktop fails: this build has no desktop app.
func openDesktop(context.Context, *command.Cli) error {
	return unavailableError{err: errNoDesktop}
}
