package app

import (
	"context"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"

	"github.com/Tarhche/cli/internal/api"
	"github.com/Tarhche/cli/internal/desktop"
	"github.com/Tarhche/cli/internal/workload"
)

// stackName is what a stack is called.
func stackName(stack workload.StackManifest) string {
	return firstOf(stack.Metadata.Name, stack.Metadata.UUID)
}

// servicesText are the services of a stack, those that do not run with the
// state they are in.
func servicesText(stack workload.StackManifest) string {
	said := make([]string, len(stack.Status.Services))

	for i, service := range stack.Status.Services {
		said[i] = service.Name
		if service.State != "running" {
			said[i] += " (" + service.State + ")"
		}
	}

	return strings.Join(said, ", ")
}

// stackLifecycle is how a stack is started, stopped and restarted, each the
// way it may be.
func stackLifecycle(s scope, stack workload.StackManifest, may desktop.KindAbilities, then func()) lifecycle {
	uuid := stack.Metadata.UUID

	return lifecycle{
		interruption: interruptsStack, name: stackName(stack), state: stack.Status.State, may: may, then: then,
		start:   s.estate(may.Start, func(ctx context.Context, c *workload.Client) error { return c.StartStack(ctx, uuid) }),
		stop:    s.estate(may.Stop, func(ctx context.Context, c *workload.Client) error { return c.StopStack(ctx, uuid) }),
		restart: s.estate(may.Restart, func(ctx context.Context, c *workload.Client) error { return c.RestartStack(ctx, uuid) }),
	}
}

// deleteStack asks whether to delete a stack, and does, the way way.
func deleteStack(s scope, stack workload.StackManifest, way desktop.Way, then func()) {
	s.remove(deletion{
		kind: "stack", name: stackName(stack), description: "Its containers and networks go with it; its volumes and its VM stay.", then: then,
		do: func(ctx context.Context, _, _ bool) error {
			return s.estate(way, func(ctx context.Context, c *workload.Client) error { return c.DeleteStack(ctx, stack.Metadata.UUID) })(ctx)
		},
	})
}

// stacksPage are the stacks, one's own or everybody's: services of a compose
// file, run as containers of a Docker VM.
func stacksPage(s scope, v view) fluidui.Element {
	may := s.session.access.Get().abilities
	of := listedBy(v, may.Stacks)
	page := fluidui.NewProperty(1)
	stacks := paged(s, of.way, page, func(ctx context.Context, c *workload.Client, page uint) (api.Page[workload.StackManifest], error) {
		return c.StackPage(ctx, page)
	})

	var actions []fluidui.Element

	none := ""

	if may.DeployStack {
		actions = append(actions, button("Deploy stack", lucide.Plus, fluidui.Default, func() { s.open(view{page: pageDeployStack}) }))
		none = "Deploy one from a compose file."
	}

	listing := table[workload.StackManifest]{
		key:     func(stack workload.StackManifest) string { return stack.Metadata.UUID },
		icon:    func(workload.StackManifest) lucide.Icon { return lucide.Boxes },
		title:   stackName,
		heading: "Name",
		detail:  func(stack workload.StackManifest) string { return stack.Metadata.Slug },
		brief: func(stack workload.StackManifest) string {
			return joined(of.said(s, stack.Metadata.OwnerUUID, stack.Owner), stack.VMName, servicesText(stack))
		},
		fields: []field[workload.StackManifest]{
			{title: "Services", share: 2, text: servicesText},
			{title: "VM", width: 130, text: func(stack workload.StackManifest) string { return stack.VMName }},
			{title: of.last("Created"), width: lastWidth, text: func(stack workload.StackManifest) string {
				return of.lastText(s, stack.Metadata.CreatedAt, stack.Metadata.OwnerUUID, stack.Owner)
			}},
		},
		state: func(stack workload.StackManifest) (string, string) {
			return stack.Status.State, why(stack.Status.Failure, stack.Status.Reason)
		},
		actions: func(stack workload.StackManifest) []action {
			may := may.Stack(stack.Metadata.UUID, of.own(s, stack.Metadata.OwnerUUID))

			return append(stackLifecycle(s, stack, may, stacks.reload).actions(s), offered(
				action{title: "Delete", icon: lucide.Trash, severe: true, do: when(may.Delete.Open(), func() { deleteStack(s, stack, may.Delete, stacks.reload) })},
			)...)
		},
		open: func(stack workload.StackManifest) func() {
			return when(may.ReadStack(stack.Metadata.UUID).Open(), func() { s.open(view{page: pageStack, id: stack.Metadata.UUID}) })
		},
	}

	return fluidui.NewFlex(filling(), append(of.headed(s, v, may.Stacks, "Stacks", "Services of a compose file, each a container of a Docker VM.", actions...),
		stacks.shown(s, of.unread("stacks"), func(s scope, read fluidui.Ref[api.Page[workload.StackManifest]]) fluidui.Element {
			all := itemsOf(read)

			return filled(s, all, nothing(lucide.Boxes, "No stacks yet", of.none(none)), func(s scope) fluidui.Element {
				return fluidui.NewFlex(filling(), listing.element(s, all), pager(s, pagesOf(read), page))
			})
		}),
	)...)
}

// stackVM is the Docker VM a stack lives in: the one among what it refers
// to, or, before it was made for it, the one its spec names.
func stackVM(stack workload.StackManifest) string {
	for _, references := range [][]workload.Reference{stack.Metadata.Refs, stack.Metadata.Owners} {
		for _, reference := range references {
			if reference.Kind == "vm" {
				return reference.UUID
			}
		}
	}

	return stack.Spec.VM.UUID
}

