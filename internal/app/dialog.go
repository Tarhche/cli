package app

import (
	"context"
	"errors"
	"time"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"

	"github.com/Tarhche/cli/internal/desktop"
)

// leaving is how long a dialog takes to leave before it is forgotten.
const leaving = 400 * time.Millisecond

// dialog shows what build builds in front of the window until it is closed,
// which ends its scope.
func (s scope) dialog(title, description string, build func(s scope, shut func()) []fluidui.Element) {
	s.post(func() {
		inner, end := s.within()
		id := s.newID("dialog")
		open := fluidui.NewProperty(true)

		shut := func() { open.Set(false) }
		context.AfterFunc(inner.ctx, shut)

		open.Watch(func(open bool) {
			if !open {
				end()
				time.AfterFunc(leaving, func() {
					s.ui.Post(func() { s.check("closing a dialog", s.ui.RemoveTree(id)) })
				})
			}
		})

		content := s.newID("content")
		shown := fluidui.Dialog(
			fluidui.ScrollArea(column(16, build(inner, shut)...).Padding(2, 4, 2, 2).NoShrink()).ID(content).Fluid(),
		).ID(id).Title(drawn(title)).Description(drawn(description)).ContentID(content).BindOpen(open)

		s.check("opening a dialog", s.ui.AddTree(shown))

		// What it says under its title is drawn and not read out unless it is
		// told to be.
		if drawn, known := s.ui.Lookup(id); known {
			drawn.Accessibility = &fluidui.AccessibilityOptions{Description: description}
		}
	})
}

// foot are the buttons at the end of a dialog or a form.
func foot(buttons ...fluidui.Element) fluidui.Element {
	return row(8, append([]fluidui.Element{spacer()}, buttons...)...).Fluid().NoShrink()
}

// attempt is something a dialog or a form does, while which it is not asked
// again, and why it could not be done.
type attempt struct {
	s       scope
	running *fluidui.Property[bool]
	failure *fluidui.Property[string]

	// fields are what was refused of each field, by the form's names.
	fields map[string]*fluidui.Property[string]

	// named is the form's name of a field the API refuses, when the form has
	// it; nothing takes the API's names as they are.
	named func(field string) string
}

func newAttempt(s scope) *attempt {
	return &attempt{s: s, running: fluidui.NewProperty(false), failure: fluidui.NewProperty(""), fields: map[string]*fluidui.Property[string]{}}
}

// field is what was refused of the field of that name.
func (a *attempt) field(name string) *fluidui.Property[string] {
	refused, known := a.fields[name]
	if !known {
		refused = fluidui.NewProperty("")
		a.fields[name] = refused
	}

	return refused
}

// do does work beside the window, and then what follows once it was done:
// what it fails with is laid out on the form.
func (a *attempt) do(work func(ctx context.Context) error, then func()) {
	if a.running.Get() {
		return
	}

	a.running.Set(true)
	a.failure.Set("")

	for _, refused := range a.fields {
		refused.Set("")
	}

	go func() {
		err := work(a.s.ctx)

		a.s.post(func() {
			a.running.Set(false)

			switch {
			case err == nil:
				then()
			case !errors.Is(err, context.Canceled):
				a.refused(desktop.FailureOf(err))
			}
		})
	}()
}

// refused lays a failure out: what was refused of a field the form has is
// said beside it, anything else once.
func (a *attempt) refused(failure desktop.Failure) {
	if a.s.session.over(failure) {
		return
	}

	if len(failure.Fields) == 0 {
		a.failure.Set(failure.Message)

		return
	}

	var others desktop.InvalidError

	for name, why := range failure.Fields {
		own := name
		if a.named != nil {
			own = a.named(name)
		}

		if refused, shown := a.fields[own]; shown && len(own) > 0 {
			refused.Set(why)

			continue
		}

		if others.Fields == nil {
			others.Fields = map[string]string{}
		}

		others.Fields[name] = why
	}

	if len(others.Fields) > 0 {
		a.failure.Set(others.Error())
	}
}

// button is the button that makes the attempt, which cannot be pressed
// while it is under way.
func (a *attempt) button(text string, icon lucide.Icon, variant fluidui.Variant, press func()) fluidui.Element {
	return row(8,
		fluidui.NewSpinner().Size(16, 16).NoShrink().BindVisible(a.running),
		button(text, icon, variant, press).BindEnabled(fluidui.Computed[bool, bool](a.running, func(running bool) bool { return !running })),
	).NoShrink()
}

// question is something to be sure of before it is done.
type question struct {
	title string
	text  string

	// yes is what doing it is called, and severe says it takes something
	// away.
	yes    string
	severe bool

	do func(ctx context.Context) error

	// then follows once it was done.
	then func()
}

// armed is how long a removal waits for its second press.
const armed = 3 * time.Second

// removal is a button that removes something once it is pressed again.
func removal(s scope, name string, do func()) fluidui.Element {
	sure := fluidui.NewProperty(false)
	unsure := fluidui.Computed(sure, func(sure bool) bool { return !sure })

	return fluidui.FlexRow(
		iconButton(lucide.Trash, name, func() {
			sure.Set(true)
			time.AfterFunc(armed, func() { sure.Set(false) })
		}).BindVisible(unsure),
		fluidui.Button("Delete?").Variant(fluidui.Destructive).AccessibleName(name+": press again to do it").NoShrink().OnClick(func() {
			sure.Set(false)
			do()
		}).BindVisible(sure),
	).NoShrink()
}

// ask asks a question, and does what it asks about once it is confirmed.
func (s scope) ask(q question) {
	s.dialog(q.title, q.text, func(s scope, shut func()) []fluidui.Element {
		try := newAttempt(s)
		variant := fluidui.Default

		if q.severe {
			variant = fluidui.Destructive
		}

		confirm := func() {
			try.do(q.do, func() {
				shut()

				if q.then != nil {
					q.then()
				}
			})
		}

		return []fluidui.Element{
			failureLine("", try.failure),
			foot(button("Cancel", noIcon, fluidui.Outline, shut), try.button(q.yes, noIcon, variant, confirm)),
		}
	})
}
