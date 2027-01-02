package app

import (
	"slices"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"

	"github.com/Tarhche/cli/internal/desktop"
)

const (
	// navigationWidth is how wide the navigation is beside the page.
	navigationWidth = 232

	// sheetWidth is how wide it is over one.
	sheetWidth = 288

	// rowHeight is how tall a row of the navigation is.
	rowHeight = 36
)

// shell is the app once it is signed in: its navigation, beside the page or
// over it, and the page it is on, as far as the session may see them.
func shell(s scope) fluidui.Element {
	if len(s.places.gone) == 0 {
		if home, known := s.session.access.Get().home(); known {
			s.places.open(home)
		}
	}

	narrow := fluidui.Computed[bool, bool](s.wide, func(wide bool) bool { return !wide })
	s.ends(s.wide.Watch(func(wide bool) {
		if wide {
			s.navigating.Set(false)
		}
	}))

	beside := fluidui.FlexColumn(navigation(s, false)).Width(fluidui.Px(navigationWidth)).Height(fluidui.Percent(100)).NoShrink().
		Background(fluidui.Solid(fluidui.ColorSidebar)).BindVisible(s.wide)
	over := fluidui.NewSheet(fluidui.SheetProps{HideClose: true, Options: fluidui.SheetOptions{Side: fluidui.SheetLeft, Extent: sheetWidth}},
		fluidui.FlexColumn(navigation(s, true)).Fill(),
	).BindOpen(s.navigating)

	main := fluidui.NewFlex(filling(), topBar(s).BindVisible(narrow), outlet(s), s.transfers.strip(s))

	return fluidui.NewFlex(fluidui.FlexStyle{Direction: fluidui.Row, Grow: 1, Width: fluidui.Percent(100), MinHeight: fluidui.Px(0)}, beside, main, over)
}

// topBar is what a window with no room for the navigation has instead.
func topBar(s scope) fluidui.Element {
	return row(8,
		iconButton(lucide.Menu, "Navigation", func() { s.navigating.Set(true) }),
		body(name).Weight(600).Grow(1),
		fluidui.FlexRow(accountMenu(s, false)).Width(fluidui.Px(40)).NoShrink(),
	).Fluid().NoShrink().Padding(8, 12)
}

// outlet is the page the app is on, as far as the session may see it.
func outlet(s scope) fluidui.Element {
	type shown struct {
		view   view
		access access
	}

	at := fluidui.Computed2[view, access](s.places.at, s.session.access, func(v view, a access) shown { return shown{view: v, access: a} })

	return fillingSlot(s, at, func(s scope, at shown) fluidui.Element {
		content := page(s, at.access, at.view)

		return fluidui.NewFlex(filling(), content).WithBeforeLayout(func(ui *fluidui.UI, w *fluidui.Widget) {
			if s.wide.Get() {
				w.Flex.Padding = fluidui.Edges{Top: 24, Right: 28, Bottom: 0, Left: 28}
			} else {
				w.Flex.Padding = fluidui.Edges{Top: 4, Right: 14, Bottom: 0, Left: 14}
			}
		})
	})
}

// page is what a view shows, when the session may see it.
func page(s scope, may access, v view) fluidui.Element {
	if !may.allows(v) {
		return notAllowed(s, may)
	}

	switch v.page {
	case pageContainers:
		return containersPage(s)
	case pageContainer:
		return containerPage(s, v.vm, v.id)
	case pageVMs:
		return vmsPage(s)
	case pageVM:
		return vmPage(s, v.vm)
	case pageCreateVM:
		return createVMPage(s, v.id)
	case pageRunContainer:
		return runContainerPage(s, v.vm)
	case pageDeployStack:
		return deployStackPage(s, v.vm)
	case pageFiles:
		return libraryPage(s)
	case pageResource:
		d, _ := may.definition(v.name)
		if v.name == resourceSession && slices.Contains(d.Audiences, audienceMine) {
			return sessionsPage(s)
		}

		return resourcePage(s, d, v)
	case pageImages:
		return imagesPage(s)
	case pageVolumes:
		return volumesPage(s)
	case pageNetworks:
		return networksPage(s)
	case pageStacks:
		return stacksPage(s)
	case pageStack:
		return stackPage(s, v.id)
	case pageSnapshots:
		return snapshotsPage(s)
	case pageForwards:
		return forwardsPage(s)
	default:
		return notAllowed(s, may)
	}
}

