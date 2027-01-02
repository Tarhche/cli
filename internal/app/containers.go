package app

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"

	"github.com/Tarhche/cli/internal/desktop"
	"github.com/Tarhche/cli/internal/workload"
)

// containerID is what identifies a container in its Docker VM: its uuid,
// else its Docker id.
func containerID(c workload.ContainerManifest) string {
	return firstOf(c.Metadata.UUID, c.Status.ID, c.DockerName())
}

// containerName is what a container is called.
func containerName(c workload.ContainerManifest) string {
	return firstOf(c.DockerName(), containerID(c))
}

// why is why something is in the state it is in, when that is known.
func why(failure *workload.Failure, reason string) string {
	if failure != nil && len(failure.Message) > 0 {
		return failure.Message
	}

	return reason
}

// portsText are a container's ports, as docker ps shows them:
// 8080->80/tcp.
func portsText(c workload.ContainerManifest) string {
	ports := c.Status.Ports
	if ports == nil {
		ports = c.Spec.Ports
	}

	said := make([]string, len(ports))

	for i, p := range ports {
		said[i] = strconv.Itoa(int(p.ContainerPort)) + "/" + firstOf(p.Protocol, "tcp")
		if p.HostPort > 0 {
			said[i] = strconv.Itoa(int(p.HostPort)) + "->" + said[i]
		}
	}

	return strings.Join(said, ", ")
}

// containerLifecycle is how a container in vm is started, stopped and
// restarted, each the way it may be.
func containerLifecycle(s scope, vm string, c workload.ContainerManifest, may desktop.KindAbilities, then func()) lifecycle {
	id := containerID(c)

	return lifecycle{
		interruption: interruptsContainer, name: containerName(c), state: c.Status.State, may: may, then: then,
		start:   s.estate(may.Start, func(ctx context.Context, c *workload.Client) error { return c.StartContainer(ctx, vm, id) }),
		stop:    s.estate(may.Stop, func(ctx context.Context, c *workload.Client) error { return c.StopContainer(ctx, vm, id) }),
		restart: s.estate(may.Restart, func(ctx context.Context, c *workload.Client) error { return c.RestartContainer(ctx, vm, id) }),
	}
}

// deleteContainer asks whether to delete a container in vm, and does, the
// way way.
func deleteContainer(s scope, vm string, c workload.ContainerManifest, way desktop.Way, then func()) {
	id := containerID(c)

	s.remove(deletion{
		kind: "container", name: containerName(c), force: "Delete it though it runs", then: then,
		do: func(ctx context.Context, _, force bool) error {
			return s.estate(way, func(ctx context.Context, c *workload.Client) error { return c.DeleteContainer(ctx, vm, id, force) })(ctx)
		},
	})
}

// ownedContainer is a container, and whose it is: its Docker VM's owner's,
// which it does not say itself.
type ownedContainer struct {
	workload.ContainerManifest

	owner     string
	ownerName *workload.Owner
}

// containerOwners are whose containers are, by the Docker VM they are in, as
// far as the session may read it.
type containerOwners struct {
	s     scope
	known map[string]workload.VMManifest
}

// of are containers and whose they are, when asked says it is to be known.
// The VMs are read once, and again when one is there that was not: whose a
// VM is never changes.
func (k *containerOwners) of(ctx context.Context, containers []workload.ContainerManifest, asked bool) []ownedContainer {
	unknown := func(c workload.ContainerManifest) bool {
		_, known := k.known[c.VMUUID]

		return !known
	}

	if asked && slices.ContainsFunc(containers, unknown) && k.s.session.access.Get().abilities.VMs.Everyone {
		if vms, err := vmsOf(k.s, true, true)(ctx); err == nil {
			k.known = make(map[string]workload.VMManifest, len(vms))
			for _, vm := range vms {
				k.known[vm.Metadata.UUID] = vm
			}
		}
	}

	all := make([]ownedContainer, len(containers))

	for i, c := range containers {
		vm := k.known[c.VMUUID]
		all[i] = ownedContainer{ContainerManifest: c, owner: vm.Metadata.OwnerUUID, ownerName: vm.Owner}
	}

	return all
}

