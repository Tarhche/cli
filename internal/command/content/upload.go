package content

import (
	"context"
	"errors"
	"fmt"

	"github.com/danceable/console"

	"github.com/Tarhche/cli/internal/command"
	"github.com/Tarhche/cli/internal/file"
)

// uploadCommand uploads files, each as a multipart form streamed from its
// file, and writes the uuid each was given.
type uploadCommand struct {
	cli   *command.Cli
	group string

	flags *console.FlagSet
}

var _ console.Command = &uploadCommand{}

func newUploadCommand(cli *command.Cli, group string) *uploadCommand {
	return &uploadCommand{cli: cli, group: group}
}

func (c *uploadCommand) Name() string {
	return "upload"
}

func (c *uploadCommand) Description() string {
	return "Upload one or more files"
}

func (c *uploadCommand) Usage() string {
	return c.group + " upload PATH [PATH...]"
}

func (c *uploadCommand) Configure(flags *console.FlagSet) {
	c.flags = flags
}

func (c *uploadCommand) Run(ctx context.Context) console.ExitStatus {
	return c.cli.Exit(c.run(ctx))
}

func (c *uploadCommand) run(ctx context.Context) error {
	if err := command.MinArgs(c.flags, 1); err != nil {
		return err
	}

	client, err := c.cli.Client(ctx)
	if err != nil {
		return err
	}

	var errs []error

	for _, path := range c.flags.Args() {
		uuid, err := file.Upload(ctx, client, path, nil)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))

			continue
		}

		if _, err := fmt.Fprintln(c.cli.Out, uuid); err != nil {
			return err
		}
	}

	return errors.Join(errs...)
}
