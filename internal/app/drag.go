package app

import (
	"context"
	"math"

	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/Tarhche/cli/internal/dragout"
)

// dragSlack is how far the pointer goes, held, before it drags something
// rather than presses it.
const dragSlack = 5

// outbound is something that can be dragged out of the window.
type outbound struct {
	name string
	dir  bool

	// from is where it comes from, as the strip of transfers says it.
	from string

	// write puts it at a path of this device, which nothing is at.
	write func(ctx context.Context, local string, progress func(done, total int64)) error
}

// draggable has an element be dragged out of the window as what it shows,
// and press done when it is pressed and let go of where it is. What is in it
// and is pressed itself, a button, is left alone.
func (a *app) draggable(element fluidui.Element, shows outbound, press func()) fluidui.Element {
	if !a.host.CanDragOut() {
		return element
	}

	var (
		held bool
		x, y float64
	)

	element.Widget.OnPointer = func(event fluidui.PointerEvent) bool {
		switch event.Phase {
		case fluidui.PointerPress:
			target, found := a.ui.Lookup(event.Target)
			held, x, y = found && target.Kind == fluidui.FlexKind, event.X, event.Y
		case fluidui.PointerMove:
			if held && math.Hypot(event.X-x, event.Y-y) > dragSlack {
				held = false

				a.dragOut(shows)
			}
		case fluidui.PointerRelease:
			if held {
				press()
			}

			held = false
		case fluidui.PointerCancel:
			held = false
		}

		return false
	}

	return element
}

// dragOut drags something out of the window from under the pointer. It is
// carried once it is dropped, like any other transfer.
func (a *app) dragOut(shows outbound) {
	a.host.DragOut(dragout.Item{Name: shows.name, Dir: shows.dir, Fetch: func(_ context.Context, path string) error {
		return a.transfers.wait(carried{name: shows.name, what: "from " + shows.from}, func(ctx context.Context, progress func(done, total int64)) error {
			return shows.write(ctx, path, progress)
		})
	}})

	// The system has the pointer from here on, and never says it was let go
	// of.
	a.ui.Post(a.ui.CancelPointer)
}
