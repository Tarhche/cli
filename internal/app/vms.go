package app

import (
	"context"
	"strconv"
	"time"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"

	"github.com/Tarhche/cli/internal/api"
	"github.com/Tarhche/cli/internal/desktop"
	"github.com/Tarhche/cli/internal/workload"
)

// estate does something with a client of one's own workload.
func (a *app) estate(do func(ctx context.Context, client *workload.Client) error) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		client, err := a.workloads.Client(ctx)
		if err != nil {
			return err
		}

		return do(ctx, client)
	}
}

// ask reads something with a client of one's own workload.
func ask[T any](a *app, read func(ctx context.Context, client *workload.Client) (T, error)) func(ctx context.Context) (T, error) {
	return func(ctx context.Context) (T, error) {
		client, err := a.workloads.Client(ctx)
		if err != nil {
			var none T

			return none, err
		}

		return read(ctx, client)
	}
}

// paged reads the page of a listing page says, again when that changes.
func paged[T any](s scope, page *fluidui.Property[int], load func(ctx context.Context, client *workload.Client, page uint) (api.Page[T], error)) *query[api.Page[T]] {
	q := read(s, poll, ask(s.app, func(ctx context.Context, client *workload.Client) (api.Page[T], error) {
		return load(ctx, client, uint(max(1, page.Get())))
	}))

	context.AfterFunc(s.ctx, page.Watch(func(int) { q.reload() }))

	return q
}

// pagesOf is how many pages a listing has.
func pagesOf[T any](listing fluidui.Ref[api.Page[T]]) fluidui.Ref[int] {
	return fluidui.Computed(listing, func(p api.Page[T]) int { return int(p.Pagination.TotalPages) })
}

// itemsOf is what a page of a listing holds.
func itemsOf[T any](listing fluidui.Ref[api.Page[T]]) fluidui.Ref[[]T] {
	return fluidui.Computed(listing, func(p api.Page[T]) []T { return p.Items })
}

// filled shows records with build while there are any, and none otherwise.
func filled[T any](s scope, records fluidui.Ref[[]T], none fluidui.Element, build func(s scope) fluidui.Element) fluidui.Element {
	return fillingSlot(s, fluidui.Computed(records, func(all []T) bool { return len(all) > 0 }), func(s scope, some bool) fluidui.Element {
		if !some {
			return none
		}

		return build(s)
	})
}

// vmName is what a VM is called.
func vmName(vm workload.VMManifest) string {
	return firstOf(vm.Metadata.Name, vm.Metadata.Slug, vm.Metadata.UUID)
}

// vmKind is which kind a VM is.
func vmKind(vm workload.VMManifest) string {
	if vm.Docker {
		return workload.KindDocker
	}

	return workload.KindMachine
}

// vmIcon is the icon of a VM of its kind.
func vmIcon(vm workload.VMManifest) lucide.Icon {
	if vm.Docker {
		return lucide.Container
	}

	return lucide.Server
}

// vmLifecycle is how a VM is started, stopped and restarted.
func vmLifecycle(s scope, vm workload.VMManifest, then func()) lifecycle {
	uuid := vm.Metadata.UUID

	return lifecycle{
		interruption: interruptsVM, name: vmName(vm), state: vm.Status.State, may: s.session.access.Get().abilities.VMs, then: then,
		start:   s.estate(func(ctx context.Context, c *workload.Client) error { return c.StartVM(ctx, uuid) }),
		stop:    s.estate(func(ctx context.Context, c *workload.Client) error { return c.StopVM(ctx, uuid) }),
		restart: s.estate(func(ctx context.Context, c *workload.Client) error { return c.RestartVM(ctx, uuid) }),
	}
}

// deleteVM asks whether to delete a VM, and does.
func deleteVM(s scope, vm workload.VMManifest, then func()) {
	uuid := vm.Metadata.UUID

	s.remove(deletion{
		kind: "VM", name: vmName(vm), description: "Its disk goes with it; its snapshots stay.",
		dependents: ask(s.app, func(ctx context.Context, c *workload.Client) (workload.Removal, error) {
			return c.VMDependents(ctx, uuid)
		}),
		do: func(ctx context.Context, cascade, _ bool) error {
			return s.estate(func(ctx context.Context, c *workload.Client) error {
				_, err := c.DeleteVM(ctx, uuid, cascade)

				return err
			})(ctx)
		},
		then: then,
	})
}