// notAllowed is where the session may not go, or may go no more since its
// roles changed: the first of what they allow is a press away.
func notAllowed(s scope, may access) fluidui.Element {
	home, known := may.home()
	if !known {
		return nothing(lucide.Lock, "Your roles let you see nothing here yet", "Ask an administrator for a role, and what it allows appears here as your session is renewed.")
	}

	return nothing(lucide.Lock, "Your roles do not let you see this", "What they allow is in the navigation.",
		button("Go to what you may see", noIcon, fluidui.Outline, func() { s.places.open(home) }))
}

// header is a page's title, what it is about, and what it offers to do.
func header(title, description string, actions ...fluidui.Element) fluidui.Element {
	return headed(title, description, nil, actions...)
}

// headerBack is the header of a page that was come to from another.
func headerBack(s scope, title, description string, actions ...fluidui.Element) fluidui.Element {
	return headed(title, description, s.goBack, actions...)
}

func headed(title, description string, back func(), actions ...fluidui.Element) fluidui.Element {
	said := []fluidui.Element{fluidui.Text(title).FontSize(sizeTitle).Weight(600).Truncate().Fluid()}
	if len(description) > 0 {
		said = append(said, body(description).FontSize(13).Muted().Fluid())
	}

	named := []fluidui.Element{}
	if back != nil {
		named = append(named, iconButton(lucide.ArrowLeft, "Back", back))
	}

	named = append(named, fluidui.FlexColumn(said...).Gap(3).Grow(1).MinWidth(fluidui.Px(0)))

	parts := []fluidui.Element{row(8, named...).Grow(1).Basis(fluidui.Px(260)).MinWidth(fluidui.Px(0))}
	if len(actions) > 0 {
		parts = append(parts, row(8, actions...).Wrap())
	}

	return row(12, parts...).Wrap().Fluid().NoShrink().Padding(0, 0, 14, 0)
}

// open goes to a view.
func (a *app) open(v view) {
	a.navigating.Set(false)
	a.places.open(v)
}

// replace goes to a view in place of the form that made it.
func (a *app) replace(v view) {
	a.places.replace(v)
}

// goneBack goes back once what was shown is no more.
func (a *app) goneBack() {
	a.ui.Post(a.goBack)
}

// goBack goes back to the view before, or where the app starts.
func (a *app) goBack() {
	home, _ := a.session.access.Get().home()
	a.places.back(home)
}

// navigation is everywhere the session may go, which context that is in,
// and who it is of.
func navigation(s scope, over bool) fluidui.Element {
	places := fillingSlot[access](s, s.session.access, func(s scope, may access) fluidui.Element {
		var rows []fluidui.Element

		for i, part := range may.sections() {
			top := 16.0
			if i == 0 {
				top = 4
			}

			rows = append(rows, fluidui.Text(strings.ToUpper(part.title)).FontSize(11).Weight(600).Muted().Padding(top, 10, 6, 10).NoShrink())
			for _, p := range part.places {
				rows = append(rows, placeRow(s, p))
			}
		}

		return fluidui.ScrollArea(column(2, rows...).NoShrink().Padding(0, 10, 12, 10)).WithFlex(filling())
	})

	brand := row(10,
		fluidui.FlexRow(fluidui.NewIcon(lucide.Box, fluidui.IconOptions{Color: fluidui.ColorPrimary}).Size(18, 18)).
			Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).Size(32, 32).NoShrink().Radius(9).Background(fluidui.Solid(fluidui.ColorMuted)),
		fluidui.Text(name).FontSize(sizeHeading).Weight(700).Grow(1),
	).NoShrink().Padding(18, 18, 12, 18)

	// What closes it has the focus as it opens, which would say its name over
	// the first places.
	if over {
		brand = brand.WithChildren(iconButton(lucide.X, "Close the navigation", func() { s.navigating.Set(false) }).WithTooltip(""))
	}

	return fluidui.NewFlex(filling(), brand, places,
		fluidui.NewSeparator().Fluid().NoShrink(),
		column(4, contextMenu(s), accountMenu(s, true)).NoShrink().Padding(10),
	).Height(fluidui.Percent(100))
}

