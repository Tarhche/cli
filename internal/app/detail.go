package app

import (
	"github.com/wailsapp/wails/v3/pkg/fluidui"
)

// detailed is the page of one record: the way back while it is read, or
// when it could not be, and what build makes of it once it was.
func detailed[T any](s scope, record *query[T], title, failed string, build func(s scope, now fluidui.Ref[T]) fluidui.Element) fluidui.Element {
	return fillingSlot(s, fluidui.Computed(record.state, func(r reading[T]) phase {
		if r.Ready {
			return phase{ready: true}
		}

		return phase{failed: r.Failure, denied: r.Denied}
	}), func(s scope, p phase) fluidui.Element {
		switch {
		case p.ready:
			return fluidui.NewFlex(filling(), record.stale(failed), build(s, record.value()))
		case len(p.failed) > 0:
			return fluidui.NewFlex(filling(), headerBack(s, title, ""), trouble(failed, p.failed, p.denied, record.reload))
		default:
			return fluidui.NewFlex(filling(), headerBack(s, title, ""), waiting(""))
		}
	})
}

// headline is what the page of a record says of it at its top.
type headline struct {
	name        string
	description string
	state       string
	reason      string
}

// headOf is the top of the page of a record: what it is called, the state
// it is in, and what there is to do with it. What first offers has buttons
// of its own while there is room, and more is always in a menu.
func headOf[T any](s scope, now fluidui.Ref[T], say func(T) headline, verbs func(T) (first, more []action)) fluidui.Element {
	return slot(s, fluidui.Computed(now, say), func(s scope, said headline) fluidui.Element {
		first, more := verbs(now.Get())
		narrow := fluidui.Computed(s.wide, func(wide bool) bool { return !wide })
		parts := []fluidui.Element{stateTag(said.state, said.reason)}

		for _, a := range first {
			parts = append(parts, button(a.title, a.icon, fluidui.Outline, a.do).BindVisible(s.wide))
		}

		if len(more) > 0 {
			parts = append(parts, menu("What else to do with "+said.name, more).BindVisible(s.wide))
		}

		if len(first)+len(more) > 0 {
			parts = append(parts, menu("What to do with "+said.name, append(append([]action{}, first...), more...)).BindVisible(narrow))
		}

		return headerBack(s, said.name, said.description, parts...)
	})
}

// panel is a part of a page of a record, under a tab.
type panel struct {
	title string

	// hidden is a panel the session has nothing to do with.
	hidden bool

	// build makes it the first time it is shown; active says whether it is.
	build func(s scope, active fluidui.Ref[bool]) fluidui.Element
}

// panels are the parts of a page, one shown at a time: each is made when it
// is first shown, and kept as it was left from then on.
func panels(s scope, all ...panel) fluidui.Element {
	var offered []panel

	for _, p := range all {
		if !p.hidden {
			offered = append(offered, p)
		}
	}

	at := fluidui.NewProperty(offered[0].title)
	items := make([]fluidui.TabItem, len(offered))
	shown := make([]fluidui.Element, 0, len(offered)+1)

	for i, p := range offered {
		items[i] = fluidui.TabItem{Value: p.title, Text: p.title}
	}

	tabs := fluidui.NewTabs(fluidui.TabsProps{Items: items, Variant: fluidui.Line, Value: at.Get(), OnChange: at.Set}).Fluid().NoShrink()
	shown = append(shown, tabs)

	for _, p := range offered {
		active := fluidui.Computed(at, func(title string) bool { return title == p.title })
		visited := fluidui.NewProperty(active.Get())
		stop := active.Watch(func(active bool) {
			if active {
				visited.Set(true)
			}
		})

		s.ends(stop)

		shown = append(shown, fluidui.NewFlex(filling(), fillingSlot(s, visited, func(s scope, visited bool) fluidui.Element {
			if !visited {
				return fluidui.FlexRow()
			}

			return p.build(s, active)
		})).BindVisible(active))
	}

	return fluidui.NewFlex(gapped(filling(), 14), shown...)
}
