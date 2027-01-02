package app

import (
	"context"
	"time"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"

	"github.com/Tarhche/cli/internal/desktop"
)

const (
	// releasesPoll is how often a newer release is looked for.
	releasesPoll = 6 * time.Hour

	// releasesWait is how long GitHub is waited for, when nobody asked.
	releasesWait = time.Minute

	// releaseTold is how long a newer release is told of.
	releaseTold = 15 * time.Second
)

// releases is the newer release of tarhche there is, which the app looks for
// by itself.
type releases struct {
	*app

	// found is what was found last, and nothing once it was installed, which
	// settled is told.
	found   *fluidui.Property[desktop.Update]
	settled chan struct{}
}

func newReleases(a *app) *releases {
	return &releases{app: a, found: fluidui.NewProperty(desktop.Update{}), settled: make(chan struct{}, 1)}
}

// follow looks for a newer release now, and every so often, until one was
// installed or ctx is done, and says so once for each there is. A build of
// one's own is left alone: every release is newer than it.
func (r *releases) follow(ctx context.Context) {
	if !r.updates.Released() {
		return
	}

	for {
		r.look(ctx)

		select {
		case <-ctx.Done():
			return
		case <-r.settled:
			return
		case <-time.After(releasesPoll):
		}
	}
}

// look looks for a newer release. That it could not is not said: nobody
// asked.
func (r *releases) look(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, releasesWait)
	defer cancel()

	update, err := r.updates.Check(ctx)
	if err != nil || !update.Available || update.Latest.Version == r.found.Get().Latest.Version {
		return
	}

	r.found.Set(update)
	r.notify(fluidui.ToastOptions{
		Title: "Tarhche " + update.Latest.Version + " is available", Description: "You have " + update.Current + ".",
		Duration: releaseTold, ActionLabel: "Show", OnAction: func() { showUpdates(scope{app: r.app, ctx: r.ctx}) },
	})
}

// settle offers the release found no more, and looks for none after it: it
// was installed, and the app runs it once it is started again.
func (r *releases) settle() {
	r.found.Set(desktop.Update{})

	select {
	case r.settled <- struct{}{}:
	default:
	}
}

// offered is the release found as the navigation offers it, as long as there
// is one.
func (r *releases) offered(s scope) fluidui.Element {
	return slot[desktop.Update](s, r.found, func(_ scope, update desktop.Update) fluidui.Element {
		if !update.Available {
			return fluidui.FlexColumn()
		}

		title := updateTo(update)

		return navigationRow(
			fluidui.NewButton(title, fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: func() { showUpdates(s) }}),
			lucide.CircleArrowUp, title, unselected,
		)
	})
}

// updateTo is what offers a release.
func updateTo(update desktop.Update) string {
	return "Update to " + update.Latest.Version
}

// upgrading is how far an upgrade came.
type upgrading struct {
	// version is what is being installed, and installed what was.
	version   string
	installed string
	restarted bool

	// handed says it was handed to the system, which asks before it installs
	// it.
	handed bool
}

// showUpdates looks for a newer release of tarhche, and upgrades the app to
// it when asked: what the release says of itself, its download, and the
// restart into it.
func showUpdates(s scope) {
	s.dialog("Check for updates", "", func(s scope, shut func()) []fluidui.Element {
		found := read(s, 0, s.updates.Check)
		at := fluidui.NewProperty(upgrading{})
		arrived := fluidui.NewProperty(desktop.UpdateProgress{})
		install, restart := newAttempt(s), newAttempt(s)

		callOff := func() {}

		upgrade := func(version string) {
			arrived.Set(desktop.UpdateProgress{})
			at.Set(upgrading{version: version})

			var installed desktop.Upgraded

			downloading, cancel := context.WithCancel(s.ctx)
			callOff = cancel

			install.do(func(context.Context) error {
				defer cancel()
				defer at.Update(func(u upgrading) upgrading {
					u.version = ""

					return u
				})

				var err error
				installed, err = s.updates.Upgrade(downloading, version, arrived.Set)

				return err
			}, func() {
				at.Set(upgrading{installed: installed.Version, handed: installed.Handed})

				if !installed.Handed {
					s.releases.settle()
				}
			})
		}

		return []fluidui.Element{slot[upgrading](s, at, func(s scope, now upgrading) fluidui.Element {
			switch {
			case now.restarted:
				return row(10, fluidui.NewSpinner().Size(18, 18), body("Restarting Tarhche…"))
			case now.handed:
				return column(14,
					body("Tarhche "+now.installed+" is downloaded.").Weight(600).Fluid(),
					body("Android asks whether to install it, and the first time whether Tarhche may install apps. It then closes this one: open Tarhche again once it is done.").Fluid(),
					foot(button("Close", noIcon, fluidui.Outline, shut), button("Ask again", noIcon, fluidui.Default, func() { upgrade(now.installed) })),
				)
			case len(now.installed) > 0:
				return column(14,
					notice("circle-check", "Upgraded to "+now.installed, "Restart Tarhche to use it.", fluidui.ToneSuccess),
					failureLine("Tarhche could not be restarted", restart.failure),
					foot(button("Later", noIcon, fluidui.Outline, shut), restart.button("Restart now", noIcon, fluidui.Default, func() {
						restart.do(func(context.Context) error { return s.updates.Restart() }, func() { at.Set(upgrading{restarted: true}) })
					})),
				)
			case len(now.version) > 0:
				return downloading(now.version, arrived, func() { callOff() })
			default:
				return column(14, offer(s, found, upgrade, shut), failureLine("Tarhche could not be upgraded", install.failure))
			}
		})}
	})
}

