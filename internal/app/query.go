package app

import (
	"context"
	"errors"
	"time"

	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/Tarhche/cli/internal/desktop"
)

// poll is how often what a page shows is read again, while it is shown.
const poll = 5 * time.Second

// reading is what a query read last, and why it could not read it again, if
// it could not.
type reading[T any] struct {
	Value T
	Ready bool

	// Failure is why the last read failed: nothing once one did not.
	Failure string

	// Denied says it failed since the session's roles do not allow it.
	Denied bool
}

// query reads something for as long as its scope lasts, and again when it
// is asked to.
type query[T any] struct {
	s     scope
	state *fluidui.Property[reading[T]]
	again chan struct{}
}

// read reads what load answers now, and again every so often, or only when
// asked to when every is zero.
func read[T any](s scope, every time.Duration, load func(context.Context) (T, error)) *query[T] {
	return readWhile(s, every, nil, load)
}

// readWhile is read, but only while active says so, when it says anything,
// and at once when it says so again.
func readWhile[T any](s scope, every time.Duration, active fluidui.Ref[bool], load func(context.Context) (T, error)) *query[T] {
	q := &query[T]{s: s, state: fluidui.NewProperty(reading[T]{}), again: make(chan struct{}, 1)}

	if active != nil {
		context.AfterFunc(s.ctx, active.Watch(func(active bool) {
			if active {
				q.reload()
			}
		}))
	}

	go q.run(every, active, load)

	return q
}

func (q *query[T]) run(every time.Duration, active fluidui.Ref[bool], load func(context.Context) (T, error)) {
	for {
		if active != nil && !active.Get() {
			select {
			case <-q.s.ctx.Done():
				return
			case <-q.again:
				continue
			}
		}

		value, err := load(q.s.ctx)
		if q.s.ctx.Err() != nil {
			return
		}

		q.settle(value, err)

		var due <-chan time.Time
		if every > 0 {
			due = time.After(every)
		}

		select {
		case <-q.s.ctx.Done():
			return
		case <-q.again:
		case <-due:
		}
	}
}

// settle keeps what a read answered: what was read before stays when it
// failed.
func (q *query[T]) settle(value T, err error) {
	if err == nil {
		q.state.Set(reading[T]{Value: value, Ready: true})

		return
	}

	if errors.Is(err, context.Canceled) {
		return
	}

	failure := desktop.FailureOf(err)
	if q.s.session.over(failure) {
		return
	}

	q.state.Update(func(was reading[T]) reading[T] {
		was.Failure, was.Denied = failure.Message, failure.Denied

		return was
	})
}

// reload reads it again now.
func (q *query[T]) reload() {
	select {
	case q.again <- struct{}{}:
	default:
	}
}

// value is what was read last, the zero value until something was.
func (q *query[T]) value() fluidui.Ref[T] {
	return fluidui.Computed[reading[T], T](q.state, func(r reading[T]) T { return r.Value })
}

// phase is how far a query came, which decides what is shown of it.
type phase struct {
	ready  bool
	failed string
	denied bool
}

// shown is what a query read, as build shows it once something was: until
// then that it is being read, or what title says could not be, and why. A
// read that fails later is said above what was read before.
func (q *query[T]) shown(s scope, title string, build func(s scope, value fluidui.Ref[T]) fluidui.Element) fluidui.Element {
	phases := fluidui.Computed[reading[T], phase](q.state, func(r reading[T]) phase {
		if r.Ready {
			return phase{ready: true}
		}

		return phase{failed: r.Failure, denied: r.Denied}
	})

	return fillingSlot(s, phases, func(s scope, p phase) fluidui.Element {
		switch {
		case p.ready:
			return fluidui.FlexColumn(q.stale(title), build(s, q.value())).Gap(12).WithFlex(gapped(filling(), 12))
		case len(p.failed) > 0:
			return trouble(title, p.failed, p.denied, q.reload)
		default:
			return waiting("")
		}
	})
}

// stale says that what is shown could not be read again.
func (q *query[T]) stale(title string) fluidui.Element {
	failed := fluidui.Computed[reading[T], string](q.state, func(r reading[T]) string {
		if !r.Ready {
			return ""
		}

		return r.Failure
	})

	return failureLine(title, failed)
}
