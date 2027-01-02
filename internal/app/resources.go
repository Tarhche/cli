package app

import (
	"cmp"
	"context"
	"net/url"
	"slices"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"

	"github.com/Tarhche/cli/internal/desktop"
)

// listings are what the listings of a resource are called.
var listings = map[string]string{audienceMine: "Mine", audienceEveryone: "Everybody's", audienceSpam: "Spam"}

// linkIcons are the icons of what a row leads to, by the kind of its link.
var linkIcons = map[string]lucide.Icon{"view": lucide.Eye, "edit": lucide.Pencil, "list": lucide.ListChecks, "public": lucide.Globe}

// listingsOf are the listings of a resource the session may read, spam
// last.
func listingsOf(d desktop.ResourceDefinition) []string {
	all := slices.Clone(d.Audiences)
	if d.Spam {
		all = append(all, audienceSpam)
	}

	return all
}

// actionsOf are the actions a listing of a resource is offered, one of each
// name: its audience's own, or the other's when only it has one of that
// name, when the session may ask it; those asked of one thing when keyed,
// those asked of the resource otherwise.
func actionsOf(d desktop.ResourceDefinition, everyone, keyed bool) []desktop.ResourceAction {
	var chosen []desktop.ResourceAction

	for _, a := range d.Actions {
		at := slices.IndexFunc(chosen, func(was desktop.ResourceAction) bool { return was.Name == a.Name })

		switch {
		case at < 0:
			chosen = append(chosen, a)
		case chosen[at].Mine == everyone && a.Mine != everyone:
			chosen[at] = a
		}
	}

	return slices.DeleteFunc(chosen, func(a desktop.ResourceAction) bool { return a.Keyed != keyed || !a.Allowed })
}

// filtersOf are the filters a listing of a resource takes: that of spam
// takes none.
func filtersOf(d desktop.ResourceDefinition, listing string) []desktop.ResourceFilter {
	var taken []desktop.ResourceFilter

	for _, f := range d.Filters {
		if listing != audienceSpam && (len(f.Audiences) == 0 || slices.Contains(f.Audiences, listing)) {
			taken = append(taken, f)
		}
	}

	return taken
}

// rowName is what a row is called where it is named: the first thing it
// says, or its key.
func rowName(r desktop.Row) string {
	for _, said := range r.Cells {
		if len(trimmed(said)) > 0 {
			return said
		}
	}

	return strings.Join(r.Key, "/")
}

// narrowing are the filters a link to another listing of the app opens it
// narrowed by, which it leads to as a query.
func narrowing(to string) map[string]string {
	filters := map[string]string{}

	query, err := url.ParseQuery(to)
	if err != nil {
		return filters
	}

	for name, values := range query {
		filters[name] = values[0]
	}

	return filters
}

// asking is what a listing is asked for.
type asking struct {
	listing string
	page    int

	// cursors are where each page so far of a listing paged by a cursor
	// went on from, the first from nowhere.
	cursors []string

	filters map[string]string
}

// anew is the first page of the same.
func (a asking) anew() asking {
	a.page, a.cursors = 1, nil

	return a
}

// query is what the API is asked.
func (a asking) query() desktop.ListQuery {
	asked := desktop.ListQuery{Page: uint(max(1, a.page)), Spam: a.listing == audienceSpam}
	if len(a.cursors) > 0 {
		asked.Cursor = a.cursors[len(a.cursors)-1]
	}

	if !asked.Spam {
		asked.Filters = a.filters
	}

	return asked
}

// answered is what a listing answered, and what it was asked for.
type answered struct {
	asked asking
	desktop.Listing
}

// resourceView is the page of a resource the dashboard manages, as its
// definition describes it for the session.
type resourceView struct {
	s     scope
	d     desktop.ResourceDefinition
	asked *fluidui.Property[asking]
	read  *query[answered]
}

// resourcePage is the listing of a resource, laid out as its table, of
// one's own things, everybody's or what was taken for spam, as far as the
// session may list them, and what the web dashboard offers to do with each
// row. What needs a form of the dashboard's own, making one, showing or
// changing it, opens that page of the website in the browser.
func resourcePage(s scope, d desktop.ResourceDefinition, v view) fluidui.Element {
	all := listingsOf(d)

	listing := v.audience
	if !slices.Contains(all, listing) {
		listing = all[0]
	}

	r := &resourceView{s: s, d: d, asked: fluidui.NewProperty(asking{listing: listing, page: 1, filters: v.filters})}
	r.read = read(s, 0, func(ctx context.Context) (answered, error) {
		asked := r.asked.Get()
		answer, err := s.resources.List(ctx, d.Name, asked.listing != audienceMine, asked.query())

		return answered{asked: asked, Listing: answer}, err
	})
	s.ends(r.asked.Watch(func(asking) { r.read.reload() }))

	return r.element(all)
}

