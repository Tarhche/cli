package app

import (
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"

	"github.com/Tarhche/cli/internal/desktop"
	"github.com/Tarhche/cli/internal/workload"
)

// forwardsPoll is how often the forwards are read again, while they are
// shown.
const forwardsPoll = 3 * time.Second

// portOf is the port text says, 0 when it says none.
func portOf(text string) uint16 {
	port, err := strconv.ParseUint(trimmed(text), 10, 16)
	if err != nil {
		return 0
	}

	return uint16(port)
}

// portForm asks for a port in a workload and one on this device, and
// forwards them.
type portForm struct {
	s     scope
	port  *fluidui.Property[string]
	local *fluidui.Property[string]
	try   *attempt
	then  func()
}

func newPortForm(s scope, then func()) *portForm {
	return &portForm{s: s, port: fluidui.NewProperty(""), local: fluidui.NewProperty("0"), try: newAttempt(s), then: then}
}

// inputs are what is asked for.
func (f *portForm) inputs(hint string) fluidui.Element {
	return beside(
		input("Port in it", hint, fluidui.Input().Placeholder("8080").BindValue(f.port), f.try.field("port")),
		input("Port on this device", "0 takes any free one", fluidui.Input().BindValue(f.local), f.try.field("local_port")),
	)
}

// foot is what forwards it, and why it could not be.
func (f *portForm) foot(target func() (desktop.Target, bool)) fluidui.Element {
	return column(10,
		failureLine("The port could not be forwarded", f.try.failure),
		foot(f.try.button("Forward", lucide.Cable, fluidui.Default, func() {
			into, chosen := target()
			if !chosen {
				f.try.failure.Set("Choose what to forward a port of.")

				return
			}

			f.try.do(func(context.Context) error {
				started, err := f.s.forwards.Start(desktop.ForwardRequest{Target: into, Port: portOf(f.port.Get()), LocalPort: portOf(f.local.Get())})
				if err != nil {
					return err
				}

				f.s.told("Port " + strconv.Itoa(int(started.Port)) + " is forwarded to " + started.Address)

				return nil
			}, f.then)
		})),
	)
}

// offeredPorts are ports to press rather than type.
func offeredPorts(ports []uint, chosen *fluidui.Property[string]) fluidui.Element {
	offered := make([]string, len(ports))
	for i, port := range ports {
		offered[i] = strconv.FormatUint(uint64(port), 10)
	}

	return offeredWords(offered, chosen)
}

// readForwards are the forwards there are, as far as only says so.
func readForwards(s scope, active fluidui.Ref[bool], only func(desktop.Forward) bool) *query[[]desktop.Forward] {
	return readWhile(s, forwardsPoll, active, func(context.Context) ([]desktop.Forward, error) {
		return slices.DeleteFunc(s.forwards.List(), func(f desktop.Forward) bool { return !only(f) }), nil
	})
}

// forwardsTable lists forwards, with what each reaches into when it is said.
func forwardsTable(s scope, withTarget bool, reload func()) table[desktop.Forward] {
	into := func(f desktop.Forward) string {
		if len(f.Target.Container) > 0 {
			return f.Target.Container + " in " + f.Target.VM
		}

		return f.Target.VM
	}

	listing := table[desktop.Forward]{
		key:     func(f desktop.Forward) string { return f.ID },
		icon:    func(desktop.Forward) lucide.Icon { return lucide.Cable },
		title:   func(f desktop.Forward) string { return f.Address },
		heading: "On this device",
		brief:   func(f desktop.Forward) string { return joined("port "+strconv.Itoa(int(f.Port)), ago(f.StartedAt)) },
		fields: []field[desktop.Forward]{
			{title: "Port", width: 70, text: func(f desktop.Forward) string { return strconv.Itoa(int(f.Port)) }},
			{title: "Started", width: 110, text: func(f desktop.Forward) string { return ago(f.StartedAt) }},
		},
		actions: func(f desktop.Forward) []action {
			return []action{
				{title: "Open in the browser", icon: lucide.ExternalLink, do: func() { s.browse("http://" + f.Address) }},
				{title: "Copy the address", icon: lucide.Copy, do: func() { s.host.Copy(f.Address) }},
				{title: "Stop", icon: lucide.Square, severe: true, do: func() {
					s.act("Stopping the forward", func(context.Context) error { return s.forwards.Stop(f.ID) }, reload)
				}},
			}
		},
		open: func(f desktop.Forward) func() { return func() { s.browse("http://" + f.Address) } },
	}

	if withTarget {
		listing.fields = append([]field[desktop.Forward]{
			{title: "Workload", text: into},
			{title: "Context", width: 110, text: func(f desktop.Forward) string { return f.Context }},
		}, listing.fields...)
	}

	return listing
}

// portsPanel forwards a workload's ports to this device, and lists those
// that are.
func portsPanel(s scope, active fluidui.Ref[bool], target desktop.Target, ports []uint, hint string) fluidui.Element {
	forwards := readForwards(s, active, func(f desktop.Forward) bool { return f.Target.Is(target) })
	form := newPortForm(s, forwards.reload)

	if len(ports) > 0 {
		form.port.Set(strconv.FormatUint(uint64(ports[0]), 10))
	}

	parts := []fluidui.Element{quiet(hint).Fluid()}
	if len(ports) > 0 {
		parts = append(parts, offeredPorts(ports, form.port))
	}

	parts = append(parts, form.inputs(""), form.foot(func() (desktop.Target, bool) { return target, true }))

	return scrolling(card("Forward a port", parts...), slot(s, fluidui.Computed(forwards.value(), func(all []desktop.Forward) bool { return len(all) > 0 }), func(s scope, some bool) fluidui.Element {
		if !some {
			return fluidui.FlexRow()
		}

		return forwardsTable(s, false, forwards.reload).hugging(s, forwards.value())
	}))
}

