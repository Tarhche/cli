package app

import (
	"context"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"

	"github.com/Tarhche/cli/internal/desktop"
)

// defaultContext is the context that is always there.
const defaultContext = "default"

// contextMenu is which context the app talks to, and the others it can. What
// it opens is not its own: it stays as the contexts change.
func contextMenu(s scope) fluidui.Element {
	return slot[[]desktop.ContextInfo](s, s.session.contexts, func(_ scope, contexts []desktop.ContextInfo) fluidui.Element {
		current := "No context"
		options := []fluidui.SelectOption{{Label: "Contexts", Kind: fluidui.MenuLabel}}

		for _, c := range contexts {
			icon := noIcon
			if c.Current {
				current, icon = c.Name, lucide.Check
			}

			options = append(options, fluidui.SelectOption{Value: "use:" + c.Name, Label: c.Name, Inset: !c.Current, Icons: fluidui.IconSlots{Leading: icon}})
		}

		options = append(options, fluidui.SelectOption{Kind: fluidui.MenuSeparator},
			fluidui.SelectOption{Value: "manage", Label: "Manage contexts…", Icons: fluidui.IconSlots{Leading: lucide.Settings}})

		choose := fluidui.NewDropdownMenu(current, fluidui.DropdownMenuProps{Variant: fluidui.Ghost, Options: options, OnAction: func(chosen string) {
			if chosen == "manage" {
				manageContexts(s)

				return
			}

			s.use(chosen[len("use:"):])
		}}).AccessibleName("Context: " + current)

		return navigationRow(choose, lucide.Server, current, unselected)
	})
}

// use talks to the context of that name from then on.
func (a *app) use(contextName string) {
	a.act("Talking to "+contextName, func(context.Context) error { return a.sessions.Use(contextName) }, func() {
		a.ui.Post(a.places.clear)
		a.session.stage.Set(stageReading)
		a.session.refresh()
	})
}

// manageContexts lists the contexts the app can talk to, uses, creates and
// removes them.
func manageContexts(s scope) {
	s.dialog("Contexts", "A context is an estate of Tarhche the app and the commands talk to: its API, its workload ingress, and its website, whose pages the app opens.",
		func(s scope, shut func()) []fluidui.Element {
			return []fluidui.Element{
				slot[[]desktop.ContextInfo](s, s.session.contexts, func(s scope, contexts []desktop.ContextInfo) fluidui.Element {
					var rows []fluidui.Element
					for _, c := range contexts {
						rows = append(rows, contextRow(s, c, shut))
					}

					return column(8, rows...)
				}),
				newContext(s),
			}
		})
}

// contextRow is a context, and what there is to do with it.
func contextRow(s scope, c desktop.ContextInfo, shut func()) fluidui.Element {
	named := []fluidui.Element{body(c.Name).Weight(600).Truncate()}
	if c.Current {
		named = append(named, tag("current", fluidui.ToneInfo))
	}

	said := []fluidui.Element{row(8, named...)}
	for _, line := range []string{c.Description, c.API, prefixed("ingress ", c.Ingress), prefixed("website ", c.Web)} {
		if len(line) > 0 {
			said = append(said, quiet(line).Truncate().Fluid())
		}
	}

	actions := offered(
		action{title: "Use", icon: lucide.Check, do: when(!c.Current, func() {
			shut()
			s.use(c.Name)
		})},
		action{title: "Remove", icon: lucide.Trash, severe: true, do: when(c.Name != defaultContext, func() {
			s.act("Removing "+c.Name, func(ctx context.Context) error { return s.sessions.Remove(ctx, c.Name) }, s.session.refresh)
		})},
	)

	return row(10, fluidui.FlexColumn(said...).Gap(2).Grow(1).MinWidth(fluidui.Px(0)), menu("What to do with "+c.Name, actions)).
		Fluid().NoShrink().Padding(10, 12).Radius(10).Border(1, fluidui.Solid(fluidui.ColorBorder))
}

// newContext creates a context.
func newContext(s scope) fluidui.Element {
	const noAddress = "https://"

	name, description := fluidui.NewProperty(""), fluidui.NewProperty("")
	api, ingress, web := fluidui.NewProperty(noAddress), fluidui.NewProperty(""), fluidui.NewProperty("")
	try := newAttempt(s)

	create := func() {
		try.do(func(context.Context) error {
			return s.sessions.Create(desktop.NewContext{Name: name.Get(), Description: description.Get(), API: api.Get(), Ingress: ingress.Get(), Web: web.Get()})
		}, func() {
			for _, field := range []*fluidui.Property[string]{name, description, ingress, web} {
				field.Set("")
			}

			api.Set(noAddress)
			s.session.refresh()
		})
	}

	return card("New context",
		beside(
			input("Name", "", fluidui.Input().BindValue(name), try.field("name")),
			input("Description", "", fluidui.Input().BindValue(description), try.field("description")),
		),
		beside(
			input("API", "", fluidui.Input().BindValue(api), try.field("api")),
			input("Workload ingress", "", fluidui.Input().Placeholder("https://workload.example.com").BindValue(ingress), try.field("ingress")),
		),
		input("Website", "The app opens its pages: a public one, an edit page of the web dashboard. With none, it links to nothing.",
			fluidui.Input().Placeholder("https://example.com").BindValue(web), try.field("web")),
		failureLine("It could not be created", try.failure),
		foot(try.button("Create", lucide.Plus, fluidui.Default, create)),
	)
}
