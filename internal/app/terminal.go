package app

import (
	"context"
	"errors"
	"io"
	"strconv"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"

	"github.com/Tarhche/cli/internal/desktop"
)

const (
	terminalFont       = 13
	terminalScrollback = 5000

	// terminalRoom is what is around a terminal's cells.
	terminalRoom = 8

	// readRoom is how much of what a terminal says is read at once.
	readRoom = 32 << 10
)

// terminalPanel is a terminal in a workload: a VM's shell, or a shell in a
// container. It is closed once it is no longer kept.
func terminalPanel(s scope, active fluidui.Ref[bool], target desktop.Target) fluidui.Element {
	tries := fluidui.NewProperty(0)

	return fillingSlot[int](s, tries, func(s scope, _ int) fluidui.Element {
		return newTerminalView(s, active, target, func() { tries.Update(func(n int) int { return n + 1 }) }).element()
	})
}

// terminalView is one session of a terminal, drawn as what it says arrives.
type terminalView struct {
	s      scope
	target desktop.Target
	again  func()

	said   *fluidui.Property[string]
	ended  *fluidui.Property[bool]
	active fluidui.Ref[bool]

	screen *fluidui.Terminal
	box    string

	// size is how many cells there is room for, none until that is known.
	size desktop.TerminalSize

	// typed is what is typed into it, in order, and sizes what it is resized
	// to.
	typed *chunks
	sizes chan desktop.TerminalSize

	// line is what is being typed on a phone, field what in, and lines how
	// many were sent.
	line  *fluidui.Property[string]
	field string
	lines *fluidui.Property[int]
}

func newTerminalView(s scope, active fluidui.Ref[bool], target desktop.Target, again func()) *terminalView {
	return &terminalView{
		s: s, target: target, again: again, active: active,
		said: fluidui.NewProperty("Connecting…"), ended: fluidui.NewProperty(false),
		box: s.newID("terminal"), typed: newChunks(), sizes: make(chan desktop.TerminalSize, 1),
		line: fluidui.NewProperty(""), lines: fluidui.NewProperty(0),
	}
}

func (v *terminalView) element() fluidui.Element {
	screen := fluidui.NewTerminal(fluidui.TerminalOptions{
		FontSize: terminalFont, Scrollback: terminalScrollback,
		OnInput:    v.typed.push,
		OnResponse: v.typed.push,
		OnLink:     v.s.browse,
	}).Into(&v.screen)

	return fluidui.NewFlex(gapped(filling(), 8),
		row(8,
			quiet("").Grow(1).MinWidth(fluidui.Px(0)).BindText(v.said),
			button("Reconnect", lucide.Plug, fluidui.Outline, v.again).BindVisible(v.ended),
		).Fluid().NoShrink().MinHeight(fluidui.Px(32)),
		fluidui.NewFlex(filling(), screen.WithFlex(filling())).ID(v.box).Padding(1).Radius(10).Border(1, fluidui.Solid(fluidui.ColorBorder)).
			WithBeforeLayout(func(*fluidui.UI, *fluidui.Widget) { v.fit() }),
		v.foot(),
	)
}

// foot is what is under the terminal: a little room, or on a phone what it is
// typed into with.
func (v *terminalView) foot() fluidui.Element {
	if !v.s.host.Handheld() {
		return fluidui.FlexRow().Height(fluidui.Px(12)).NoShrink()
	}

	send := func() { v.press("\r") }

	keys := make([]fluidui.Element, len(missingKeys))
	for i, key := range missingKeys {
		keys[i] = fluidui.NewButton(key.text, fluidui.ButtonProps{Variant: fluidui.Outline, OnClick: func() { v.press(key.sends) }}).
			AccessibleName(key.name).Grow(1).MinWidth(fluidui.Px(0))
	}

	return column(8,
		row(6, keys...).Fluid().NoShrink(),
		row(8,
			fillingSlot[int](v.s, v.lines, func(scope, int) fluidui.Element {
				v.field = v.s.newID("line")

				return fluidui.Input().Placeholder("Type a command").ID(v.field).AccessibleName("What to type").BindValue(v.line).
					OnCommit(func(string) { send() }).Fluid()
			}),
			iconButton(lucide.CornerDownLeft, "Enter", send),
		).Fluid().NoShrink(),
	).Fluid().NoShrink().Padding(0, 0, 12, 0)
}

// press types what was written into the terminal, and a key after it. The
// next line is written in a field of its own: into the same one, a phone's
// keyboard would write again the word it was still completing.
func (v *terminalView) press(key string) {
	v.typed.push(v.line.Get() + key)
	v.line.Set("")
	v.lines.Update(func(n int) int { return n + 1 })

	v.s.post(func() { _ = v.s.ui.Focus(v.field) })
}