// The kinds of workload a port is forwarded of.
const (
	forwardVM        = "vm"
	forwardContainer = "container"
)

// forwardKinds are what the session may forward a port of: one's own VMs, a
// port one publishes under the forward permission and a Docker VM's others
// under the exec one, and one's own containers, under the exec permission of
// their Docker VM, which relays them. A port of somebody else's is forwarded
// where it is shown.
func forwardKinds(may desktop.Abilities) []string {
	var kinds []string

	if may.VMs.Of(false).Open() && (may.ForwardPorts || may.Exec) {
		kinds = append(kinds, forwardVM)
	}

	if may.Containers.Mine && may.Exec {
		kinds = append(kinds, forwardContainer)
	}

	return kinds
}

// forwardable is a workload a port may be forwarded of.
type forwardable struct {
	key    string
	name   string
	target desktop.Target
	ports  []uint
}

// forwardables are one's own workloads of a kind a port may be forwarded of.
func forwardables(s scope, kind string) func(ctx context.Context) ([]forwardable, error) {
	may := s.session.access.Get().abilities

	if kind == forwardVM {
		own := vmsOf(s, false, false)

		return func(ctx context.Context) ([]forwardable, error) {
			vms, err := own(ctx)
			if err != nil {
				return nil, err
			}

			var all []forwardable

			for _, vm := range vms {
				can := may.VM(vm, true)
				if !can.Forward.Open() && (!vm.Docker || !can.Exec.Open()) {
					continue
				}

				one := forwardable{key: vm.Metadata.UUID, name: vmName(vm), target: desktop.Target{VM: vm.Metadata.UUID, Way: may.ReadVM(vm.Metadata.UUID)}}
				if can.Forward.Open() {
					one.ports = vm.Spec.Ports
				}

				all = append(all, one)
			}

			return all, nil
		}
	}

	return ask(s.app, desktop.OwnWay, func(ctx context.Context, c *workload.Client) ([]forwardable, error) {
		containers, err := c.Containers(ctx, "")
		if err != nil {
			return nil, err
		}

		var all []forwardable

		for _, container := range containers {
			id := containerID(container)
			if !may.Container(container.VMUUID, id, true).Exec.Open() {
				continue
			}

			one := forwardable{
				key: container.VMUUID + "/" + id, name: containerName(container) + " in " + container.VMName,
				target: desktop.Target{VM: container.VMUUID, Container: id, Way: desktop.OwnWay},
			}

			for _, port := range container.Spec.Ports {
				one.ports = append(one.ports, port.ContainerPort)
			}

			all = append(all, one)
		}

		return all, nil
	})
}

// forwardsPage are the ports forwarded to this device, and a port to
// forward.
func forwardsPage(s scope) fluidui.Element {
	forwards := readForwards(s, nil, func(desktop.Forward) bool { return true })

	return fluidui.NewFlex(filling(),
		header("Port forwards", "Ports of your workloads, reached on this device for as long as the app runs."),
		scrolling(
			forwardForm(s, forwards.reload),
			slot(s, fluidui.Computed(forwards.value(), func(all []desktop.Forward) bool { return len(all) > 0 }), func(s scope, some bool) fluidui.Element {
				if !some {
					return nothing(lucide.Cable, "Nothing is forwarded", "Forward a port of a VM or a container to reach it here.")
				}

				return forwardsTable(s, true, forwards.reload).hugging(s, forwards.value())
			}),
		),
	)
}

// forwardForm is a port of a VM or of a container to forward, as far as the
// session may.
func forwardForm(s scope, then func()) fluidui.Element {
	may := s.session.access.Get().abilities
	kinds := forwardKinds(may)
	kind, chosen := fluidui.NewProperty(kinds[0]), fluidui.NewProperty("")
	form := newPortForm(s, then)
	known := fluidui.NewProperty([]forwardable(nil))

	s.ends(kind.Watch(func(string) { chosen.Set("") }))
	s.ends(chosen.Watch(func(key string) {
		if at := slices.IndexFunc(known.Get(), func(f forwardable) bool { return f.key == key }); at >= 0 && len(known.Get()[at].ports) > 0 {
			form.port.Set(strconv.FormatUint(uint64(known.Get()[at].ports[0]), 10))
		}
	}))

	parts := []fluidui.Element{}
	if len(kinds) > 1 {
		parts = append(parts, choice(kind, option{value: forwardVM, text: "Of a VM"}, option{value: forwardContainer, text: "Of a container"}))
	}

	parts = append(parts,
		slot[string](s, kind, func(s scope, kind string) fluidui.Element {
			all := read(s, 0, forwardables(s, kind))

			return slot[reading[[]forwardable]](s, all.state, func(s scope, r reading[[]forwardable]) fluidui.Element {
				known.Set(r.Value)

				options := make([]fluidui.SelectOption, len(r.Value))
				for i, one := range r.Value {
					options[i] = fluidui.SelectOption{Value: one.key, Label: one.name}
				}

				name := "VM"
				if kind == forwardContainer {
					name = "Container"
				}

				return input(name, "", picked(options, "Choose one", chosen), fluidui.NewProperty(r.Failure))
			})
		}),
		form.inputs(""),
		form.foot(func() (desktop.Target, bool) {
			at := slices.IndexFunc(known.Get(), func(f forwardable) bool { return f.key == chosen.Get() })
			if at < 0 {
				return desktop.Target{}, false
			}

			return known.Get()[at].target, true
		}),
	)

	return card("Forward a port", parts...)
}
