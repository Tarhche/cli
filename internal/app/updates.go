package app

import (
	"context"
	"regexp"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"

	"github.com/Tarhche/cli/internal/desktop"
)

// released is a version of a release, rather than of a build of one's own.
var released = regexp.MustCompile(`^\d+\.\d+\.\d+`)

// upgrading is how far an upgrade came.
type upgrading struct {
	// version is what is being installed, and installed what was.
	version   string
	installed string
	restarted bool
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
			}, func() { at.Set(upgrading{installed: installed.Version}) })
		}

		return []fluidui.Element{slot[upgrading](s, at, func(s scope, now upgrading) fluidui.Element {
			switch {
			case now.restarted:
				return row(10, fluidui.NewSpinner().Size(18, 18), body("Restarting Tarhche…"))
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
		if released.MatchString(update.Current) {
			have = update.Current
		}

		replaces := quiet("Upgrading replaces " + update.Target + ".").Fluid()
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
