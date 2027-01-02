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
// restarted.
func containerLifecycle(s scope, vm string, c workload.ContainerManifest, then func()) lifecycle {
	id := containerID(c)

	return lifecycle{
		interruption: interruptsContainer, name: containerName(c), state: c.Status.State, may: s.session.access.Get().abilities.Containers, then: then,
		start:   s.estate(func(ctx context.Context, c *workload.Client) error { return c.StartContainer(ctx, vm, id) }),
		stop:    s.estate(func(ctx context.Context, c *workload.Client) error { return c.StopContainer(ctx, vm, id) }),
		restart: s.estate(func(ctx context.Context, c *workload.Client) error { return c.RestartContainer(ctx, vm, id) }),
	}
}

// deleteContainer asks whether to delete a container in vm, and does.
func deleteContainer(s scope, vm string, c workload.ContainerManifest, then func()) {
	id := containerID(c)

	s.remove(deletion{
		kind: "container", name: containerName(c), force: "Delete it though it runs", then: then,
		do: func(ctx context.Context, _, force bool) error {
			return s.estate(func(ctx context.Context, c *workload.Client) error { return c.DeleteContainer(ctx, vm, id, force) })(ctx)
		},
	})
}

// containersPage are one's containers, across one's Docker VMs, and what
// the session may do with them.
func containersPage(s scope) fluidui.Element {
	may := s.session.access.Get().abilities.Containers
	containers := read(s, poll, ask(s.app, func(ctx context.Context, c *workload.Client) ([]workload.ContainerManifest, error) {
		return c.Containers(ctx, "")
	}))

	var actions []fluidui.Element

	none := "You have none, and your roles do not let you run one."

	if may.Create {
		actions = append(actions, button("Run container", lucide.Plus, fluidui.Default, func() { s.open(view{page: pageRunContainer}) }))
		none = "Run one, in a Docker VM of yours or a new one."
	}

	listing := table[workload.ContainerManifest]{
		key:     func(c workload.ContainerManifest) string { return c.VMUUID + "/" + containerID(c) },
		icon:    func(workload.ContainerManifest) lucide.Icon { return lucide.Box },
		title:   containerName,
		heading: "Name",
		detail:  func(c workload.ContainerManifest) string { return c.Status.DockerStatus },
		brief:   func(c workload.ContainerManifest) string { return joined(c.Spec.Image, c.VMName) },
		fields: []field[workload.ContainerManifest]{
			{title: "Image", share: 1.5, text: func(c workload.ContainerManifest) string { return c.Spec.Image }},
			{title: "Ports", text: portsText},
			{title: "VM", width: 110, text: func(c workload.ContainerManifest) string { return c.VMName }},
			{title: "Created", width: 100, text: func(c workload.ContainerManifest) string { return ago(c.Metadata.CreatedAt) }},
		},
		state: func(c workload.ContainerManifest) (string, string) {
			return c.Status.State, why(c.Status.Failure, c.Status.Reason)
		},
		actions: func(c workload.ContainerManifest) []action {
			return append(containerLifecycle(s, c.VMUUID, c, containers.reload).actions(s), offered(
				action{title: "Delete", icon: lucide.Trash, severe: true, do: when(may.Delete, func() { deleteContainer(s, c.VMUUID, c, containers.reload) })},
			)...)
		},
	}

	if may.Show {
		listing.open = func(c workload.ContainerManifest) {
			s.open(view{page: pageContainer, vm: c.VMUUID, id: containerID(c)})
		}
	}

	return fluidui.NewFlex(filling(),
		header("Containers", "What runs in your Docker VMs.", actions...),
		containers.shown(s, "Your containers could not be read", func(s scope, all fluidui.Ref[[]workload.ContainerManifest]) fluidui.Element {
			return filled(s, all, nothing(lucide.Box, "No containers yet", none), func(s scope) fluidui.Element { return listing.element(s, all) })
		}),
	)
}

// containerPage is one of one's containers, in its Docker VM: what it is,
// its log, a shell in it, what it uses, its files and its ports, each as
// far as the session may, and what it may do with it.
func containerPage(s scope, vm, id string) fluidui.Element {
	abilities := s.session.access.Get().abilities
	may := abilities.Containers
	target := desktop.Target{VM: vm, Container: id}
	container := read(s, poll, ask(s.app, func(ctx context.Context, c *workload.Client) (workload.ContainerManifest, error) {
		return c.Container(ctx, vm, id)
	}))

	return detailed(s, container, "Container", "The container could not be read", func(s scope, now fluidui.Ref[workload.ContainerManifest]) fluidui.Element {
		head := headOf(s, now, func(c workload.ContainerManifest) headline {
			return headline{name: containerName(c), description: joined(c.Spec.Image, "in "+firstOf(c.VMName, vm)), state: c.Status.State, reason: why(c.Status.Failure, c.Status.Reason)}
		}, func(c workload.ContainerManifest) (first, more []action) {
			return containerLifecycle(s, vm, c, container.reload).actions(s), offered(
				action{title: "Delete", icon: lucide.Trash, severe: true, do: when(may.Delete, func() { deleteContainer(s, vm, c, s.goneBack) })},
			)
		})

		ports := func() []uint {
			var offered []uint
			for _, p := range now.Get().Spec.Ports {
				offered = append(offered, p.ContainerPort)
			}

			return offered
		}

		return fluidui.NewFlex(filling(), head, panels(s,
			panel{title: "Overview", build: func(s scope, _ fluidui.Ref[bool]) fluidui.Element {
				return scrolling(containerFacts(s, now, abilities.VMs.Show), folded(s, "Everything Docker says about it", fluidui.Computed(now, rawText)))
			}},
			panel{title: "Logs", hidden: !may.Logs, build: func(s scope, active fluidui.Ref[bool]) fluidui.Element {
				return logsPanel(s, active, func(ctx context.Context, query workload.LogsQuery) (workload.Logs, error) {
					return ask(s.app, func(ctx context.Context, c *workload.Client) (workload.Logs, error) {
						return c.ContainerLogs(ctx, vm, id, query)
					})(ctx)
				})
			}},
			panel{title: "Terminal", hidden: !may.Exec, build: func(s scope, active fluidui.Ref[bool]) fluidui.Element { return terminalPanel(s, active, target) }},
			panel{title: "Stats", hidden: !may.Usage, build: func(s scope, active fluidui.Ref[bool]) fluidui.Element { return containerStats(s, active, vm, id) }},
			panel{title: "Files", hidden: !may.Exec, build: func(s scope, _ fluidui.Ref[bool]) fluidui.Element {
				return filesPanel(s, target, containerName(now.Get()))
			}},
			panel{title: "Ports", hidden: !may.Exec, build: func(s scope, active fluidui.Ref[bool]) fluidui.Element {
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
