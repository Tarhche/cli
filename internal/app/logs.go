package app

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"

	"github.com/Tarhche/cli/internal/desktop"
	"github.com/Tarhche/cli/internal/workload"
)

const (
	// followPoll is how often what was written since is read, while a log is
	// followed.
	followPoll = 2 * time.Second

	// mostFollowed is how many lines a log that is followed may come to:
	// past this it is shown from its last page again, as nobody reads the
	// first of them while they watch the last.
	mostFollowed = 1000

	// blockLines is how many lines are shown as one text at most.
	blockLines = 50

	// atEnd is how close to an end of the log counts as being at it.
	atEnd = 24
)

// logBlock is a stretch of a log's lines, shown as one text. Blocks are in
// the order of their places.
type logBlock struct {
	place int
	lines []workload.LogLine
}

// log is what was read of a log, one stretch of it: its blocks, the oldest
// lines first, and where the page before them is.
type log struct {
	ready  bool
	blocks []logBlock
	older  string
}

// lines is how many lines were read.
func (l log) lines() int {
	count := 0
	for _, block := range l.blocks {
		count += len(block.lines)
	}

	return count
}

// last is the last line read, if any was.
func (l log) last() (workload.LogLine, bool) {
	if len(l.blocks) == 0 {
		return workload.LogLine{}, false
	}

	lines := l.blocks[len(l.blocks)-1].lines

	return lines[len(lines)-1], true
}

// logOf is a log of which a page was read, its last.
func logOf(page workload.Logs) log {
	return log{ready: true, older: page.Next}.with(page.Items)
}

// with is the log once more was written at its end.
func (l log) with(lines []workload.LogLine) log {
	blocks := append([]logBlock(nil), l.blocks...)

	for len(lines) > 0 {
		if len(blocks) == 0 || len(blocks[len(blocks)-1].lines) >= blockLines {
			place := 0
			if len(blocks) > 0 {
				place = blocks[len(blocks)-1].place + 1
			}

			blocks = append(blocks, logBlock{place: place})
		}

		last := &blocks[len(blocks)-1]
		room := min(len(lines), blockLines-len(last.lines))
		last.lines = append(append([]workload.LogLine(nil), last.lines...), lines[:room]...)
		lines = lines[room:]
	}

	l.blocks = blocks

	return l
}

// before is the log with the page before it.
func (l log) before(page workload.Logs) log {
	l.older = page.Next

	if len(page.Items) == 0 {
		return l
	}

	place := 0
	if len(l.blocks) > 0 {
		place = l.blocks[0].place - 1
	}

	l.blocks = append([]logBlock{{place: place, lines: page.Items}}, l.blocks...)

	return l
}

// written is the log once it was read again from its last line on, which is
// answered again: what comes after that is added. When it is not answered,
// more was written since than a page carries, and the log is shown from
// that page on, as what is before it is read when it is asked for.
func (l log) written(read workload.Logs) log {
	last, some := l.last()
	known := -1

	for i, line := range read.Items {
		if some && line.At.Equal(last.At) && line.Seq == last.Seq {
			known = i
		}
	}

	if known < 0 && len(read.Next) > 0 {
		return logOf(read)
	}

	return l.with(read.Items[known+1:])
}

// logLine is a line of a log, as it is shown: when, from where, and what.
func logLine(line workload.LogLine) string {
	said := line.At.Local().Format(time.TimeOnly)
	if from := firstOf(line.Source, line.Stream); len(from) > 0 {
		said += " [" + from + "]"
	}

	return said + " " + line.Line
}

// text are the lines of a block, as they are shown.
func (b logBlock) text() string {
	said := make([]string, len(b.lines))
	for i, line := range b.lines {
		said[i] = logLine(line)
	}

	return strings.Join(said, "\n")
}

// logbook reads a log a page at a time, one read after another, each from
// where the one before left it.
type logbook struct {
	s    scope
	load func(context.Context, workload.LogsQuery) (workload.Logs, error)

	log       *fluidui.Property[log]
	failure   *fluidui.Property[string]
	following *fluidui.Property[bool]
	reading   *fluidui.Property[bool]
	active    fluidui.Ref[bool]

	// older asks for the page before, and on for what was written since.
	older chan struct{}
	on    chan struct{}
}

