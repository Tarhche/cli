package app

import (
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
)

// field is a column of a table, which a window too narrow for it leaves
// out.
type field[T any] struct {
	title string

	// width is how wide it is; zero shares what is left with the title, as
	// share says of it, once when it says nothing.
	width float64
	share float64

	text func(T) string
}

// table is how records are listed: a row each, with what it is called, what
// is said of it, the state it is in and what there is to do with it, and a
// column for each field while the window is wide enough.
type table[T any] struct {
	key   func(T) string
	icon  func(T) lucide.Icon
	title func(T) string

	// detail is said under its title, and brief instead of it in a window
	// too narrow for the columns.
	detail func(T) string
	brief  func(T) string

	// marks are words said of it beside its title.
	marks func(T) []string

	// heading names the column its title is in.
	heading string
	fields  []field[T]

	// state is the state it is in, and why, when it has one.
	state func(T) (string, string)

	actions func(T) []action

	// open is what shows it on a page of its own, nothing for one that has
	// none or that the session may not read.
	open func(T) func()
}

// The widths of what every row has.
const (
	stateWidth = 96
	menuWidth  = 32
	iconWidth  = 34

	// columnGap is between the columns.
	columnGap = 12

	// besidePage is what is beside a table that shows its columns: the
	// navigation, and the edges of the page and of a row.
	besidePage = navigationWidth + 2*28 + 2*10

	// titleLeast and shareLeast are how wide the title, and a column that
	// shares what is left, have to be for the table to keep its columns.
	titleLeast = 170
	shareLeast = 100
)

// needs is how wide the window has to be for the table to show its columns.
func (t table[T]) needs() float64 {
	width := float64(besidePage + titleLeast)

	if t.icon != nil {
		width += iconWidth + columnGap
	}

	for _, f := range t.fields {
		width += columnGap + f.width
		if f.width == 0 {
			width += shareLeast * max(1, f.share)
		}
	}

	if t.state != nil {
		width += stateWidth + columnGap
	}

	if t.actions != nil {
		width += menuWidth + columnGap
	}

	return width
}

// roomy says whether the window is wide enough for the table's columns.
func (t table[T]) roomy(s scope) fluidui.Ref[bool] {
	needed := t.needs()

	return fluidui.Computed(s.width, func(width float64) bool { return width >= needed })
}

// element are rows as the table shows them, as tall as the room it has.
func (t table[T]) element(s scope, rows fluidui.Ref[[]T]) fluidui.Element {
	return fluidui.NewFlex(filling(), t.header(s), fluidui.NewSeparator().Fluid().NoShrink().BindVisible(t.roomy(s)), t.list(s, rows).WithFlex(filling()))
}

// hugging are rows as the table shows them, as tall as they are, for a page
// that scrolls.
func (t table[T]) hugging(s scope, rows fluidui.Ref[[]T]) fluidui.Element {
	return column(0, t.header(s), fluidui.NewSeparator().Fluid().NoShrink().BindVisible(t.roomy(s)), t.list(s, rows).Fluid().NoShrink()).NoShrink()
}

// list are the rows alone.
func (t table[T]) list(s scope, rows fluidui.Ref[[]T]) fluidui.Element {
	list := fluidui.List(rows, func(record T) fluidui.Element { return t.row(s, record) }).Key(t.key)

	if t.open != nil {
		list = list.OnRow(func(record T) error {
			if open := t.open(record); open != nil {
				s.post(open)
			}

			return nil
		})
	}

	return list.Element
}

// header names the columns, while there are any.
func (t table[T]) header(s scope) fluidui.Element {
	cells := []fluidui.Element{}
	if t.icon != nil {
		cells = append(cells, fluidui.FlexRow().Width(fluidui.Px(iconWidth)).NoShrink())
	}

	cells = append(cells, quiet(t.heading).Truncate().Grow(2).Basis(fluidui.Px(0)).MinWidth(fluidui.Px(0)))

	for _, f := range t.fields {
		cells = append(cells, f.sized(quiet(f.title).Truncate()))
	}

	if t.state != nil {
		cells = append(cells, quiet("State").Width(fluidui.Px(stateWidth)).NoShrink())
	}

	if t.actions != nil {
		cells = append(cells, fluidui.FlexRow().Width(fluidui.Px(menuWidth)).NoShrink())
	}

	return row(columnGap, cells...).Fluid().NoShrink().Padding(0, 10, 6, 10).BindVisible(t.roomy(s))
}

// row is one record.
func (t table[T]) row(s scope, record T) fluidui.Element {
	cells := []fluidui.Element{}

	if t.icon != nil {
		cells = append(cells, fluidui.FlexRow(glyph(t.icon(record), 18)).Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).
			Size(iconWidth, iconWidth).NoShrink().Radius(9).Background(fluidui.Solid(fluidui.ColorMuted)))
	}

	named := []fluidui.Element{asWritten(body(t.title(record))).Weight(500).Truncate().MinWidth(fluidui.Px(0))}
	if t.marks != nil {
		for _, mark := range t.marks(record) {
			named = append(named, tag(mark, fluidui.ToneMuted))
		}
	}

	said := []fluidui.Element{row(8, named...).Fluid()}
	roomy := t.roomy(s)
	narrow := fluidui.Computed(roomy, func(roomy bool) bool { return !roomy })

	if t.detail != nil {
		said = append(said, quiet(t.detail(record)).Truncate().Fluid().BindVisible(roomy))
	}

	if t.brief != nil {
		said = append(said, quiet(t.brief(record)).Truncate().Fluid().BindVisible(narrow))
	}

	cells = append(cells, fluidui.FlexColumn(said...).Gap(1).Grow(2).Basis(fluidui.Px(0)).MinWidth(fluidui.Px(0)))

	for _, f := range t.fields {
		cells = append(cells, f.sized(asWritten(body(f.text(record))).FontSize(13).Muted().Truncate()).BindVisible(roomy))
	}

	if t.state != nil {
		state, reason := t.state(record)
		cells = append(cells, fluidui.FlexRow(stateTag(state, reason)).Width(fluidui.Px(stateWidth)).NoShrink())
	}

	if t.actions != nil {
		cells = append(cells, menu("What to do with "+t.title(record), t.actions(record)))
	}

	return row(columnGap, cells...).Fluid().MinHeight(fluidui.Px(48))
}

// sized is a cell of the field's column.
func (f field[T]) sized(cell fluidui.Element) fluidui.Element {
	if f.width > 0 {
		return cell.Width(fluidui.Px(f.width)).NoShrink()
	}

	return cell.Grow(max(1, f.share)).Basis(fluidui.Px(0)).MinWidth(fluidui.Px(0))
}

// pager goes through the pages of a listing that has more than one.
func pager(s scope, pages fluidui.Ref[int], page *fluidui.Property[int]) fluidui.Element {
	type shown struct{ page, pages int }

	return slot(s, fluidui.Computed2(pages, page, func(pages, page int) shown { return shown{page: page, pages: pages} }), func(_ scope, at shown) fluidui.Element {
		if at.pages <= 1 {
			return fluidui.FlexRow()
		}

		return fluidui.FlexRow(
			fluidui.NewPagination(fluidui.PaginationProps{Page: at.page, Pages: at.pages, OnChange: page.Set}),
		).Justify(fluidui.JustifyCenter).Fluid().NoShrink().Padding(0, 0, 14, 0)
	})
}
