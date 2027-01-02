package app

import (
	"context"
	"slices"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"

	"github.com/Tarhche/cli/internal/desktop"
	"github.com/Tarhche/cli/internal/workload"
)

// restartPolicies are the restart policies docker takes; the first is its
// own.
var restartPolicies = []fluidui.SelectOption{
	{Value: "default", Label: "Docker's default (no)"},
	{Value: "no", Label: "Never"},
	{Value: "always", Label: "Always"},
	{Value: "unless-stopped", Label: "Unless stopped"},
	{Value: "on-failure", Label: "On failure"},
}

// containerFields are the fields of the container form what the API refuses
// is said beside.
var containerFields = beneath{
	{path: "vm_uuid", own: "vm"}, {path: "vm", own: "vm"}, {path: "image", own: "image"}, {path: "name", own: "name"},
	{path: "command", own: "command"}, {path: "entrypoint", own: "command"}, {path: "env", own: "env"}, {path: "ports", own: "ports"},
	{path: "restart_policy", own: "restart"}, {path: "cpus", own: "cpus"}, {path: "memory", own: "memory"},
}

// publishing is a port of a container published on its VM.
type publishing struct {
	id                        string
	container, host, protocol *fluidui.Property[string]
}

// containerForm is what a container to run is asked for with.
type containerForm struct {
	where placement

	image, name, command, env *fluidui.Property[string]
	restart, cpus, memory     *fluidui.Property[string]

	ports *fluidui.Property[[]publishing]
}

func newContainerForm(vm string) *containerForm {
	return &containerForm{
		where: newPlacement(vm),
		image: fluidui.NewProperty(""), name: fluidui.NewProperty(""), command: fluidui.NewProperty(""), env: fluidui.NewProperty(""),
		restart: fluidui.NewProperty(restartPolicies[0].Value), cpus: fluidui.NewProperty(""), memory: fluidui.NewProperty(""),
		ports: fluidui.NewProperty([]publishing(nil)),
	}
}

// request is the container asked for, as the API takes it.
func (f *containerForm) request() workload.CreateContainerRequest {
	vm, made := f.where.chosen()
	request := workload.CreateContainerRequest{
		VMUUID: vm, VM: made, Image: trimmed(f.image.Get()), Name: trimmed(f.name.Get()),
		Command: wordsIn(f.command.Get()), Env: linesIn(f.env.Get()),
		CPUs: numberIn(f.cpus.Get()), Memory: uint64(numberIn(f.memory.Get()) * mebibyte),
	}

	if policy := f.restart.Get(); policy != restartPolicies[0].Value {
		request.RestartPolicy = policy
	}

	for _, port := range f.ports.Get() {
		if inside := portOf(port.container.Get()); inside > 0 {
			request.Ports = append(request.Ports, workload.PortBinding{ContainerPort: uint(inside), HostPort: uint(portOf(port.host.Get())), Protocol: port.protocol.Get()})
		}
	}

	return request
}

// runContainerPage is a container to run, in a Docker VM of one's own or a
// new one.
func runContainerPage(s scope, vm string) fluidui.Element {
	may := s.session.access.Get().abilities
	form := newContainerForm(vm)
	try := newAttempt(s)
	try.named = containerFields.own

	run := func() {
		var made workload.CreatedContainer

		try.do(s.estate(desktop.AnybodysWay, func(ctx context.Context, c *workload.Client) error {
			var err error
			made, err = c.CreateContainer(ctx, form.request())

			return err
		}), func() {
			if id := containerID(made.Container); len(id) > 0 && len(made.VM.UUID) > 0 && may.ReadContainer(id).Open() {
				s.replace(view{page: pageContainer, vm: made.VM.UUID, id: id})

				return
			}

			s.replace(view{page: pageContainers})
		})
	}

	return formPage(s, "Run container", "Its image is pulled first when its Docker VM does not hold it.", "The container could not be run", "Run", try, run,
		card("",
			form.where.element(s, try.field("vm")),
			beside(
				input("Image", "", fluidui.Input().Placeholder("nginx:latest").BindValue(form.image), try.field("image")),
				input("Name", "", fluidui.Input().Placeholder("Docker picks one when it is left empty").BindValue(form.name), try.field("name")),
			),
			input("Command", "What it runs instead of what its image says, as a shell would split it.", fluidui.Input().BindValue(form.command), try.field("command")),
			input("Environment", "One KEY=value a line.", fluidui.Textarea().Height(fluidui.Px(76)).WithFontFamily(fluidui.MonospaceFont).BindValue(form.env), try.field("env")),
		),
		publishedPorts(s, form, try.field("ports")),
		card("", beside(
			input("Restarts", "", picked(restartPolicies, "", form.restart), try.field("restart")),
			input("CPUs", "None is the VM's", fluidui.Input().BindValue(form.cpus), try.field("cpus")),
			input("Memory, in MiB", "None is the VM's", fluidui.Input().BindValue(form.memory), try.field("memory")),
		)),
	)
}

// publishedPorts are the ports of a container to publish on its VM.
func publishedPorts(s scope, form *containerForm, refused fluidui.Ref[string]) fluidui.Element {
	another := func() {
		form.ports.Update(func(ports []publishing) []publishing {
			return append(ports, publishing{id: s.newID("port"), container: fluidui.NewProperty(""), host: fluidui.NewProperty(""), protocol: fluidui.NewProperty("tcp")})
		})
	}

	shown := slot(s, fluidui.Computed(form.ports, func(ports []publishing) []string {
		ids := make([]string, len(ports))
		for i, port := range ports {
			ids[i] = port.id
		}

		return ids
	}), func(_ scope, _ []string) fluidui.Element {
		var rows []fluidui.Element

		for _, port := range form.ports.Get() {
			rows = append(rows, fluidui.FlexRow(
				input("Container port", "", fluidui.Input().Placeholder("80").BindValue(port.container), nil).Grow(1).Basis(fluidui.Px(90)),
				input("VM port", "", fluidui.Input().Placeholder("any").BindValue(port.host), nil).Grow(1).Basis(fluidui.Px(90)),
				input("Protocol", "", picked(words("tcp", "udp"), "", port.protocol), nil).Width(fluidui.Px(84)).NoShrink(),
				labelled(iconButton(lucide.Trash, "Remove the port", func() {
					form.ports.Update(func(ports []publishing) []publishing {
						return slices.DeleteFunc(ports, func(one publishing) bool { return one.id == port.id })
					})
				})),
			).Gap(10).Fluid().NoShrink())
		}

		return column(10, rows...)
	})

	return card("",
		row(8, heading("Ports").Grow(1), button("Publish a port", lucide.Plus, fluidui.Outline, another)).Fluid(),
		quiet("A port published on the VM is reached from outside when the VM serves it through the ingress too.").Fluid(),
		shown,
		refusal(refused),
	)
}
