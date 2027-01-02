package desktop

import (
	"context"

	"github.com/Tarhche/cli/internal/command"
	"github.com/Tarhche/cli/internal/transfer"
)

// CopyRequest is something to copy between this device and a workload: a
// file, or a directory and what is in it.
type CopyRequest struct {
	Target Target

	// Path is where it is in the workload, or is to go.
	Path string

	// LocalPath is where it is on this device, or is to go.
	LocalPath string

	// Progress is told how many bytes of it went by; nil is told nothing.
	Progress func(done int64)
}

// Copier lists the files of workloads and copies between them and this
// device, as docker cp does, through the workload ingress of the context
// cli talks to.
type Copier interface {
	// List is what the directory dir of target holds.
	List(ctx context.Context, cli *command.Cli, target Target, dir string) ([]transfer.Entry, error)

	// CopyIn copies what is at the request's local path into the workload,
	// at its path.
	CopyIn(ctx context.Context, cli *command.Cli, request CopyRequest) error

	// CopyOut copies what is at the request's path in the workload to its
	// local path.
	CopyOut(ctx context.Context, cli *command.Cli, request CopyRequest) error
}

// Files are the files of the workloads of the context the app talks to.
type Files struct {
	workspace *Workspace
	copier    Copier
}

// NewFiles is the file service of workspace, reaching into workloads
// through copier.
func NewFiles(workspace *Workspace, copier Copier) *Files {
	return &Files{workspace: workspace, copier: copier}
}

// List is what the directory dir of target holds, its directories first.
func (f *Files) List(ctx context.Context, target Target, dir string) ([]transfer.Entry, error) {
	return f.copier.List(ctx, f.workspace.Cli(), target, dir)
}

// CopyIn copies what is on this device into a workload.
func (f *Files) CopyIn(ctx context.Context, request CopyRequest) error {
	return f.copier.CopyIn(ctx, f.workspace.Cli(), request)
}

// CopyOut copies what is in a workload to this device.
func (f *Files) CopyOut(ctx context.Context, request CopyRequest) error {
	return f.copier.CopyOut(ctx, f.workspace.Cli(), request)
}
