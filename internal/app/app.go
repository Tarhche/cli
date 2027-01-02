// Package app is the desktop and the phone app: the native window of
// tarhche, drawn by the toolkit of Wails, over the services of package
// desktop.
package app

import (
	"context"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/Tarhche/cli/internal/desktop"
	"github.com/Tarhche/cli/internal/dragout"
)

// wideEnough is how wide a window shows its navigation beside its page, and
// its tables with every column.
const wideEnough = 760

// The parts of the window other parts are put in or find.
const (
	rootID = "root"
)

// host is the system the app runs on, as far as the window asks things of
// it.
type host interface {
	// OpenURL opens a page in the browser.
	OpenURL(address string) error

	// ChooseFiles asks for files on this device, and ChooseFolder for a
	// folder to put files in; nothing was chosen when it was called off.
	ChooseFiles(title string) ([]string, error)
	ChooseFolder(title string) (string, error)

	// Copy keeps text on the clipboard.
	Copy(text string)

	// CanDragOut says whether something can be dragged out of the window,
	// and DragOut does, from under the pointer.
	CanDragOut() bool
	DragOut(item dragout.Item)

	// Handheld says whether it is a phone or a tablet, where a keyboard is
	// there for a field alone.
	Handheld() bool
}

// services are what the window shows and asks of the estate.
type services struct {
	sessions  *desktop.Session
	overviews *desktop.Overviews
	resources *desktop.Resources
	workloads *desktop.Workloads
	terminals *desktop.Terminals
	forwards  *desktop.Forwards
	files     *desktop.Files
	library   *desktop.Library
	updates   *desktop.Updates
}

// app is the window and what it shows.
type app struct {
	services

	// ctx lasts as long as the app.
	ctx  context.Context
	host host
	ui   *fluidui.UI

	session   *session
	places    *trail
	transfers *transfers
	releases  *releases
	toaster   *fluidui.Toaster

	// width is how wide the window is, and wide says it has room for the
	// navigation beside the page.
	width *fluidui.Property[float64]
	wide  *fluidui.Property[bool]

	// navigating says the navigation is open over the page of a window that
	// has no room for it.
	navigating *fluidui.Property[bool]

	// working counts what is being done beside the window.
	working *fluidui.Property[int]

	ids atomic.Uint64

	// uploaded counts the files uploaded to the library, for it to read
	// them again.
	uploaded *fluidui.Property[int]
}

// newApp is the app over services, on host, for as long as ctx lasts.
func newApp(ctx context.Context, services services, host host) *app {
	a := &app{
		services:   services,
		ctx:        ctx,
		host:       host,
		places:     newTrail(),
		width:      fluidui.NewProperty(float64(windowWidth)),
		wide:       fluidui.NewProperty(true),
		navigating: fluidui.NewProperty(false),
		working:    fluidui.NewProperty(0),
		uploaded:   fluidui.NewProperty(0),
	}

	a.session = newSession(a)
	a.transfers = newTransfers(a)
	a.releases = newReleases(a)

	return a
}

// content is the window before anything was read: where the rest is put,
// under what it is told of, which is drawn last.
func (a *app) content() fluidui.Element {
	return fluidui.FlexColumn(
		fluidui.NewToaster(fluidui.ToasterOptions{Position: fluidui.ToastBottomRight, MaxVisible: 4}).Into(&a.toaster).Order(1),
	).ID(rootID).Fill().Background(fluidui.Solid(fluidui.ColorBackground)).
		WithBeforeLayout(func(ui *fluidui.UI, _ *fluidui.Widget) {
			if width := ui.Viewport.W; width > 0 {
				a.width.Set(width)
				a.wide.Set(width >= wideEnough)
			}
		})
}

// start shows the app in the window ui draws, and starts reading.
func (a *app) start(ui *fluidui.UI) {
	a.ui = ui
	a.ui.SetImageLoader(a.picture)

	a.ui.Post(func() {
		s := scope{app: a, ctx: a.ctx}
		a.check("showing the app", a.ui.AddChildTree(rootID, fillingSlot(s, a.session.stage, a.staged)))
	})

	go a.session.follow(a.ctx)
	go a.releases.follow(a.ctx)
}

// staged is what the whole window shows at a stage of the session.
func (a *app) staged(s scope, at stage) fluidui.Element {
	switch at {
	case stageApp:
		return shell(s)
	case stageLogin:
		return login(s)
	case stageUnread:
		return unread(s)
	default:
		return waiting("")
	}
}