func (r *resourceView) element(all []string) fluidui.Element {
	lower := strings.ToLower(r.d.Title)
	parts := []fluidui.Element{header(r.d.Title, r.d.Description, r.heading()...)}

	if len(all) > 1 {
		options := make([]option, len(all))
		for i, listing := range all {
			options[i] = option{value: listing, text: listings[listing]}
		}

		chosen := fluidui.NewProperty(r.asked.Get().listing)
		r.s.ends(chosen.Watch(func(listing string) {
			r.asked.Update(func(asked asking) asking {
				asked.listing = listing

				return asked.anew()
			})
		}))
		parts = append(parts, choice(chosen, options...).Padding(0, 0, 12, 0))
	}

	return fluidui.NewFlex(filling(), append(parts, r.read.shown(r.s, "The "+lower+" could not be read", func(s scope, read fluidui.Ref[answered]) fluidui.Element {
		rows := fluidui.Computed(read, func(a answered) []desktop.Row { return a.Rows })

		return fluidui.NewFlex(gapped(filling(), 12),
			filled(s, rows, nothing(lucide.FileText, "No "+lower, r.none()), func(s scope) fluidui.Element {
				type laid struct {
					listing string
					columns []string
				}

				return fillingSlot(s, fluidui.Computed(read, func(a answered) laid { return laid{listing: a.asked.listing, columns: a.Columns} }), func(s scope, l laid) fluidui.Element {
					return r.table(l.listing, l.columns).element(s, rows)
				})
			}),
			r.turning(s, read),
		)
	}))...)
}

// none is why there may be nothing.
func (r *resourceView) none() string {
	if len(r.asked.Get().filters) > 0 {
		return "None of them is what they are narrowed by."
	}

	return ""
}

// heading are what the page itself is asked: to narrow its listing, the
// actions of the resource, and making one.
func (r *resourceView) heading() []fluidui.Element {
	var buttons []fluidui.Element

	narrow := slotIn(r.s, fluidui.FlexStyle{NoShrink: true}, fluidui.Computed(r.asked, func(asked asking) asking { return asking{listing: asked.listing, filters: asked.filters} }), func(_ scope, asked asking) fluidui.Element {
		if len(filtersOf(r.d, asked.listing)) == 0 {
			return fluidui.FlexRow()
		}

		said := "Filter"
		if len(asked.filters) > 0 {
			said = "Filter (" + numberText(len(asked.filters)) + ")"
		}

		return button(said, lucide.Funnel, fluidui.Outline, r.narrow)
	})

	if len(r.d.Filters) > 0 {
		buttons = append(buttons, narrow)
	}

	everyone := r.asked.Get().listing != audienceMine
	for _, a := range actionsOf(r.d, everyone, false) {
		buttons = append(buttons, button(a.Title, lucide.Play, fluidui.Outline, func() { r.do(a, nil) }))
	}

	if len(r.d.New.URL) > 0 {
		buttons = append(buttons, button(r.d.New.Name, lucide.Plus, fluidui.Default, func() { r.s.browse(r.d.New.URL) }).
			WithTooltip("Opens in the browser"))
	}

	return buttons
}

// narrow asks what to narrow the listing by.
func (r *resourceView) narrow() {
	const anything = "any"

	asked := r.asked.Get()

	r.s.dialog("Filter "+strings.ToLower(r.d.Title), "", func(_ scope, shut func()) []fluidui.Element {
		var inputs []fluidui.Element

		said := map[string]*fluidui.Property[string]{}

		for _, f := range filtersOf(r.d, asked.listing) {
			value := fluidui.NewProperty(asked.filters[f.Name])
			said[f.Name] = value
			name := strings.ReplaceAll(f.Name, "_", " ")
			hint := sentence(f.Description)

			if len(f.Values) > 0 {
				value.Set(cmp.Or(value.Get(), anything))
				options := append([]fluidui.SelectOption{{Value: anything, Label: "Any"}}, words(f.Values...)...)
				inputs = append(inputs, input(name, hint, picked(options, "Any", value), nil))

				continue
			}

			example := "Any"
			if f.Moment {
				example = "2026-11-22T10:00:00Z"
			}

			inputs = append(inputs, input(name, hint, fluidui.Input().Placeholder(example).BindValue(value), nil))
		}

		apply := func(filters map[string]string) {
			r.asked.Update(func(asked asking) asking {
				asked.filters = filters

				return asked.anew()
			})
			shut()
		}

		return append(inputs, foot(
			button("Clear", noIcon, fluidui.Outline, func() { apply(nil) }),
			button("Filter", lucide.Funnel, fluidui.Default, func() {
				filters := map[string]string{}

				for name, value := range said {
					if text := trimmed(value.Get()); len(text) > 0 && text != anything {
						filters[name] = text
					}
				}

				apply(filters)
			}),
		))
	})
}

