package app

import (
	"context"
	_ "embed"
	"errors"
	"io"
	"log/slog"
	"os"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/window"

	"github.com/Tarhche/cli/internal/auth"
	"github.com/Tarhche/cli/internal/command"
	"github.com/Tarhche/cli/internal/credentials"
	"github.com/Tarhche/cli/internal/desktop"
	"github.com/Tarhche/cli/internal/dragout"
	"github.com/Tarhche/cli/internal/resource"
	"github.com/Tarhche/cli/internal/upgrade"
	"github.com/Tarhche/cli/internal/version"
)

const (
	// name is what the app and its window are called.
	name = "Tarhche"

	windowWidth  = 1200
	windowHeight = 800
)

// The app's icons: its own, and the tray's, a glyph that is black, which
// macOS tints as it tints every template icon, and one that is white for a
// tray that is dark elsewhere.
var (
	//go:embed icons/app.png
	appIcon []byte

	//go:embed icons/tray.png
	trayIcon []byte

	//go:embed icons/tray-dark.png
	trayDarkIcon []byte
)

// ErrNoDisplay is a machine the desktop app cannot open a window on.
var ErrNoDisplay = errors.New("the desktop app needs a display to open on: neither DISPLAY nor WAYLAND_DISPLAY is set")

// Run opens the app on the context cli talks to, and returns once it is
// closed or ctx is done.
func Run(ctx context.Context, cli *command.Cli) error {
	if err := displayable(runtime.GOOS, os.Getenv); err != nil {
		return err
	}

	cfg, err := cli.Config()
	if err != nil {
		return err
	}

	contextName, err := cli.ContextName()
	if err != nil {
		return err
	}

	store, err := credentials.OpenWith(cfg, keychain(runtime.GOOS))
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// On macOS the app quits without Run returning, so that what it started
	// is ended as it shuts down.
	shutdown := cancel

	native := application.New(application.Options{
		Name:                        name,
		Description:                 "Tarhche on the desktop",
		Icon:                        appIcon,
		Mac:                         application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		Logger:                      slog.New(slog.DiscardHandler),
		DisableDefaultSignalHandler: true,
		OnShutdown:                  func() { shutdown() },
	})

	device := &system{goos: runtime.GOOS, app: native}
	manager := auth.New(cfg, store, auth.WithInteractive(false), auth.WithPrompt(io.Discard), auth.WithBrowser(device.OpenURL))
	workspace := desktop.NewWorkspace(contextName, desktop.NewOpener(cli, cfg, manager, contextName))
	streams := desktop.NewStreams()

	var a *app

	forwards := desktop.NewForwards(ctx, workspace, streams, func(stopped desktop.ForwardStopped) { a.forwardStopped(stopped) })
	shutdown = func() {
		cancel()

		_ = forwards.Close()

		dragout.Clean()
	}

	a = newApp(ctx, services{
		sessions:  desktop.NewSession(workspace, manager),
		overviews: desktop.NewOverviews(workspace),
		resources: desktop.NewResources(workspace, resource.All),
		workloads: desktop.NewWorkloads(workspace),
		terminals: desktop.NewTerminals(workspace, streams),
		forwards:  forwards,
		files:     desktop.NewFiles(workspace, streams),
		library:   desktop.NewLibrary(workspace),
		updates:   desktop.NewUpdates(upgrade.New(append(installing(), upgrade.WithUserAgent(version.UserAgent()))...), func() []string { return workspace.Cli().Globals.Flags() }, native.Quit),
	}, device)

	shown := native.Window.NewFluidUIWindow(application.FluidUIWindowOptions{
		Name:           "main",
		Title:          name,
		Width:          windowWidth,
		Height:         windowHeight,
		MinWidth:       360,
		MinHeight:      480,
		EnableFileDrop: true,
		Content: window.Content(a.content, window.WithView(func(v *window.View) {
			setFaces(v)
			a.start(v.UI)
		})),
	})
	device.window = shown
	shown.OnWindowEvent(events.Common.WindowFocus, func(*application.WindowEvent) { a.session.fronted() })

	if !handheld(runtime.GOOS) {
		newTray(native, shown, a)
	}

	if runtime.GOOS == "darwin" {
		native.Menu.Set(newMenuBar(native, shown, a))
	}

	stop := context.AfterFunc(ctx, native.Quit)
	defer stop()

	return native.Run()
}

// displayable says why the app cannot open a window on goos, if it cannot:
// beside macOS, Windows and phones, it needs an X or a Wayland display,
// which getenv says where to find.
func displayable(goos string, getenv func(string) string) error {
	switch {
	case goos == "darwin", goos == "windows", handheld(goos):
		return nil
	case len(getenv("DISPLAY")) > 0, len(getenv("WAYLAND_DISPLAY")) > 0:
		return nil
	default:
		return ErrNoDisplay
	}
}

