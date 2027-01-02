package app

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/Tarhche/cli/internal/desktop"
	"github.com/Tarhche/cli/internal/workload"
)

// composeExample is what a compose file starts as: one service, which is
// enough to say how.
const composeExample = `services:
  web:
    image: nginx:latest
    ports:
      - "8080:80"
`

// stackFields are the fields of the stack form what the API refuses is said
// beside: what is wrong in the compose file is refused under its path in
// it.
var stackFields = beneath{{path: "name", own: "name"}, {path: "compose", own: "compose"}, {path: "vm_uuid", own: "vm"}, {path: "vm", own: "vm"}}

// deployStackPage is a stack to deploy from its compose file, in a Docker
// VM of one's own or a new one.
func deployStackPage(s scope, vm string) fluidui.Element {
	where := newPlacement(vm)
	name, compose := fluidui.NewProperty(""), fluidui.NewProperty(composeExample)
	try := newAttempt(s)
	try.named = stackFields.own

	deploy := func() {
		var made workload.CreatedStack

		try.do(s.estate(desktop.AnybodysWay, func(ctx context.Context, c *workload.Client) error {
			uuid, fresh := where.chosen()

			var err error
			made, err = c.CreateStack(ctx, workload.CreateStackRequest{Name: trimmed(name.Get()), Compose: compose.Get(), VMUUID: uuid, VM: fresh})

			return err
		}), func() {
			said := firstOf(trimmed(name.Get()), "The stack") + " is being deployed"
			if made.VM.Created {
				said += " in a new Docker VM, " + made.VM.Name
			}

			s.told(said + ".")
			s.replace(view{page: pageStacks})
		})
	}

	return formPage(s, "Deploy stack", "Its services, volumes and networks are made in its Docker VM, under the stack's own name.", "The stack could not be deployed", "Deploy", try, deploy,
		card("",
			input("Name", "", fluidui.Input().BindValue(name), try.field("name")),
			where.element(s, try.field("vm")),
			input("Compose file", "Services, volumes and networks, as a compose file says them.",
				fluidui.Textarea().Height(fluidui.Px(280)).WithFontFamily(fluidui.MonospaceFont).BindValue(compose), try.field("compose")),
		),
	)
}
