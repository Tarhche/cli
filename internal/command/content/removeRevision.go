package content

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/danceable/console"

	"github.com/Tarhche/cli/internal/api"
	"github.com/Tarhche/cli/internal/command"
	"github.com/Tarhche/cli/internal/resource"
)

// removeRevisionCommand deletes one or more revisions of one of a resource's
// things, writing the number of each it deleted. One whose only revision is
// deleted goes with it.
type removeRevisionCommand struct {
	cli      *command.Cli
	resource resource.Definition
	group    string

	flags    *console.FlagSet
	allUsers bool
}

var _ console.Command = &removeRevisionCommand{}

func newRemoveRevisionCommand(cli *command.Cli, d resource.Definition, group string) *removeRevisionCommand {
	return &removeRevisionCommand{cli: cli, resource: d, group: group}
}

func (c *removeRevisionCommand) Name() string {
	return "rm-revision"
}

func (c *removeRevisionCommand) Description() string {
	return "Remove one or more revisions of " + indefinite(c.resource) + ", which goes with its only one"
}

func (c *removeRevisionCommand) Usage() string {
	return c.group + " rm-revision [OPTIONS] " + c.resource.KeyUsage() + " REVISION [REVISION...]"
}

func (c *removeRevisionCommand) Configure(flags *console.FlagSet) {
	c.flags = flags

	console.Var(flags, &c.allUsers, console.Long("all-users"), "removes those of one of everybody's "+plural(c.resource)+" rather than one's own.", console.Short("A"), console.Default(false))
}

func (c *removeRevisionCommand) Run(ctx context.Context) console.ExitStatus {
	return c.cli.Exit(c.run(ctx))
}

func (c *removeRevisionCommand) run(ctx context.Context) error {
	if err := command.MinArgs(c.flags, 2); err != nil {
		return err
	}

	key, err := c.resource.ParseKey(c.flags.Arg(0))
	if err != nil {
		return usageError(c.flags, "%s", err)
	}

	revisions := c.flags.Args()[1:]

	for _, revision := range revisions {
		if number, err := strconv.ParseUint(revision, 10, strconv.IntSize); err != nil || number == 0 {
			return usageError(c.flags, "%q is not the number of a revision.", revision)
		}
	}

	client, err := c.cli.Client(ctx)
	if err != nil {
		return err
	}

	path, _, _ := c.resource.Route(resource.OperationRevisions, c.allUsers)
	path = c.resource.Path(path, key)

	var errs []error

	for _, revision := range revisions {
		if err := client.Do(ctx, http.MethodDelete, path+"/"+revision, nil, nil, nil); err != nil {
			if api.IsNotFound(err) {
				err = fmt.Errorf("no such revision of %s: %s", c.flags.Arg(0), revision)
			} else {
				err = fmt.Errorf("revision %s: %w", revision, err)
			}

			errs = append(errs, err)

			continue
		}

		if _, err := fmt.Fprintln(c.cli.Out, revision); err != nil {
			return err
		}
	}

	return errors.Join(errs...)
}
