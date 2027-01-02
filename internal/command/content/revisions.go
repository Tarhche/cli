package content

import (
	"context"
	"encoding/json"

	"github.com/danceable/console"

	"github.com/Tarhche/cli/internal/api"
	"github.com/Tarhche/cli/internal/command"
	"github.com/Tarhche/cli/internal/formatter"
	"github.com/Tarhche/cli/internal/resource"
)

// revisionTable is the table of the revisions of a page.
const revisionTable = `{{.revision}}	{{if .latest}}yes{{end}}	{{.title}}	{{.pattern}}	{{ago .published_at}}	{{ago .created_at}}`

// revisionsCommand lists what one of a resource's things was after each
// change, the latest first.
type revisionsCommand struct {
	cli      *command.Cli
	resource resource.Definition
	group    string

	flags    *console.FlagSet
	allUsers bool
	page     uint
	quiet    bool
	format   string
}

var _ console.Command = &revisionsCommand{}

func newRevisionsCommand(cli *command.Cli, d resource.Definition, group string) *revisionsCommand {
	return &revisionsCommand{cli: cli, resource: d, group: group}
}

func (c *revisionsCommand) Name() string {
	return "revisions"
}

func (c *revisionsCommand) Description() string {
	return "List the revisions of " + indefinite(c.resource)
}

func (c *revisionsCommand) Usage() string {
	return c.group + " revisions [OPTIONS] " + c.resource.KeyUsage()
}

func (c *revisionsCommand) Configure(flags *console.FlagSet) {
	c.flags = flags

	console.Var(flags, &c.allUsers, console.Long("all-users"), "lists those of one of everybody's "+plural(c.resource)+" rather than one's own.", console.Short("A"), console.Default(false))
	console.Var(flags, &c.page, console.Long("page"), "lists only that page, the first being 1, rather than every page.", console.Default(0))
	console.Var(flags, &c.quiet, console.Long("quiet"), "only writes the number of each.", console.Short("q"), console.Default(false))
	console.Var(flags, &c.format, console.Long("format"), `writes them as a table ("table", the default, or "table TEMPLATE"), as JSON ("json"), or through a Go template.`, console.Default(""))
}

func (c *revisionsCommand) Run(ctx context.Context) console.ExitStatus {
	return c.cli.Exit(c.run(ctx))
}

func (c *revisionsCommand) run(ctx context.Context) error {
	if err := command.ExactArgs(c.flags, 1); err != nil {
		return err
	}

	keys, err := parseKeys(c.flags, c.resource)
	if err != nil {
		return err
	}

	client, err := c.cli.Client(ctx)
	if err != nil {
		return err
	}

	path, _, _ := c.resource.Route(resource.OperationRevisions, c.allUsers)
	path = c.resource.Path(path, keys[0])

	raws, err := c.fetch(ctx, client, path)
	if err != nil {
		return failed(c.resource, keys[0], err)
	}

	items, err := decodeAll(raws)
	if err != nil {
		return err
	}

	return formatter.Write(c.cli.Out, items, formatter.Options{
		Format:  c.format,
		Table:   revisionTable,
		Quiet:   c.quiet,
		ID:      "{{.revision}}",
		Headers: map[string]string{"pattern": "PATH", "published_at": "PUBLISHED", "created_at": "CREATED"},
	})
}

// fetch are the revisions listed at path: the page asked for, or every one.
func (c *revisionsCommand) fetch(ctx context.Context, client *api.Client, path string) ([]json.RawMessage, error) {
	if c.page == 0 {
		return api.All[json.RawMessage](ctx, client, path, nil)
	}

	page, err := api.List[json.RawMessage](ctx, client, path, nil, c.page)

	return page.Items, err
}
