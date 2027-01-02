package app

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/Tarhche/cli/internal/workload"
)

// The ways something finds a Docker VM to run in.
const (
	placedExisting = "existing"
	placedNew      = "new"
)

// placement is where a container or a stack runs: a Docker VM one has, or a
// new one.
type placement struct {
	how  *fluidui.Property[string]
	vm   *fluidui.Property[string]
	name *fluidui.Property[string]
}

// newPlacement is a placement in vm, or in a new VM when it names none.
func newPlacement(vm string) placement {
	how := placedNew
	if len(vm) > 0 {
		how = placedExisting
	}

	return placement{how: fluidui.NewProperty(how), vm: fluidui.NewProperty(vm), name: fluidui.NewProperty("")}
}

// element asks for it: among one's Docker VMs, when the session may list
// them, or by the name of a new one.
func (p placement) element(s scope, refused fluidui.Ref[string]) fluidui.Element {
	named := fluidui.Input().Placeholder("Its name, which the workload picks when it is left empty").BindValue(p.name)
	if !s.session.access.Get().abilities.VMs.List {
		p.how.Set(placedNew)

		return input("Runs in a new Docker VM", "", named, refused)
	}

	vms := read(s, 0, ask(s.app, func(ctx context.Context, c *workload.Client) ([]workload.VMManifest, error) { return c.DockerVMs(ctx) }))

	return input("Runs in", "", column(8,
		choice(p.how, option{value: placedExisting, text: "A Docker VM of mine"}, option{value: placedNew, text: "A new Docker VM"}),
		slot[string](s, p.how, func(s scope, how string) fluidui.Element {
			if how == placedNew {
				return named.Fluid().AccessibleName("Name of the new Docker VM")
			}

			return slot[reading[[]workload.VMManifest]](s, vms.state, func(_ scope, r reading[[]workload.VMManifest]) fluidui.Element {
				options, placeholder := dockerVMOptions(r)

				return picked(options, placeholder, p.vm).Fluid().AccessibleName("Docker VM")
			})
		}),
	), refused)
}

// chosen is where, as the API takes it: the Docker VM's uuid, or the new
// one, or neither for a new one the workload names.
func (p placement) chosen() (string, *workload.NewDockerVM) {
	if p.how.Get() == placedExisting {
		return p.vm.Get(), nil
	}

	if name := trimmed(p.name.Get()); len(name) > 0 {
		return "", &workload.NewDockerVM{Name: name}
	}

	return "", nil
}