// vmsPage are one's VMs: machines and Docker VMs, and what the session may
// do with them.
func vmsPage(s scope) fluidui.Element {
	may := s.session.access.Get().abilities
	page := fluidui.NewProperty(1)
	vms := paged(s, page, func(ctx context.Context, c *workload.Client, page uint) (api.Page[workload.VMManifest], error) {
		return c.VMPage(ctx, page)
	})

	create := button("Create VM", lucide.Plus, fluidui.Default, func() { s.open(view{page: pageCreateVM}) })

	var actions []fluidui.Element

	none := "You have none, and your roles do not let you create one."

	if may.VMs.Create {
		actions = append(actions, create)
		none = "Create one to run something, or to run containers in."
	}

	listing := table[workload.VMManifest]{
		key:     func(vm workload.VMManifest) string { return vm.Metadata.UUID },
		icon:    vmIcon,
		title:   vmName,
		heading: "Name",
		detail:  func(vm workload.VMManifest) string { return vm.Metadata.Slug },
		brief: func(vm workload.VMManifest) string {
			return joined(vmKind(vm), resourcesText(vm.Spec.Resources))
		},
		fields: []field[workload.VMManifest]{
			{title: "Kind", width: 78, text: vmKind},
			{title: "Image", text: func(vm workload.VMManifest) string { return vm.Spec.Image }},
			{title: "Size", width: 180, text: func(vm workload.VMManifest) string { return resourcesText(vm.Spec.Resources) }},
			{title: "Created", width: 100, text: func(vm workload.VMManifest) string { return ago(vm.Metadata.CreatedAt) }},
		},
		state: func(vm workload.VMManifest) (string, string) { return vm.Status.State, vm.Status.Reason },
		actions: func(vm workload.VMManifest) []action {
			return append(vmLifecycle(s, vm, vms.reload).actions(s), offered(
				action{title: "Delete", icon: lucide.Trash, severe: true, do: when(may.VMs.Delete, func() { deleteVM(s, vm, vms.reload) })},
			)...)
		},
	}

	if may.VMs.Show {
		listing.open = func(vm workload.VMManifest) { s.open(view{page: pageVM, vm: vm.Metadata.UUID}) }
	}

	return fluidui.NewFlex(filling(),
		header("VMs", "Machines a terminal is opened in, and Docker VMs containers and stacks run in.", actions...),
		vms.shown(s, "Your VMs could not be read", func(s scope, read fluidui.Ref[api.Page[workload.VMManifest]]) fluidui.Element {
			all := itemsOf(read)

			return filled(s, all, nothing(lucide.Server, "No VMs yet", none), func(s scope) fluidui.Element {
				return fluidui.NewFlex(filling(), listing.element(s, all), pager(s, pagesOf(read), page))
			})
		}),
	)
}

// vmPage is one of one's VMs: what it is, its log, a terminal in it, what
// it uses, its files and its ports, each as far as the session may, and
// what it may do with it.
func vmPage(s scope, uuid string) fluidui.Element {
	abilities := s.session.access.Get().abilities
	may := abilities.VMs
	target := desktop.Target{VM: uuid}
	vm := read(s, poll, ask(s.app, func(ctx context.Context, c *workload.Client) (workload.VMManifest, error) { return c.VM(ctx, uuid) }))

	return detailed(s, vm, "VM", "The VM could not be read", func(s scope, now fluidui.Ref[workload.VMManifest]) fluidui.Element {
		head := headOf(s, now, func(vm workload.VMManifest) headline {
			return headline{name: vmName(vm), description: joined(vmKindText(vm), firstOf(vm.Metadata.Slug, uuid)), state: vm.Status.State, reason: vm.Status.Reason}
		}, func(shown workload.VMManifest) (first, more []action) {
			return vmLifecycle(s, shown, vm.reload).actions(s), offered(
				action{title: "Take a snapshot", icon: lucide.Camera, do: when(abilities.Snapshots.Create, func() { takeSnapshot(s, shown) })},
				action{title: "Restore a snapshot", icon: lucide.ArchiveRestore, do: when(may.Restore, func() { restoreVM(s, shown) })},
				action{title: "Delete", icon: lucide.Trash, severe: true, do: when(may.Delete, func() { deleteVM(s, shown, s.goneBack) })},
			)
		})

		// Which kind a VM is never changes, nor the ports it publishes while
		// it is shown but by being read again.
		docker := now.Get().Docker
		ports := func() []uint {
			if may.Forward {
				return now.Get().Spec.Ports
			}

			return nil
		}

		return fluidui.NewFlex(filling(), head, panels(s,
			panel{title: "Overview", build: func(s scope, _ fluidui.Ref[bool]) fluidui.Element { return scrolling(vmFacts(s, now)) }},
			panel{title: "Logs", hidden: !may.Logs, build: func(s scope, active fluidui.Ref[bool]) fluidui.Element {
				return logsPanel(s, active, func(ctx context.Context, query workload.LogsQuery) (workload.Logs, error) {
					return ask(s.app, func(ctx context.Context, c *workload.Client) (workload.Logs, error) {
						return c.VMLogs(ctx, uuid, query)
					})(ctx)
				})
			}},
			panel{title: "Terminal", hidden: !may.Attach, build: func(s scope, active fluidui.Ref[bool]) fluidui.Element { return terminalPanel(s, active, target) }},
			panel{title: "Stats", hidden: !may.Usage, build: func(s scope, active fluidui.Ref[bool]) fluidui.Element { return vmStats(s, active, now) }},
			panel{title: "Files", hidden: !may.Exec, build: func(s scope, _ fluidui.Ref[bool]) fluidui.Element { return filesPanel(s, target, vmName(now.Get())) }},
			panel{title: "Ports", hidden: !may.Forward && (!docker || !may.Exec), build: func(s scope, active fluidui.Ref[bool]) fluidui.Element {
				return portsPanel(s, active, target, ports(), portsHint(docker, may.Forward, may.Exec))
			}},
		))
	})
}

