package app

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/Tarhche/cli/internal/workload"
)

// deletion is something to delete, and how it may be.
type deletion struct {
	// kind is what it is: VM, container.
	kind string
	name string

	// description says what goes with it, or stays.
	description string

	// dependents reads what needs it, which deleting it can take along.
	dependents func(ctx context.Context) (workload.Removal, error)

	// force offers to delete it though it is in use, saying what that does.
	force string

	do func(ctx context.Context, cascade, force bool) error

	// then follows once it was deleted.
	then func()
}

// kinds are what the kinds of the workload are called in a sentence.
var kinds = map[string]string{"vm": "VM", "container": "container", "stack": "stack", "network": "network", "volume": "volume", "image": "image", "snapshot": "snapshot"}

// kindText is what a kind is called in a sentence.
func kindText(kind string) string {
	if said, known := kinds[kind]; known {
		return said
	}

	return kind
}

// remove asks whether to delete something, and how, and deletes it.
func (s scope) remove(d deletion) {
	s.dialog("Delete "+d.kind, "", func(s scope, shut func()) []fluidui.Element {
		cascade, force := fluidui.NewProperty(false), fluidui.NewProperty(false)
		try := newAttempt(s)

		parts := []fluidui.Element{body("Delete " + d.name + "?").Weight(600).Fluid()}
		if len(d.description) > 0 {
			parts = append(parts, body(d.description).Muted().Fluid())
		}

		if d.dependents != nil {
			needs := read(s, 0, d.dependents)
			parts = append(parts, slot[reading[workload.Removal]](s, needs.state, func(_ scope, r reading[workload.Removal]) fluidui.Element {
				return dependentsOf(r, cascade)
			}))
		}

		if len(d.force) > 0 {
			parts = append(parts, ticked(d.force, force))
		}

		return append(parts, failureLine("It could not be deleted", try.failure), foot(
			button("Cancel", noIcon, fluidui.Outline, shut),
			try.button("Delete", noIcon, fluidui.Destructive, func() {
				try.do(func(ctx context.Context) error { return d.do(ctx, cascade.Get(), force.Get()) }, func() {
					shut()

					if d.then != nil {
						d.then()
					}
				})
			}),
		))
	})
}

// dependentsOf are what needs something, and whether it goes too.
func dependentsOf(r reading[workload.Removal], cascade *fluidui.Property[bool]) fluidui.Element {
	switch {
	case !r.Ready && len(r.Failure) > 0:
		return body("What needs it could not be read: " + r.Failure).Tone(fluidui.ToneDestructive).Fluid()
	case !r.Ready:
		return row(8, fluidui.NewSpinner().Size(16, 16), quiet("Looking for what needs it…"))
	case len(r.Value.Dependents) == 0:
		return fluidui.FlexRow()
	}

	rows := []fluidui.Element{body("What needs it:").Fluid()}

	for _, dependent := range r.Value.Dependents {
		said := kindText(dependent.Kind) + " " + firstOf(dependent.Name, dependent.UUID)
		if dependent.Recreates {
			said += ", which makes it again unless it goes too"
		}

		rows = append(rows, row(8, quiet("•"), body(said).FontSize(13).Grow(1).MinWidth(fluidui.Px(0))).Fluid())
	}

	return column(6, append(rows, ticked("Delete what needs it too", cascade))...)
}

// ticked is something to tick.
func ticked(name string, on fluidui.Ref[bool]) fluidui.Element {
	return row(10, fluidui.Checkbox().BindChecked(on).AccessibleName(name).NoShrink(), body(name).FontSize(13).Grow(1).MinWidth(fluidui.Px(0))).Fluid().NoShrink()
}

// firstOf is the first that says anything.
func firstOf(said ...string) string {
	for _, one := range said {
		if len(one) > 0 {
			return one
		}
	}

	return ""
}
