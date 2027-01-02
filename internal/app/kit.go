package app

import (
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
)

// The sizes of text.
const (
	sizeSmall   = 12
	sizeBody    = 14
	sizeHeading = 16
	sizeTitle   = 22
)

// noIcon is the icon of what has none.
const noIcon lucide.Icon = 0

// gapped is style with gap between what it holds.
func gapped(style fluidui.FlexStyle, gap float64) fluidui.FlexStyle {
	style.Gap = gap

	return style
}

// row are parts beside each other, in the middle of its height.
func row(gap float64, parts ...fluidui.Element) fluidui.Element {
	return fluidui.FlexRow(parts...).Gap(gap).Align(fluidui.AlignCenter)
}

// column are parts under each other, as wide as it is.
func column(gap float64, parts ...fluidui.Element) fluidui.Element {
	return fluidui.FlexColumn(parts...).Gap(gap).Fluid().MinWidth(fluidui.Px(0))
}

// spacer takes what room a row has left.
func spacer() fluidui.Element {
	return fluidui.FlexRow().Grow(1)
}

// glyph is an icon of size pixels, in the theme's quieter colour.
func glyph(icon lucide.Icon, size float64) fluidui.Element {
	return fluidui.NewIcon(icon, fluidui.IconOptions{Color: fluidui.ColorMutedForeground, StrokeWidth: 1.75}).Size(size, size).NoShrink()
}

// warned is the icon of what is wrong, in the colour of how much it is. An
// icon is drawn in its tone as the theme's primary colour alone.
func warned(tone fluidui.Tone) fluidui.Element {
	return fluidui.NewIcon(lucide.TriangleAlert, fluidui.IconOptions{Color: fluidui.ColorPrimary}).Tone(tone).Size(16, 16).NoShrink()
}

// body is text as most of it is said, on as many lines as it takes.
func body(text string) fluidui.Element {
	return fluidui.Text(text).FontSize(sizeBody)
}

// quiet is text beside what matters.
func quiet(text string) fluidui.Element {
	return fluidui.Text(text).FontSize(sizeSmall).Muted()
}

// asWritten is what shows text somebody wrote, in whatever language: read from
// the right when it starts with a letter that is, so that its signs are on
// the side they belong on. It stays on the left, where everything here
// starts.
func asWritten(said fluidui.Element) fluidui.Element {
	if fromTheRight(said.Widget.Text) {
		said.Widget.Direction, said.Widget.TextAlign = fluidui.RightToLeft, fluidui.TextAlignEnd
	}

	return said
}

// heading is the title of a part of a page.
func heading(text string) fluidui.Element {
	return fluidui.Text(text).FontSize(sizeHeading).Weight(600)
}

// button is something to press, with an icon when it has one.
func button(text string, icon lucide.Icon, variant fluidui.Variant, press func()) fluidui.Element {
	return fluidui.NewButton(text, fluidui.ButtonProps{Variant: variant, Icons: fluidui.IconSlots{Leading: icon}, OnClick: press}).NoShrink()
}

// iconButton is a button that only shows an icon, which name says.
func iconButton(icon lucide.Icon, name string, press func()) fluidui.Element {
	return fluidui.NewButton("", fluidui.ButtonProps{Variant: fluidui.Ghost, IconOnly: true, Icons: fluidui.IconSlots{Leading: icon}, OnClick: press}).
		AccessibleName(name).WithTooltip(name).NoShrink()
}

// stateTag is the state something is in, in its colour, and why for whoever
// points at it.
func stateTag(state, reason string) fluidui.Element {
	if len(state) == 0 {
		state = "unknown"
	}

	said := tag(state, toneOf(state))
	if len(reason) > 0 {
		said.Widget.Accessibility.Description = reason

		return said.WithTooltip(reason)
	}

	return said
}

// tag is a word said of something, to whoever listens to the screen too.
func tag(text string, tone fluidui.Tone) fluidui.Element {
	said := fluidui.NewBadge(text, fluidui.Secondary).Tone(tone).NoShrink()
	said.Widget.Accessibility = &fluidui.AccessibilityOptions{Role: fluidui.AccessibilityText}

	return said
}

// notice is something to know before going on, said to whoever listens to
// the screen too.
func notice(icon, title, description string, tone fluidui.Tone) fluidui.Element {
	said := fluidui.NewAlert(title, fluidui.AlertProps{Icon: icon, Description: description}).Tone(tone).Fluid()
	said.Widget.Accessibility = &fluidui.AccessibilityOptions{Description: description}

	return said
}

// card is a part of a page on its own ground, under a title when it has
// one.
func card(title string, parts ...fluidui.Element) fluidui.Element {
	if len(title) > 0 {
		parts = append([]fluidui.Element{heading(title)}, parts...)
	}

	return column(12, parts...).NoShrink().Padding(16).Radius(12).
		Background(fluidui.Solid(fluidui.ColorCard)).Border(1, fluidui.Solid(fluidui.ColorBorder))
}

