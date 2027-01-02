package app

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"

	"github.com/Tarhche/cli/internal/desktop"
)

// login signs in to the context the app talks to: in a browser, through the
// estate's authorization server, or with an identity and a password. It is
// shown whenever that context has no session, and says why the last one
// ended when that was told.
func login(s scope) fluidui.Element {
	identity, password := fluidui.NewProperty(""), fluidui.NewProperty("")
	password.MarkSecret()

	byPassword, byBrowser := newAttempt(s), newAttempt(s)

	callOff := func() {}

	inBrowser := func() {
		byPassword.failure.Set("")

		waiting, cancel := context.WithCancel(s.ctx)
		callOff = cancel

		byBrowser.do(func(context.Context) error {
			defer cancel()

			return s.sessions.LoginWithBrowser(waiting)
		}, s.session.refresh)
	}

	withPassword := func() {
		byBrowser.failure.Set("")
		byPassword.do(func(ctx context.Context) error {
			return s.sessions.LoginWithPassword(ctx, identity.Get(), password.Get())
		}, s.session.refresh)
	}

	idle := fluidui.Computed[bool, bool](byBrowser.running, func(running bool) bool { return !running })

	version := slot[desktop.Update](s, s.releases.found, func(_ scope, found desktop.Update) fluidui.Element {
		offer := "Check for updates"
		if found.Available {
			offer = updateTo(found)
		}

		return row(4, quiet("Version "+s.updates.Version()), quiet("·"),
			fluidui.Button(offer).Variant(fluidui.Link).OnClick(func() { showUpdates(s) }),
		).Justify(fluidui.JustifyCenter).Fluid().NoShrink()
	})

	parts := []fluidui.Element{
		slot[desktop.Status](s, s.session.status, func(_ scope, status desktop.Status) fluidui.Element {
			return column(4,
				row(8, fluidui.Text("Sign in").FontSize(sizeTitle).Weight(600).Grow(1),
					fluidui.FlexRow(contextMenu(s)).Width(fluidui.Px(150)).NoShrink()).Fluid(),
				body("to "+status.Context.Name+", "+status.Context.API).FontSize(13).Muted().Truncate().Fluid(),
			)
		}),
		ended(s),
		failureLine("The session could not be read", s.session.failure),
		failureLine("Signing in in the browser failed", byBrowser.failure),
		button("Sign in with browser", lucide.Globe, fluidui.Default, inBrowser).Fluid().Height(fluidui.Px(40)).BindVisible(idle),
		row(10,
			fluidui.NewSpinner().Size(18, 18).NoShrink(),
			body("Waiting for your browser…").Grow(1),
			button("Cancel", noIcon, fluidui.Ghost, func() { callOff() }),
		).Fluid().NoShrink().BindVisible(byBrowser.running),
		row(10, fluidui.NewSeparator().Grow(1), quiet("or with a password"), fluidui.NewSeparator().Grow(1)).Fluid().NoShrink(),
		failureLine("Signing in failed", byPassword.failure),
		input("Username or email", "", fluidui.Input().BindValue(identity).OnCommit(func(string) { _ = s.ui.Focus("password") }), byPassword.field("identity")),
		input("Password", "", secret(fluidui.Input()).ID("password").BindValue(password).OnCommit(func(string) { withPassword() }), byPassword.field("password")),
		byPassword.button("Sign in", noIcon, fluidui.Outline, withPassword),
		version,
	}

	return centred(parts...)
}

// centred is a card in the middle of the window.
func centred(parts ...fluidui.Element) fluidui.Element {
	return fluidui.ScrollArea(
		fluidui.FlexColumn(
			column(16, parts...).NoShrink().Padding(24).MaxWidth(fluidui.Px(440)).Radius(16).
				Background(fluidui.Solid(fluidui.ColorCard)).Border(1, fluidui.Solid(fluidui.ColorBorder)),
		).Fluid().MinHeight(fluidui.Percent(100)).Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).Padding(24, 16),
	).WithFlex(filling())
}

// secret is an input that does not show what is typed.
func secret(input fluidui.Element) fluidui.Element {
	input.Widget.Password = true

	return input
}

// ended says why the last session ended, when that was told: the account is
// blocked, or it ran out.
func ended(s scope) fluidui.Element {
	return slot(s, fluidui.Computed2[desktop.Status, ending](s.session.status, s.session.ended, func(status desktop.Status, ended ending) ending {
		if ended.context != status.Context.Name {
			return ending{}
		}

		return ended
	}), func(_ scope, ended ending) fluidui.Element {
		switch {
		case ended.blocked:
			why := ended.reason
			if len(why) == 0 {
				why = "The estate refuses every request of yours, so you were signed out."
			}

			return notice("lock", "Your account is blocked", sentence(why)+" Signing in again is refused until an administrator lets you in.", fluidui.ToneDestructive)
		case ended.expired:
			return notice("clock", "Your session has expired", "It ran out, or was signed out of elsewhere. Sign in again to go on.", fluidui.ToneInfo)
		default:
			return fluidui.FlexRow()
		}
	})
}

// unread says that the session, or what it may do, could not be read.
func unread(s scope) fluidui.Element {
	return centred(
		heading("What you may do could not be read"),
		body("").Muted().Fluid().BindText(s.session.failure),
		row(8, contextMenu(s), spacer(), button("Try again", lucide.RefreshCw, fluidui.Default, s.session.refresh)).Fluid(),
	)
}