// containersPage are the containers, one's own or everybody's, across their
// Docker VMs, and what the session may do with each.
func containersPage(s scope, v view) fluidui.Element {
	may := s.session.access.Get().abilities
	of := listedBy(v, may.Containers)
	owned := &containerOwners{s: s}
	containers := read(s, poll, ask(s.app, of.way, func(ctx context.Context, c *workload.Client) ([]ownedContainer, error) {
		all, err := c.Containers(ctx, "")
		if err != nil {
			return nil, err
		}

		return owned.of(ctx, all, of.everyone), nil
	}))

	var actions []fluidui.Element

	none := "You have none, and your roles do not let you run one."

	if may.RunContainer {
		actions = append(actions, button("Run container", lucide.Plus, fluidui.Default, func() { s.open(view{page: pageRunContainer}) }))
		none = "Run one, in a Docker VM of yours or a new one."
	}

	allowed := func(c ownedContainer) desktop.KindAbilities {
		return may.Container(c.VMUUID, containerID(c.ContainerManifest), of.own(s, c.owner))
	}

	listing := table[ownedContainer]{
		key:     func(c ownedContainer) string { return c.VMUUID + "/" + containerID(c.ContainerManifest) },
		icon:    func(ownedContainer) lucide.Icon { return lucide.Box },
		title:   func(c ownedContainer) string { return containerName(c.ContainerManifest) },
		heading: "Name",
		detail:  func(c ownedContainer) string { return c.Status.DockerStatus },
		brief:   func(c ownedContainer) string { return joined(of.said(s, c.owner, c.ownerName), c.Spec.Image, c.VMName) },
		fields: []field[ownedContainer]{
			{title: "Image", share: 1.5, text: func(c ownedContainer) string { return c.Spec.Image }},
			{title: "Ports", text: func(c ownedContainer) string { return portsText(c.ContainerManifest) }},
			{title: "VM", width: 110, text: func(c ownedContainer) string { return c.VMName }},
			{title: of.last("Created"), width: lastWidth, text: func(c ownedContainer) string {
				return of.lastText(s, c.Metadata.CreatedAt, c.owner, c.ownerName)
			}},
		},
		state: func(c ownedContainer) (string, string) {
			return c.Status.State, why(c.Status.Failure, c.Status.Reason)
		},
		actions: func(c ownedContainer) []action {
			may := allowed(c)

			return append(containerLifecycle(s, c.VMUUID, c.ContainerManifest, may, containers.reload).actions(s), offered(
				action{title: "Delete", icon: lucide.Trash, severe: true, do: when(may.Delete.Open(), func() {
					deleteContainer(s, c.VMUUID, c.ContainerManifest, may.Delete, containers.reload)
				})},
			)...)
		},
		open: func(c ownedContainer) func() {
			id := containerID(c.ContainerManifest)

			return when(may.ReadContainer(id).Open(), func() { s.open(view{page: pageContainer, vm: c.VMUUID, id: id}) })
		},
	}

	return fluidui.NewFlex(filling(), append(of.headed(s, v, may.Containers, "Containers", "What runs in Docker VMs.", actions...),
		containers.shown(s, of.unread("containers"), func(s scope, all fluidui.Ref[[]ownedContainer]) fluidui.Element {
			return filled(s, all, nothing(lucide.Box, "No containers yet", of.none(none)), func(s scope) fluidui.Element { return listing.element(s, all) })
		}),
	)...)
}

// containerIn reads the container of id in vm, and, once, whose it is, as
// far as the session may read its VM.
func containerIn(s scope, way desktop.Way, vm, id string) func(ctx context.Context) (ownedContainer, error) {
	var in workload.VMManifest

	reads := s.session.access.Get().abilities.ReadVM(vm)

	return ask(s.app, way, func(ctx context.Context, c *workload.Client) (ownedContainer, error) {
		container, err := c.Container(ctx, vm, id)
		if err != nil {
			return ownedContainer{}, err
		}

		if way == desktop.AnybodysWay && reads.Open() && len(in.Metadata.UUID) == 0 {
			if read, err := ask(s.app, reads, func(ctx context.Context, c *workload.Client) (workload.VMManifest, error) { return c.VM(ctx, vm) })(ctx); err == nil {
				in = read
			}
		}

		return ownedContainer{ContainerManifest: container, owner: in.Metadata.OwnerUUID, ownerName: in.Owner}, nil
	})
}