// waiting says that something is on its way.
func waiting(what string) fluidui.Element {
	parts := []fluidui.Element{fluidui.NewSpinner().Size(22, 22)}
	if len(what) > 0 {
		parts = append(parts, quiet(what))
	}

	return fluidui.NewFlex(gapped(filling(), 10), parts...).Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).Padding(32)
}

// nothing says that there is nothing to show, and what to do about it.
func nothing(icon lucide.Icon, title, description string, actions ...fluidui.Element) fluidui.Element {
	parts := []fluidui.Element{
		fluidui.FlexRow(glyph(icon, 26)).Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).Size(56, 56).NoShrink().
			Radius(16).Background(fluidui.Solid(fluidui.ColorMuted)),
		heading(title).TextAlign(fluidui.TextAlignCenter),
	}

	if len(description) > 0 {
		parts = append(parts, body(description).Muted().TextAlign(fluidui.TextAlignCenter).MaxWidth(fluidui.Px(420)))
	}

	if len(actions) > 0 {
		parts = append(parts, row(8, actions...))
	}

	return fluidui.NewFlex(gapped(filling(), 12), parts...).Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).Padding(24)
}

// trouble says what could not be had and why, and tries again.
func trouble(title, why string, denied bool, again func()) fluidui.Element {
	icon := lucide.TriangleAlert
	if denied {
		icon = lucide.Lock
	}

	return nothing(icon, title, sentence(why), button("Try again", lucide.RefreshCw, fluidui.Outline, again))
}

// failureLine says, for as long as there is one, a failure beside what it
// is of.
func failureLine(title string, failure fluidui.Ref[string]) fluidui.Element {
	said := fluidui.Computed(failure, func(why string) string {
		if len(why) == 0 {
			return ""
		}

		return joinedSentence(title, why)
	})

	return row(8,
		warned(fluidui.ToneDestructive),
		body("").Tone(fluidui.ToneDestructive).Grow(1).MinWidth(fluidui.Px(0)).BindText(said),
	).Fluid().NoShrink().BindVisible(fluidui.Computed(failure, func(why string) bool { return len(why) > 0 }))
}

// joinedSentence is a title and why it is said, as one line.
func joinedSentence(title, why string) string {
	if len(title) == 0 {
		return sentence(why)
	}

	return title + ": " + why
}

// sentence is text as a sentence starts.
func sentence(text string) string {
	if len(text) == 0 {
		return ""
	}

	return strings.ToUpper(text[:1]) + text[1:]
}

// fact is something known of a record, and where it leads, if anywhere.
type fact struct {
	name  string
	value string
	open  func()
}

// link is words that lead somewhere.
func link(text string, press func()) fluidui.Element {
	return fluidui.FlexRow(fluidui.Button(text).Variant(fluidui.Link).OnClick(press).Padding(0).Height(fluidui.Px(20))).Fluid().NoShrink()
}

// progress is how far something came, of 100.
func progress(percent float64) fluidui.Element {
	return fluidui.NewProgress(percent / 100).Fluid()
}

// facts are what is known, each under its name, as many beside each other
// as fit: what says nothing is left out.
func facts(known ...fact) fluidui.Element {
	var parts []fluidui.Element

	for _, f := range known {
		if len(f.value) == 0 {
			continue
		}

		said := body(f.value).Fluid()
		if f.open != nil {
			said = link(f.value, f.open)
		}

		parts = append(parts, fluidui.FlexColumn(quiet(f.name), said).Gap(3).Basis(fluidui.Px(220)).Grow(1).MinWidth(fluidui.Px(0)))
	}

	return fluidui.FlexRow(parts...).Wrap().GapXY(14, 24).Fluid()
}

// folded is a text shown when it is asked for, as it was written.
func folded(s scope, title string, text fluidui.Ref[string]) fluidui.Element {
	open := fluidui.NewProperty(false)
	label := fluidui.Computed(open, func(open bool) string {
		if open {
			return "Hide"
		}

		return "Show"
	})

	return card("",
		row(8, heading(title).Grow(1),
			iconButton(lucide.Copy, "Copy it", func() { s.host.Copy(text.Get()) }),
			fluidui.Button("Show").Variant(fluidui.Ghost).BindText(label).OnClick(func() { open.Set(!open.Get()) }),
		).Fluid(),
		written("").Fluid().BindText(text).BindVisible(open),
	)
}

// written is a text in a face whose letters are all as wide.
func written(text string) fluidui.Element {
	return fluidui.Text(text).FontSize(sizeSmall).WithFontFamily(fluidui.MonospaceFont)
}

// barRoom is how far beside a page that scrolls its bar is, in the page's
// own margin.
const barRoom = 12

// scrolling is a page taller than its window.
func scrolling(parts ...fluidui.Element) fluidui.Element {
	style := filling()
	style.Width = fluidui.Length{}
	style.Margin = fluidui.Edges{Right: -barRoom}

	return fluidui.ScrollArea(
		column(16, parts...).Padding(0, barRoom, 24, 0).NoShrink(),
	).WithFlex(style)
}