// stackReasons title why a stack is where it is, in the states it says so
// in.
var stackReasons = map[string]struct {
	title string
	icon  string
	tone  fluidui.Tone
}{
	"waiting":  {title: "What it is waiting for", icon: "clock", tone: fluidui.ToneWarning},
	"degraded": {title: "What is not running", icon: "triangle-alert", tone: fluidui.ToneWarning},
	"failed":   {title: "Why it failed", icon: "triangle-alert", tone: fluidui.ToneDestructive},
}

// stackPart is a container of a stack, and the service it runs.
type stackPart struct {
	ID      string
	Name    string
	Service string
	State   string
}

// stackParts are the containers a stack has now.
func stackParts(stack workload.StackManifest) []stackPart {
	var parts []stackPart

	for _, service := range stack.Status.Services {
		for _, container := range service.Containers {
			parts = append(parts, stackPart{ID: container.ID, Name: container.Name, Service: service.Name, State: container.State})
		}
	}

	return parts
}

// stackPage is one stack, one's own or somebody else's: where it is and why when it says, the
// Docker VM it lives in, its compose file, folded, and the containers it
// has now. It is started, stopped, restarted or deleted, never changed: a
// different file is a different stack.
func stackPage(s scope, uuid string) fluidui.Element {
	abilities := s.session.access.Get().abilities
	way := abilities.ReadStack(uuid)
	stack := read(s, poll, ask(s.app, way, func(ctx context.Context, c *workload.Client) (workload.StackManifest, error) {
		return c.Stack(ctx, uuid)
	}))

	return detailed(s, stack, "Stack", "The stack could not be read", func(s scope, now fluidui.Ref[workload.StackManifest]) fluidui.Element {
		may := abilities.Stack(uuid, way == desktop.OwnWay || abilities.Owns(now.Get().Metadata.OwnerUUID))

		head := headOf(s, now, func(stack workload.StackManifest) headline {
			return headline{name: stackName(stack), description: joined("Stack", firstOf(stack.Metadata.Slug, uuid), ownerText(s, stack.Metadata.OwnerUUID, stack.Owner, "of ")), state: stack.Status.State, reason: why(stack.Status.Failure, stack.Status.Reason)}
		}, func(shown workload.StackManifest) (first, more []action) {
			return stackLifecycle(s, shown, may, stack.reload).actions(s), offered(
				action{title: "Delete", icon: lucide.Trash, severe: true, do: when(may.Delete.Open(), func() { deleteStack(s, shown, may.Delete, s.goneBack) })},
			)
		})

		reason := slot(s, fluidui.Computed(now, func(stack workload.StackManifest) workload.Status { return stack.Status.Status }), func(_ scope, status workload.Status) fluidui.Element {
			reasoned, known := stackReasons[status.State]
			if !known || len(status.Reason) == 0 {
				return fluidui.FlexRow()
			}

			return notice(reasoned.icon, reasoned.title, sentence(status.Reason), reasoned.tone)
		})

		parts := fluidui.Computed(now, stackParts)
		vm := fluidui.Computed(now, stackVM)

		return fluidui.NewFlex(filling(), head, scrolling(
			reason,
			stackFacts(s, now, abilities),
			folded(s, "Compose file", fluidui.Computed(now, func(stack workload.StackManifest) string { return stack.Spec.Compose })),
			heading("Containers"),
			stackContainers(s, parts, vm, abilities),
		))
	})
}

// stackFacts is what a stack is, and the Docker VM it lives in.
func stackFacts(s scope, now fluidui.Ref[workload.StackManifest], may desktop.Abilities) fluidui.Element {
	return slot(s, fluidui.Computed(now, func(stack workload.StackManifest) workload.StackManifest {
		stack.Status = workload.StackStatus{}

		return stack
	}), func(s scope, stack workload.StackManifest) fluidui.Element {
		vm := fact{name: "VM", value: firstOf(stack.VMName, stack.Spec.VM.Name, stackVM(stack))}
		if in := stackVM(stack); len(in) > 0 && may.ReadVM(in).Open() {
			vm.open = func() { s.open(view{page: pageVM, vm: in}) }
		}

		return card("", facts(
			vm,
			fact{name: "Prefix", value: suffixed("what it makes is named "+stack.Metadata.Slug, stack.Metadata.Slug, "_…")},
			fact{name: "Created", value: whenText(stack.Metadata.CreatedAt)},
		))
	})
}

// stackContainers are the containers a stack has now.
func stackContainers(s scope, parts fluidui.Ref[[]stackPart], vm fluidui.Ref[string], may desktop.Abilities) fluidui.Element {
	listing := table[stackPart]{
		key:     func(p stackPart) string { return p.ID },
		icon:    func(stackPart) lucide.Icon { return lucide.Box },
		title:   func(p stackPart) string { return p.Name },
		heading: "Container",
		brief:   func(p stackPart) string { return p.Service },
		fields:  []field[stackPart]{{title: "Service", text: func(p stackPart) string { return p.Service }}},
		state:   func(p stackPart) (string, string) { return p.State, "" },
		open: func(p stackPart) func() {
			return when(may.ReadContainer(p.ID).Open(), func() { s.open(view{page: pageContainer, vm: vm.Get(), id: p.ID}) })
		},
	}

	return slot(s, fluidui.Computed(parts, func(all []stackPart) bool { return len(all) > 0 }), func(s scope, some bool) fluidui.Element {
		if !some {
			return quiet("It has no containers.")
		}

		return listing.hugging(s, parts)
	})
}