// run reads until the scope ends: the last page, and then whatever is asked
// for, and what was written since every so often while it is followed.
func (b *logbook) run() {
	for {
		if b.active.Get() {
			b.readOn(mostFollowed)
		}

		for waits := true; waits; {
			var due <-chan time.Time
			if b.following.Get() {
				due = time.After(followPoll)
			}

			select {
			case <-b.s.ctx.Done():
				return
			case <-b.older:
				b.readOlder()
			case <-b.on:
				b.readOn(math.MaxInt)
			case <-due:
				waits = false
			}
		}
	}
}

// readOn reads what was written since the last line read, or the last page
// when there is none, or more than most lines are shown.
func (b *logbook) readOn(most int) {
	was := b.log.Get()
	last, read := was.last()

	if !read || was.lines() > most {
		if page, done := b.take(workload.LogsQuery{}); done {
			b.log.Set(logOf(page))
		}

		return
	}

	if page, done := b.take(workload.LogsQuery{From: last.At}); done {
		b.log.Set(was.written(page))
	}
}

// readOlder reads the page before the lines read.
func (b *logbook) readOlder() {
	was := b.log.Get()
	if len(was.older) == 0 {
		return
	}

	b.reading.Set(true)
	defer b.reading.Set(false)

	if page, done := b.take(workload.LogsQuery{Before: was.older}); done {
		b.log.Set(was.before(page))
	}
}

// take reads a page, saying why when it could not.
func (b *logbook) take(query workload.LogsQuery) (workload.Logs, bool) {
	page, err := b.load(b.s.ctx, query)
	if b.s.ctx.Err() != nil {
		return workload.Logs{}, false
	}

	if err != nil {
		failure := desktop.FailureOf(err)
		if !b.s.session.over(failure) {
			b.failure.Set(failure.Message)
		}

		return workload.Logs{}, false
	}

	b.failure.Set("")

	return page, true
}

// ask asks for a read, which is not asked for twice before it is made.
func asked(ask chan struct{}) {
	select {
	case ask <- struct{}{}:
	default:
	}
}

// logsPanel is what a VM or a container wrote: its last lines, followed or
// not, and the ones before them a page at a time, as the top of them is
// scrolled to. Scrolling up to read something stops following it, and
// scrolling back down to the end follows it again.
func logsPanel(s scope, active fluidui.Ref[bool], load func(context.Context, workload.LogsQuery) (workload.Logs, error)) fluidui.Element {
	book := &logbook{
		s: s, load: load, active: active,
		log: fluidui.NewProperty(log{}), failure: fluidui.NewProperty(""), following: fluidui.NewProperty(true), reading: fluidui.NewProperty(false),
		older: make(chan struct{}, 1), on: make(chan struct{}, 1),
	}

	for _, again := range []fluidui.Ref[bool]{active, book.following} {
		s.ends(again.Watch(func(again bool) {
			if again {
				asked(book.on)
			}
		}))
	}

	go book.run()

	return fluidui.NewFlex(gapped(filling(), 10),
		row(10,
			fluidui.Switch().BindChecked(book.following).AccessibleName("Follow"),
			body("Follow").Grow(1),
			iconButton(lucide.Copy, "Copy the lines read", func() { s.host.Copy(book.text()) }),
			iconButton(lucide.RefreshCw, "Read on", func() { asked(book.on) }),
		).Fluid().NoShrink(),
		failureLine("The log could not be read", book.failure),
		newLogView(s, book).element(),
		fluidui.FlexRow().Height(fluidui.Px(8)).NoShrink(),
	)
}

// text are all of the lines read.
func (b *logbook) text() string {
	blocks := b.log.Get().blocks
	said := make([]string, len(blocks))

	for i, block := range blocks {
		said[i] = block.text()
	}

	return strings.Join(said, "\n")
}

// logView shows what a logbook read, and keeps where one reads: at the end
// while the log is followed, and as far from it as it was when older lines
// come in before it.
type logView struct {
	s    scope
	book *logbook

	area  string
	lines string

	// texts are the blocks shown, by their places.
	texts map[int]*fluidui.Property[string]

	// fromEnd is how far from the log's end one reads.
	fromEnd float64
}

