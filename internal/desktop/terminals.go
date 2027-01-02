package desktop

import (
	"context"
	"errors"
	"io"

	"github.com/Tarhche/cli/internal/command"
)

// Target is what a terminal, a forwarded port or a copy reaches into: a VM,
// or a container in a Docker VM.
type Target struct {
	// VM is the VM's uuid: for a container, the Docker VM it lives in.
	VM string

	// Container names a container in the VM, by its uuid, its Docker id or
	// its name; empty is the VM itself.
	Container string

	// Way is through whose routes it is found: one's own when it says none.
	Way Way
}

// Is reports whether both are the same workload, however each is found.
func (t Target) Is(other Target) bool {
	return t.VM == other.VM && t.Container == other.Container
}

// TerminalSize is how many rows and columns a terminal has.
type TerminalSize struct {
	Rows uint16
	Cols uint16
}

// TerminalRequest is a terminal to open.
type TerminalRequest struct {
	Target Target

	// Command is what runs on it; empty is a shell: a VM's own (its attach
	// stream), or one run in the container.
	Command []string

	Size TerminalSize
}

// Terminal is a terminal open in a workload.
type Terminal interface {
	// Read reads what the terminal says: io.EOF once it has ended, and a
	// command.StatusError when what ran on it exited with another status
	// than zero.
	Read(p []byte) (int, error)

	// Write types p into the terminal.
	Write(p []byte) (int, error)

	// Resize tells the terminal its new size.
	Resize(size TerminalSize) error

	// Close ends the terminal.
	Close() error
}

// TerminalOpener opens terminals in workloads: a VM's shell (attach), or a
// command on a terminal in a VM or a container (exec), through the
// workload ingress of the context cli talks to.
type TerminalOpener interface {
	// Open opens a terminal that lives as long as ctx, or until it is
	// closed.
	Open(ctx context.Context, cli *command.Cli, request TerminalRequest) (Terminal, error)
}

// Terminals opens terminals in the workloads of the context the app talks
// to.
type Terminals struct {
	workspace *Workspace
	opener    TerminalOpener
}

// NewTerminals is the terminal service of workspace, whose terminals are
// opened by opener.
func NewTerminals(workspace *Workspace, opener TerminalOpener) *Terminals {
	return &Terminals{workspace: workspace, opener: opener}
}

// Open opens a terminal, which lives as long as ctx, or until it is closed.
func (t *Terminals) Open(ctx context.Context, request TerminalRequest) (Terminal, error) {
	return t.opener.Open(ctx, t.workspace.Cli(), request)
}

// TerminalEnd is how a terminal ended: closed, or what ran in it done.
type TerminalEnd struct {
	// Code is the status what ran in it exited with, zero when it ended
	// well.
	Code int

	// Reason says why it ended, when it did not end well.
	Reason string
}

// EndOf is how a terminal ended, err being what reading it last said: well
// once it said all it had, with the status of what ran on it, or failing.
func EndOf(err error) TerminalEnd {
	var status command.StatusError

	switch {
	case errors.Is(err, io.EOF):
		return TerminalEnd{}
	case errors.As(err, &status):
		return TerminalEnd{Code: status.Code, Reason: status.Message}
	default:
		return TerminalEnd{Code: -1, Reason: err.Error()}
	}
}