// table is how a listing is shown: its first column what a row is called,
// the others beside it, or under it in a window too narrow for them.
func (r *resourceView) table(listing string, columns []string) table[desktop.Row] {
	everyone := listing != audienceMine

	cell := func(row desktop.Row, at int) string {
		if at >= len(row.Cells) {
			return ""
		}

		return row.Cells[at]
	}

	t := table[desktop.Row]{
		key:     func(row desktop.Row) string { return firstOf(strings.Join(row.Key, "/"), strings.Join(row.Cells, "/")) },
		title:   func(row desktop.Row) string { return cell(row, 0) },
		actions: func(row desktop.Row) []action { return r.actions(everyone, row) },
		brief:   func(row desktop.Row) string { return joined(row.Cells[min(1, len(row.Cells)):]...) },
	}

	if len(columns) > 0 {
		t.heading = columns[0]
	}

	for at, title := range columns {
		if at > 0 {
			t.fields = append(t.fields, field[desktop.Row]{title: title, text: func(row desktop.Row) string { return cell(row, at) }})
		}
	}

	return t
}

// actions are what there is to do with a row: where its links lead, what
// it can be asked, and deleting it.
func (r *resourceView) actions(everyone bool, row desktop.Row) []action {
	audience, may := audienceMine, r.d.Mine
	if everyone {
		audience, may = audienceEveryone, r.d.Everyone
	}

	var all []action

	for _, l := range r.d.Links {
		to := row.Links[l.Name]
		if len(to) == 0 || !slices.Contains(l.Audiences, audience) {
			continue
		}

		icon, known := linkIcons[l.Kind]
		if !known {
			icon = lucide.Eye
		}

		all = append(all, action{title: l.Name, icon: icon, do: func() {
			if len(l.Resource) > 0 {
				r.s.open(view{page: pageResource, name: l.Resource, audience: audienceEveryone, filters: narrowing(to)})

				return
			}

			r.s.browse(to)
		}})
	}

	if len(row.Key) == 0 {
		return all
	}

	for _, a := range actionsOf(r.d, everyone, true) {
		if slices.Contains(row.Actions, a.Name) {
			all = append(all, action{title: a.Title, icon: lucide.Play, do: func() { r.do(a, row.Key) }})
		}
	}

	if may.Delete && !row.Protected {
		all = append(all, action{title: "Delete", icon: lucide.Trash, severe: true, do: func() {
			r.s.remove(deletion{
				kind: strings.ReplaceAll(r.d.Name, "-", " "), name: rowName(row), then: r.read.reload,
				do: func(ctx context.Context, _, _ bool) error {
					return r.s.resources.Delete(ctx, r.d.Name, everyone, row.Key)
				},
			})
		}})
	}

	return all
}

// do asks an action of the resource, of the row of key when it has one,
// once it is confirmed when it has to be.
func (r *resourceView) do(a desktop.ResourceAction, key []string) {
	everyone := r.asked.Get().listing != audienceMine
	work := func(ctx context.Context) error {
		_, err := r.s.resources.Action(ctx, r.d.Name, a.Name, everyone, key)

		return err
	}
	done := func() {
		r.s.told(a.Title + ": done")
		r.read.reload()
	}

	if len(a.Confirm) == 0 {
		r.s.act(a.Title, work, done)

		return
	}

	r.s.ask(question{title: a.Title, text: a.Confirm, yes: a.Title, do: work, then: done})
}

// turning goes through the pages of a listing, by their numbers, or to what
// is newer and older.
func (r *resourceView) turning(s scope, read fluidui.Ref[answered]) fluidui.Element {
	if !r.d.Cursor {
		page := fluidui.NewProperty(r.asked.Get().page)
		s.ends(page.Watch(func(page int) {
			r.asked.Update(func(asked asking) asking {
				asked.page = page

				return asked
			})
		}))
		s.ends(r.asked.Watch(func(asked asking) { page.Set(asked.page) }))

		return pager(s, fluidui.Computed(read, func(a answered) int { return int(a.TotalPages) }), page)
	}

	newer := func() {
		r.asked.Update(func(asked asking) asking {
			asked.cursors = asked.cursors[:max(0, len(asked.cursors)-1)]

			return asked
		})
	}
	older := func() {
		next := read.Get().Next
		r.asked.Update(func(asked asking) asking {
			asked.cursors = append(slices.Clone(asked.cursors), next)

			return asked
		})
	}

	first := fluidui.Computed(read, func(a answered) bool { return len(a.asked.cursors) == 0 })
	last := fluidui.Computed(read, func(a answered) bool { return len(a.Next) == 0 })
	not := func(is bool) bool { return !is }

	return fluidui.FlexRow(
		button("Newer", lucide.ChevronLeft, fluidui.Outline, newer).BindEnabled(fluidui.Computed(first, not)),
		button("Older", lucide.ChevronRight, fluidui.Outline, older).BindEnabled(fluidui.Computed(last, not)),
	).Gap(8).Justify(fluidui.JustifyCenter).Fluid().NoShrink().Padding(0, 0, 14, 0).
		BindVisible(fluidui.Computed2(first, last, func(first, last bool) bool { return !first || !last }))
}