// offer is what looking for a newer release found, and upgrading to it.
func offer(s scope, found *query[desktop.Update], upgrade func(version string), shut func()) fluidui.Element {
	return slot[reading[desktop.Update]](s, found.state, func(s scope, r reading[desktop.Update]) fluidui.Element {
		update, latest := r.Value, r.Value.Latest

		switch {
		case !r.Ready && len(r.Failure) > 0:
			return column(14, body("Newer versions could not be looked for: "+r.Failure).Tone(fluidui.ToneDestructive).Fluid(),
				foot(button("Close", noIcon, fluidui.Outline, shut), button("Try again", noIcon, fluidui.Default, found.reload)))
		case !r.Ready:
			return row(10, fluidui.NewSpinner().Size(18, 18), body("Looking for a newer version…"))
		case !update.Available:
			return column(14, body("Tarhche "+update.Current+" is the latest version.").Fluid(), foot(button("Close", noIcon, fluidui.Default, shut)))
		}

		have := "a development build"
		if s.updates.Released() {
			have = update.Current
		}

		replaces := quiet("Upgrading replaces " + update.Target + ".").Fluid()
		if len(update.Target) == 0 {
			replaces = quiet("Android asks you before it installs it.").Fluid()
		}

		buttons := []fluidui.Element{button("Later", noIcon, fluidui.Outline, shut)}

		if len(update.Unsupported) > 0 {
			replaces = notice("info", "This build cannot upgrade itself", sentence(update.Unsupported), fluidui.ToneInfo)
		} else {
			buttons = append(buttons, button("Upgrade", lucide.Download, fluidui.Default, func() { upgrade(latest.Version) }))
		}

		return column(14,
			body("Tarhche "+latest.Version+" is available. You have "+have+".").Weight(600).Fluid(),
			row(6, quiet("Released "+ago(latest.PublishedAt)+" ·"), fluidui.Button("the release on GitHub").Variant(fluidui.Link).OnClick(func() { s.browse(latest.URL) })),
			fluidui.NewMarkdownView(fluidui.MarkdownViewOptions{Text: latest.Notes, OnLink: s.browse}).Fluid().Height(fluidui.Px(260)).NoShrink().
				Radius(10).Border(1, fluidui.Solid(fluidui.ColorBorder)),
			replaces,
			foot(buttons...),
		)
	})
}

// downloading is how much of a release arrived, of how much there is when
// that is known.
func downloading(version string, arrived fluidui.Ref[desktop.UpdateProgress], callOff func()) fluidui.Element {
	said := fluidui.Computed(arrived, func(p desktop.UpdateProgress) string {
		if p.Total <= 0 {
			return sizeText(p.Done) + " so far"
		}

		return sizeText(p.Done) + " of " + sizeText(p.Total)
	})

	return column(12,
		body("Downloading Tarhche "+version+"…").Fluid(),
		progress(0).AccessibleName("Download").
			BindNumber(fluidui.Computed(arrived, func(p desktop.UpdateProgress) float64 { return share(float64(p.Done), float64(p.Total)) / 100 })),
		quiet("").BindText(said),
		foot(button("Cancel", noIcon, fluidui.Outline, callOff)),
	)
}

// browse opens a page in the browser.
func (a *app) browse(address string) {
	a.act("Opening the browser", func(context.Context) error { return a.host.OpenURL(address) })
}