// fit gives the terminal as many cells as there is room for, and opens it
// once that is known.
func (v *terminalView) fit() {
	room, known := v.s.ui.Bounds(v.box)
	if !known || !v.active.Get() || room.W < 80 || room.H < 60 {
		return
	}

	line := 1.55 * terminalFont
	size := desktop.TerminalSize{
		Cols: uint16((room.W - 2*terminalRoom) / fluidui.TerminalCellWidth(terminalFont)),
		Rows: uint16((room.H - 2*terminalRoom) / (float64(int(line)) + 1)),
	}

	if size == v.size {
		return
	}

	first := v.size == desktop.TerminalSize{}
	v.size = size

	v.s.post(func() {
		v.s.check("resizing the terminal", v.screen.Resize(int(size.Cols), int(size.Rows)))

		if first {
			go v.run(size)

			return
		}

		select {
		case <-v.sizes:
		default:
		}

		v.sizes <- size
	})
}

// run opens the terminal and carries what is said both ways until it ends.
func (v *terminalView) run(size desktop.TerminalSize) {
	session, err := v.s.terminals.Open(v.s.ctx, desktop.TerminalRequest{Target: v.target, Size: size})
	if err != nil {
		v.end("The terminal could not be opened: ", err)

		return
	}

	v.said.Set("Connected.")
	v.s.post(func() {
		if v.active.Get() && !v.s.host.Handheld() {
			_ = v.s.ui.Focus(v.screen.Root().ID)
		}
	})

	// It is closed once it ended, or once it is no longer kept, which ends it.
	ctx, cancel := context.WithCancel(v.s.ctx)
	context.AfterFunc(ctx, func() { _ = session.Close() })

	defer cancel()

	go v.write(ctx, session)

	room := make([]byte, readRoom)

	for {
		n, err := session.Read(room)
		if n > 0 {
			said := append([]byte(nil), room[:n]...)
			v.s.post(func() { _, _ = v.screen.Write(said) })
		}

		if err != nil {
			v.end("", err)

			return
		}
	}
}

// write types what is typed into the terminal, in order, and resizes it.
func (v *terminalView) write(ctx context.Context, session desktop.Terminal) {
	for {
		select {
		case <-ctx.Done():
			return
		case size := <-v.sizes:
			_ = session.Resize(size)
		case <-v.typed.ready:
			if _, err := session.Write(v.typed.take()); err != nil {
				return
			}
		}
	}
}

// end says how the terminal ended, or why it could not be opened.
func (v *terminalView) end(title string, err error) {
	if v.s.ctx.Err() != nil {
		return
	}

	if len(title) > 0 {
		failure := desktop.FailureOf(err)
		if v.s.session.over(failure) {
			return
		}

		v.said.Set(title + sentence(failure.Message))
	} else {
		v.said.Set("The terminal " + endText(err) + ".")
	}

	v.ended.Set(true)
}

// endText is how a terminal ended, as it is said at its end.
func endText(err error) string {
	if errors.Is(err, io.EOF) {
		return "ended"
	}

	end := desktop.EndOf(err)

	switch {
	case len(end.Reason) > 0 && end.Code > 0:
		return "exited with " + strconv.Itoa(end.Code) + ": " + end.Reason
	case len(end.Reason) > 0:
		return "ended: " + end.Reason
	case end.Code == 0:
		return "ended"
	default:
		return "exited with " + strconv.Itoa(end.Code)
	}
}

// missingKey is a key that a phone's keyboard has not, and what a terminal is
// sent for it.
type missingKey struct {
	text  string
	name  string
	sends string
}

var missingKeys = []missingKey{
	{text: "Esc", name: "Escape", sends: "\x1b"},
	{text: "Tab", name: "Tab", sends: "\t"},
	{text: "^C", name: "Control C", sends: "\x03"},
	{text: "^D", name: "Control D", sends: "\x04"},
	{text: "↑", name: "Up", sends: "\x1b[A"},
	{text: "↓", name: "Down", sends: "\x1b[B"},
}

// chunks is what waits to be written somewhere, in order.
type chunks struct {
	ready chan struct{}

	lock sync.Mutex
	kept []byte
}

func newChunks() *chunks {
	return &chunks{ready: make(chan struct{}, 1)}
}

// push adds to what waits.
func (c *chunks) push(said string) {
	c.lock.Lock()
	c.kept = append(c.kept, said...)
	c.lock.Unlock()

	asked(c.ready)
}

// take is everything that waited.
func (c *chunks) take() []byte {
	c.lock.Lock()
	defer c.lock.Unlock()

	kept := c.kept
	c.kept = nil

	return kept
}
