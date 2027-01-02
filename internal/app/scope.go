package app

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/Tarhche/cli/internal/desktop"
)

// scope is the app as a part of its window uses it, for as long as that
// part is shown: what it reads, and keeps reading, stops with ctx.
type scope struct {
	*app

	ctx context.Context
}

// within is a scope that ends with s, or when it is ended.
func (s scope) within() (scope, context.CancelFunc) {
	ctx, cancel := context.WithCancel(s.ctx)

	return scope{app: s.app, ctx: ctx}, cancel
}

// slot is a place in the window whose content is built again each time what
// ref says changes, the scope of what it held before ending.
func slot[T any](s scope, ref fluidui.Ref[T], build func(scope, T) fluidui.Element) fluidui.Element {
	return slotIn(s, fluidui.FlexStyle{Direction: fluidui.Column, Width: fluidui.Percent(100), MinWidth: fluidui.Px(0), NoShrink: true}, ref, build)
}

// fillingSlot is a slot that takes the height its column has left.
func fillingSlot[T any](s scope, ref fluidui.Ref[T], build func(scope, T) fluidui.Element) fluidui.Element {
	return slotIn(s, filling(), ref, build)
}

func slotIn[T any](s scope, style fluidui.FlexStyle, ref fluidui.Ref[T], build func(scope, T) fluidui.Element) fluidui.Element {
	id := s.newID("slot")
	round := 0
	shown := ref.Get()
	inner, end := s.within()

	content := func() fluidui.Element {
		round++

		return fluidui.NewFlex(style, build(inner, shown)).ID(fmt.Sprintf("%s-%d", id, round))
	}

	update := func() {
		said := ref.Get()
		if s.ctx.Err() != nil || reflect.DeepEqual(said, shown) {
			return
		}

		if _, mounted := s.ui.Lookup(id); !mounted {
			return
		}

		end()

		before := fmt.Sprintf("%s-%d", id, round)
		shown = said
		inner, end = s.within()

		s.check("showing what changed", errors.Join(s.ui.RemoveTree(before), s.ui.AddChildTree(id, content())))
	}

	stop := ref.Watch(func(T) { s.ui.Post(update) })
	context.AfterFunc(s.ctx, stop)
	s.ui.Post(update)

	return fluidui.NewFlex(style, content()).ID(id)
}

// filling is a column that takes the room its own column has left.
func filling() fluidui.FlexStyle {
	return fluidui.FlexStyle{Direction: fluidui.Column, Width: fluidui.Percent(100), MinWidth: fluidui.Px(0), MinHeight: fluidui.Px(0), Grow: 1}
}

// newID is an id nothing else in the window has.
func (a *app) newID(name string) string {
	return fmt.Sprintf("%s-%d", name, a.ids.Add(1))
}

// post runs do on the thread the window is drawn on.
func (s scope) post(do func()) {
	s.ui.Post(func() {
		if s.ctx.Err() == nil {
			do()
		}
	})
}

// act does work named title beside the window, saying why it failed, if it
// did, in a notification, and then does what follows when it was done. It
// goes on when what asked for it is no longer shown.
func (a *app) act(title string, work func(ctx context.Context) error, then ...func()) {
	a.working.Update(func(n int) int { return n + 1 })

	go func() {
		defer a.working.Update(func(n int) int { return n - 1 })

		if err := work(a.ctx); err != nil {
			a.failed(title, err)

			return
		}

		for _, do := range then {
			do()
		}
	}()
}

// failed says in a notification why what title names failed, and shows the
// login when that is a session gone. What was called off is no failure.
func (a *app) failed(title string, err error) {
	if err == nil || errors.Is(err, context.Canceled) {
		return
	}

	failure := desktop.FailureOf(err)
	if a.session.over(failure) {
		return
	}

	a.notify(fluidui.ToastOptions{Title: title, Description: failure.Message, Variant: fluidui.Destructive})
}

// notify shows a notification, and says it to whoever listens to the
// screen.
func (a *app) notify(said fluidui.ToastOptions) {
	a.ui.Post(func() {
		a.ui.AnnounceAccessibility(strings.Join(slices.DeleteFunc([]string{said.Title, said.Description}, func(part string) bool { return len(part) == 0 }), ": "), said.Variant == fluidui.Destructive)

		if a.toaster != nil {
			said.Title, said.Description = drawn(said.Title), drawn(said.Description)

			_, err := a.toaster.Add(said)
			a.check("notifying", err)
		}
	})
}

// check reports something the window could not show, which is a mistake in
// the app and nothing its user did.
func (a *app) check(name string, err error) {
	if err != nil {
		a.ui.ReportError(name, err)
	}
}

// told says that something was begun or done.
func (a *app) told(what string) {
	a.notify(fluidui.ToastOptions{Title: what})
}

// ends calls end once the scope does.
func (s scope) ends(end func()) {
	context.AfterFunc(s.ctx, end)
}