// containerPage is one container, in its Docker VM, one's own or somebody
// else's: what it is, its log, a shell in it, what it uses, its files and
// its ports, each as far as the session may, and what it may do with it.
func containerPage(s scope, vm, id string) fluidui.Element {
	abilities := s.session.access.Get().abilities
	way := abilities.ReadContainer(id)
	target := desktop.Target{VM: vm, Container: id, Way: way}
	container := read(s, poll, containerIn(s, way, vm, id))

	return detailed(s, container, "Container", "The container could not be read", func(s scope, now fluidui.Ref[ownedContainer]) fluidui.Element {
		may := abilities.Container(vm, id, way == desktop.OwnWay || abilities.Owns(now.Get().owner))

		head := headOf(s, now, func(c ownedContainer) headline {
			return headline{name: containerName(c.ContainerManifest), description: joined(c.Spec.Image, "in "+firstOf(c.VMName, vm), ownerText(s, c.owner, c.ownerName, "of ")), state: c.Status.State, reason: why(c.Status.Failure, c.Status.Reason)}
		}, func(c ownedContainer) (first, more []action) {
			return containerLifecycle(s, vm, c.ContainerManifest, may, container.reload).actions(s), offered(
				action{title: "Delete", icon: lucide.Trash, severe: true, do: when(may.Delete.Open(), func() { deleteContainer(s, vm, c.ContainerManifest, may.Delete, s.goneBack) })},
			)
		})

		ports := func() []uint {
			var offered []uint
			for _, p := range now.Get().Spec.Ports {
				offered = append(offered, p.ContainerPort)
			}

			return offered
		}

		manifest := fluidui.Computed(now, func(c ownedContainer) workload.ContainerManifest { return c.ContainerManifest })
		runs := may.Exec.Open()

		return fluidui.NewFlex(filling(), head, panels(s,
			panel{title: "Overview", build: func(s scope, _ fluidui.Ref[bool]) fluidui.Element {
				return scrolling(containerFacts(s, manifest, abilities.ReadVM(vm).Open()), folded(s, "Everything Docker says about it", fluidui.Computed(manifest, rawText)))
			}},
			panel{title: "Logs", hidden: !may.Logs.Open(), build: func(s scope, active fluidui.Ref[bool]) fluidui.Element {
				return logsPanel(s, active, func(ctx context.Context, query workload.LogsQuery) (workload.Logs, error) {
					return ask(s.app, may.Logs, func(ctx context.Context, c *workload.Client) (workload.Logs, error) {
						return c.ContainerLogs(ctx, vm, id, query)
					})(ctx)
				})
			}},
			panel{title: "Terminal", hidden: !runs, build: func(s scope, active fluidui.Ref[bool]) fluidui.Element { return terminalPanel(s, active, target) }},
			panel{title: "Stats", hidden: !may.Usage.Open(), build: func(s scope, active fluidui.Ref[bool]) fluidui.Element {
				return containerStats(s, active, vm, id, may.Usage)
			}},
			panel{title: "Files", hidden: !runs, build: func(s scope, _ fluidui.Ref[bool]) fluidui.Element {
				return filesPanel(s, target, containerName(now.Get().ContainerManifest))
			}},
			panel{title: "Ports", hidden: !runs, build: func(s scope, active fluidui.Ref[bool]) fluidui.Element {
				return portsPanel(s, active, target, ports(), "A container's port is reached through its Docker VM, published or not.")
			}},
		))
	})
}

// rawText is a container as it was answered, laid out to be read.
func rawText(c workload.ContainerManifest) string {
	var said bytes.Buffer
	if json.Indent(&said, c.Raw(), "", "  ") != nil {
		return string(c.Raw())
	}

	return said.String()
}

// mountText is a mount, as it is read: volume: data → /var/lib/data.
func mountText(mount workload.Mount) string {
	said := mount.Type + ": "
	if len(mount.Source) > 0 {
		said += mount.Source + " → "
	}

	said += mount.Target
	if mount.ReadOnly {
		said += " (read only)"
	}

	return said
}

// containerFacts is what a container is, as it was asked for and as its
// VM's dockerd has it.
func containerFacts(s scope, now fluidui.Ref[workload.ContainerManifest], openable bool) fluidui.Element {
	known := fluidui.Computed(now, func(c workload.ContainerManifest) []fact { return containerKnown(c) })

	return slot(s, known, func(s scope, known []fact) fluidui.Element {
		for i := range known {
			if known[i].name == "VM" && openable {
				known[i].open = func() { s.open(view{page: pageVM, vm: now.Get().VMUUID}) }
			}
		}

		return card("", facts(known...))
	})
}

// containerKnown is what is known of a container.
func containerKnown(c workload.ContainerManifest) []fact {
	spec, status := c.Spec, c.Status

	networks := status.Networks
	if networks == nil {
		networks = spec.Networks
	}

	mounts := status.Mounts
	if mounts == nil {
		mounts = spec.Mounts
	}

	mounted := make([]string, len(mounts))
	for i, mount := range mounts {
		mounted[i] = mountText(mount)
	}

	known := []fact{
		{name: "VM", value: firstOf(c.VMName, c.VMUUID)},
		{name: "Image", value: spec.Image},
		{name: "Docker says", value: status.DockerStatus},
		{name: "Command", value: firstOf(status.Command, strings.Join(append(slices.Clone(spec.Entrypoint), spec.Command...), " "))},
		{name: "Working directory", value: spec.WorkingDir},
		{name: "Ports", value: portsText(c)},
		{name: "Networks", value: strings.Join(networks, ", ")},
		{name: "Mounts", value: strings.Join(mounted, "\n")},
		{name: "Restarts", value: firstOf(status.RestartPolicy, spec.RestartPolicy)},
		{name: "User", value: spec.User},
		{name: "Created", value: whenText(c.Metadata.CreatedAt)},
		{name: "Docker id", value: status.ID[:min(len(status.ID), 12)]},
		{name: "UUID", value: c.Metadata.UUID},
	}

	if spec.CPUs > 0 {
		known = append(known, fact{name: "CPUs", value: strconv.FormatFloat(spec.CPUs, 'f', -1, 64)})
	}

	if spec.Memory > 0 {
		known = append(known, fact{name: "Memory", value: sizeText(spec.Memory)})
	}

	if spec.Privileged {
		known = append(known, fact{name: "Privileged", value: "yes"})
	}

	if status.Failure != nil {
		known = append(known, fact{name: "Failure", value: status.Failure.Code + ": " + status.Failure.Message})
	}

	return known
}