func newLogView(s scope, book *logbook) *logView {
	v := &logView{s: s, book: book, area: s.newID("log"), lines: s.newID("lines"), texts: map[int]*fluidui.Property[string]{}}
	s.ends(book.log.Watch(func(log) { s.post(v.update) }))
	s.ends(book.following.Watch(func(following bool) {
		if following {
			s.post(func() {
				v.fromEnd = 0
				v.settle(2)
			})
		}
	}))
	s.ends(book.active.Watch(func(active bool) {
		if active {
			s.post(func() { v.settle(3) })
		}
	}))

	return v
}

func (v *logView) element() fluidui.Element {
	older := fluidui.Computed2(v.book.log, v.book.reading, func(l log, reading bool) bool { return len(l.older) > 0 && !reading })
	said := fluidui.Computed2(v.book.log, v.book.failure, func(l log, failure string) string {
		switch {
		case l.ready && len(l.blocks) == 0:
			return "Nothing was written yet."
		case !l.ready && len(failure) == 0:
			return "Reading…"
		default:
			return ""
		}
	})

	return fluidui.NewScrollArea(fluidui.ScrollAreaProps{OnScroll: v.scrolled},
		fluidui.FlexColumn(
			fluidui.Button("Read older lines").Variant(fluidui.Ghost).OnClick(func() { asked(v.book.older) }).Order(math.MinInt32+1).BindVisible(older),
			row(8, fluidui.NewSpinner().Size(16, 16), quiet("Reading older lines…")).Justify(fluidui.JustifyCenter).Fluid().Order(math.MinInt32).BindVisible(v.book.reading),
			quiet("").BindText(said).BindVisible(fluidui.Computed(said, func(said string) bool { return len(said) > 0 })),
		).ID(v.lines).Fluid().NoShrink().Padding(12),
	).ID(v.area).WithFlex(filling()).Radius(10).Background(fluidui.Solid(fluidui.ColorCard)).Border(1, fluidui.Solid(fluidui.ColorBorder))
}

// update shows what the book read.
func (v *logView) update() {
	blocks := v.book.log.Get().blocks
	shown := map[int]bool{}

	for _, block := range blocks {
		shown[block.place] = true

		if text, known := v.texts[block.place]; known {
			text.Set(drawn(block.text()))

			continue
		}

		text := fluidui.NewProperty(drawn(block.text()))
		v.texts[block.place] = text

		v.s.check("showing a log", v.s.ui.AddChildTree(v.lines, written("").ID(v.id(block.place)).Fluid().NoShrink().Order(block.place).BindText(text)))
	}

	for place := range v.texts {
		if !shown[place] {
			delete(v.texts, place)
			v.s.check("showing a log", v.s.ui.RemoveTree(v.id(place)))
		}
	}

	v.settle(2)
}

// id names the block at a place.
func (v *logView) id(place int) string {
	return v.lines + "-" + strings.ReplaceAll(numberText(place), "-", "before-")
}

// extent is how tall the lines are, and how much of them is seen.
func (v *logView) extent() (content, seen float64) {
	lines, _ := v.s.ui.Bounds(v.lines)
	area, _ := v.s.ui.Bounds(v.area)

	return lines.H, area.H
}

// settle goes back to where one reads, once the lines were laid out.
func (v *logView) settle(rounds int) {
	v.s.post(func() {
		content, seen := v.extent()
		if seen > 0 {
			_ = v.s.ui.ScrollTo(v.area, 0, max(0, content-seen-v.fromEnd))
		}

		if rounds > 1 {
			v.settle(rounds - 1)
		}
	})
}

// scrolled keeps where one reads, follows the log at its end and not
// elsewhere, and reads the page before once its top is reached.
func (v *logView) scrolled(at fluidui.ScrollOffset) {
	content, seen := v.extent()
	if seen == 0 {
		return
	}

	fromEnd := content - seen - at.Y
	if math.Abs(fromEnd-v.fromEnd) < 1 {
		return
	}

	v.fromEnd = fromEnd
	v.book.following.Set(fromEnd < atEnd)

	if at.Y < atEnd {
		asked(v.book.older)
	}
}