// newTray puts the app in the system tray, with a menu that brings its
// window forward, looks for a newer release and quits it.
func newTray(native *application.App, shown foreground, a *app) {
	menu := native.NewMenu()
	menu.Add("Open").OnClick(func(*application.Context) {
		bringForward(shown)
	})
	menu.Add(checkForUpdatesLabel).OnClick(func(*application.Context) {
		a.checkForUpdates(shown)
	})
	menu.AddSeparator()
	menu.Add("Quit").OnClick(func(*application.Context) {
		native.Quit()
	})

	tray := native.SystemTray.New()
	tray.SetTooltip(name)
	tray.SetMenu(menu)

	if runtime.GOOS == "darwin" {
		tray.SetTemplateIcon(trayIcon)

		return
	}

	tray.SetIcon(trayIcon)
	tray.SetDarkModeIcon(trayDarkIcon)
}

// newMenuBar is the macOS menu bar: the one Wails gives every app, with
// Check for Updates… under About in the app's menu, and no Help menu, whose
// one item would take the window away from the app to Wails' website.
func newMenuBar(native *application.App, shown foreground, a *app) *application.Menu {
	bar := native.NewMenu()

	appMenu := bar.AddSubmenu(name)
	appMenu.AddRole(application.About)
	appMenu.Add(checkForUpdatesLabel).OnClick(func(*application.Context) {
		a.checkForUpdates(shown)
	})
	appMenu.AddSeparator()
	appMenu.AddRole(application.ServicesMenu)
	appMenu.AddSeparator()
	appMenu.AddRole(application.Hide)
	appMenu.AddRole(application.HideOthers)
	appMenu.AddRole(application.UnHide)
	appMenu.AddSeparator()
	appMenu.AddRole(application.Quit)

	bar.AddRole(application.FileMenu)
	bar.AddRole(application.EditMenu)
	bar.AddRole(application.ViewMenu)
	bar.AddRole(application.WindowMenu)

	return bar
}

// checkForUpdatesLabel is what the menu item that looks for a newer
// release says.
const checkForUpdatesLabel = "Check for Updates…"

// foreground is a window that can be brought in front of every other.
type foreground interface {
	UnMinimise()
	Show() application.Window
	Focus()
}

// bringForward shows window in front of every other.
func bringForward(window foreground) {
	window.UnMinimise()
	window.Show()
	window.Focus()
}

// checkForUpdates brings the window forward and looks for a newer release
// of tarhche in it.
func (a *app) checkForUpdates(shown foreground) {
	bringForward(shown)
	showUpdates(scope{app: a, ctx: a.ctx})
}

// forwardStopped says that a port forward stopped without being asked to.
func (a *app) forwardStopped(stopped desktop.ForwardStopped) {
	why := "It was stopped."
	if stopped.Err != nil {
		why = sentence(stopped.Err.Error())
	}

	a.notify(fluidui.ToastOptions{Title: "The forward to " + stopped.Forward.Address + " stopped", Description: why, Variant: fluidui.Destructive})
}

// system is the computer or the phone the app runs on.
type system struct {
	goos string
	app  *application.App

	// window is the app's window, once there is one.
	window *application.WebviewWindow
}

// OpenURL opens a page in the browser.
func (s *system) OpenURL(address string) error {
	if handheld(s.goos) {
		application.Mobile.OpenURL(address)

		return nil
	}

	return s.app.Browser.OpenURL(address)
}

// ChooseFiles asks for files and folders to read.
func (s *system) ChooseFiles(title string) ([]string, error) {
	return s.app.Dialog.OpenFile().SetTitle(title).CanChooseFiles(true).CanChooseDirectories(true).PromptForMultipleSelection()
}

// ChooseFolder asks for a folder to write in, but on Android, which hands an
// app none: what is saved there is saved with everything downloaded.
func (s *system) ChooseFolder(title string) (string, error) {
	if s.goos == "android" {
		return downloads(os.Getenv), nil
	}

	return s.app.Dialog.OpenFile().SetTitle(title).CanChooseFiles(false).CanChooseDirectories(true).CanCreateDirectories(true).PromptForSingleSelection()
}

// Copy keeps text on the clipboard.
func (s *system) Copy(text string) {
	s.app.Clipboard.SetText(text)
}

// CanDragOut says whether something can be dragged out of the window.
func (s *system) CanDragOut() bool {
	return dragout.Supported
}

// DragOut drags something out of the window, once what the pointer did is
// dealt with: on Windows nothing else is until it is dropped.
func (s *system) DragOut(item dragout.Item) {
	application.InvokeAsync(func() {
		if at := s.window.NativeWindow(); at != nil {
			_ = dragout.Begin(at, item)
		}
	})
}

// Handheld says whether it is a phone or a tablet.
func (s *system) Handheld() bool {
	return handheld(s.goos)
}