// placeRow is a place in the navigation, marked while the app is there.
func placeRow(s scope, p place) fluidui.Element {
	under := p.view.under()

	return navigationRow(
		fluidui.NewButton(p.title, fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: func() { s.open(p.view) }}),
		p.icon, p.title, func() bool { return s.places.at.Get().under() == under },
	)
}

// navigationRow draws a button as a row of the navigation: its icon and
// what it says from the left, on its own ground while it is selected.
func navigationRow(button fluidui.Element, icon lucide.Icon, title string, selected func() bool) fluidui.Element {
	button.Widget.PaintControl = func(r *fluidui.Renderer, w *fluidui.Widget, state fluidui.ControlState) bool {
		theme, bounds := r.Theme, w.Bounds
		ink, weight := theme.SidebarForeground, 400

		switch {
		case selected():
			r.Fill(bounds, 8, theme.SidebarAccent)
			ink, weight = theme.SidebarAccentForeground, 600
		case state.Hovered || state.Pressed:
			hover := theme.SidebarAccent
			hover.A /= 2
			r.Fill(bounds, 8, hover)
		}

		if state.Focused {
			r.Border(bounds, 8, 2, theme.Ring)
		}

		_ = r.DrawIcon(fluidui.Rect{X: bounds.X + 10, Y: bounds.Y + (bounds.H-17)/2, W: 17, H: 17}, icon, fluidui.IconOptions{Color: ink, StrokeWidth: 1.75})
		r.Text(fluidui.Rect{X: bounds.X + 38, Y: bounds.Y, W: bounds.W - 46, H: bounds.H}, title, sizeBody, weight, ink, false)

		return true
	}

	return button.Fluid().Height(fluidui.Px(rowHeight)).NoShrink()
}

// unselected is a row that is never marked.
func unselected() bool {
	return false
}

// accountMenu is who the app is signed in as, and signing out. What it opens
// is not its own: it stays as the session changes.
func accountMenu(s scope, named bool) fluidui.Element {
	return slot[desktop.Status](s, s.session.status, func(_ scope, status desktop.Status) fluidui.Element {
		who := whoIs(status)

		how := "in a browser"
		if status.Method == "password" {
			how = "with a password"
		}

		options := []fluidui.SelectOption{{Label: who, Kind: fluidui.MenuLabel}}
		if status.User != nil {
			if said := joined(prefixed("@", status.User.Username), status.User.Email); len(said) > 0 {
				options = append(options, fluidui.SelectOption{Label: said, Kind: fluidui.MenuLabel})
			}
		}

		actions := offered(
			action{title: "Check for updates…", icon: lucide.RefreshCw, do: when(!s.host.Handheld(), func() { showUpdates(s) })},
			action{title: "Sign out", icon: lucide.LogOut, severe: true, do: func() {
				s.act("Signing out", s.sessions.Logout, s.session.refresh)
			}},
		)

		options = append(options, fluidui.SelectOption{Label: "Signed in " + how + " to " + status.Context.Name, Kind: fluidui.MenuLabel}, fluidui.SelectOption{Kind: fluidui.MenuSeparator})
		options = append(options, optionsOf(actions)...)

		label := ""
		if named {
			label = who
		}

		account := fluidui.NewDropdownMenu(label, fluidui.DropdownMenuProps{Variant: fluidui.Ghost, Options: options, OnAction: doing(actions)}).AccessibleName("Account: " + who)
		if named {
			return navigationRow(account, lucide.CircleUser, who, unselected)
		}

		return account.Icon("circle-user")
	})
}

// whoIs is who a session is of, as far as it says.
func whoIs(status desktop.Status) string {
	if user := status.User; user != nil {
		for _, said := range []string{user.Name, user.Username} {
			if len(said) > 0 {
				return said
			}
		}
	}

	if len(status.Subject) > 0 {
		return status.Subject
	}

	return "Signed in"
}

// prefixed is text after prefix, nothing when there is none.
func prefixed(prefix, text string) string {
	if len(text) == 0 {
		return ""
	}

	return prefix + text
}