// portsHint is which of a VM's ports the session may forward: those it
// publishes, under the forward permission, and a Docker VM's others,
// relayed from inside it under the exec one.
func portsHint(docker, forward, exec bool) string {
	switch {
	case !docker || !exec:
		return "A VM forwards the ports it publishes."
	case forward:
		return "A VM forwards the ports it publishes, and a Docker VM relays any other from inside it."
	default:
		return "A Docker VM relays the ports it does not publish from inside it."
	}
}

// vmKindText is which kind a VM is, in a word or two.
func vmKindText(vm workload.VMManifest) string {
	if vm.Docker {
		return "Docker VM"
	}

	return "Machine"
}

// vmFacts is what a VM is and where it is.
func vmFacts(s scope, now fluidui.Ref[workload.VMManifest]) fluidui.Element {
	return slot(s, fluidui.Computed(now, func(vm workload.VMManifest) workload.VMManifest {
		vm.Status.Stats, vm.Status.ObservedAt = nil, time.Time{}

		return vm
	}), func(s scope, vm workload.VMManifest) fluidui.Element {
		disk := ", as its image left it on every start"
		if vm.Spec.PersistentDisk {
			disk = ", kept across restarts"
		}

		known := []fact{
			{name: "Image", value: vm.Spec.Image},
			{name: "vCPUs", value: strconv.FormatUint(uint64(vm.Spec.Resources.CPUs), 10)},
			{name: "Memory", value: sizeText(vm.Spec.Resources.Memory)},
			{name: "Disk", value: sizeText(vm.Spec.Resources.Disk) + disk},
			{name: "Ports", value: numbersText(vm.Spec.Ports)},
			{name: "Network", value: "ingress " + vm.Spec.Network.Ingress + ", egress " + vm.Spec.Network.Egress},
			{name: "Kept", value: lifetimeText(vm.Metadata.Lifetime)},
			{name: "Expires", value: whenText(vm.Metadata.ExpiresAt)},
			{name: "Started", value: whenText(vm.Status.StartedAt)},
			{name: "Created", value: whenText(vm.Metadata.CreatedAt)},
			{name: "Node", value: vm.Metadata.Node},
			{name: "UUID", value: vm.Metadata.UUID},
			{name: "Labels", value: labelsText(vm.Metadata.Labels)},
		}

		if vm.Spec.Source != nil {
			known = append(known, fact{name: "From the snapshot", value: vm.Spec.Source.Snapshot})
		}

		parts := []fluidui.Element{card("", facts(known...))}

		if len(vm.URLs) > 0 {
			served := make([]fluidui.Element, len(vm.URLs))
			for i, url := range vm.URLs {
				served[i] = link(url.URL, func() { s.browse(url.URL) })
			}

			parts = append(parts, card("Served at", served...))
		}

		return column(14, parts...)
	})
}
