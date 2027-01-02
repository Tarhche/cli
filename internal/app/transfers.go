package app

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"

	"github.com/Tarhche/cli/internal/desktop"
)

const (
	// atOnce is how many transfers run beside each other; others wait.
	atOnce = 3

	// progressPause is how often at most how far a transfer came is shown.
	progressPause = 100 * time.Millisecond

	// lingering is how long a transfer that is done is still shown.
	lingering = 4 * time.Second
)

// carried is something on its way between this device and the estate.
type carried struct {
	id   string
	name string

	// what is where it goes: "to web:/tmp".
	what string

	// upload is the file of this device it is, when it goes to the library,
	// which shows it itself.
	upload string

	// total is how many bytes there are, 0 while that is not known.
	done, total int64

	waiting  bool
	finished bool

	// failure is why it could not be done.
	failure string
}

// ended reports whether nothing more happens to it.
func (c carried) ended() bool {
	return c.finished || len(c.failure) > 0
}

// transfers is everything on its way, and what it takes to call it off.
type transfers struct {
	*app

	list *fluidui.Property[[]carried]
	room chan struct{}

	lock    sync.Mutex
	callOff map[string]context.CancelFunc
}

func newTransfers(a *app) *transfers {
	return &transfers{app: a, list: fluidui.NewProperty([]carried(nil)), room: make(chan struct{}, atOnce), callOff: map[string]context.CancelFunc{}}
}

// begin carries something named name where what says, as work does, which
// tells how much of it went by; then follows once it is there. It goes on
// whatever page is shown, until it is called off.
func (t *transfers) begin(name, what string, work func(ctx context.Context, progress func(done, total int64)) error, then func()) {
	t.start(carried{name: name, what: what}, work, then)
}

// start is begin, of what c says it is.
func (t *transfers) start(c carried, work func(ctx context.Context, progress func(done, total int64)) error, then func()) {
	run := t.add(c, work)

	go func() {
		if run() == nil {
			then()
		}
	}()
}

// wait is start for whoever has nothing to do until it is there, and is
// told why it is not.
func (t *transfers) wait(c carried, work func(ctx context.Context, progress func(done, total int64)) error) error {
	return t.add(c, work)()
}

// add shows a transfer, and answers what carries it.
func (t *transfers) add(c carried, work func(ctx context.Context, progress func(done, total int64)) error) func() error {
	ctx, cancel := context.WithCancel(t.ctx)
	id := t.newID("transfer")
	c.id, c.waiting = id, true

	t.lock.Lock()
	t.callOff[id] = cancel
	t.lock.Unlock()

	t.list.Update(func(all []carried) []carried {
		return append(all, c)
	})

	return func() error {
		defer cancel()

		err := t.carry(ctx, id, work)

		switch {
		case err == nil:
			t.change(id, func(c *carried) { c.waiting, c.finished = false, true })
			time.AfterFunc(lingering, func() { t.forget(id) })
		case errors.Is(err, context.Canceled):
			t.forget(id)
		default:
			failure := desktop.FailureOf(err)
			t.session.over(failure)
			t.change(id, func(c *carried) { c.waiting, c.failure = false, sentence(failure.Message) })
		}

		return err
	}
}

// carry does work once there is room for it.
func (t *transfers) carry(ctx context.Context, id string, work func(ctx context.Context, progress func(done, total int64)) error) error {
	select {
	case t.room <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}

	defer func() { <-t.room }()

	t.change(id, func(c *carried) { c.waiting = false })

	var told time.Time

	err := work(ctx, func(done, total int64) {
		if done != total && time.Since(told) < progressPause {
			return
		}

		told = time.Now()

		t.change(id, func(c *carried) {
			c.done = done
			if total > 0 {
				c.total = total
			}
		})
	})

	if ctx.Err() != nil {
		return ctx.Err()
	}

	return err
}

func (t *transfers) change(id string, change func(*carried)) {
	t.list.Update(func(all []carried) []carried {
		if at := slices.IndexFunc(all, func(c carried) bool { return c.id == id }); at >= 0 {
			change(&all[at])
		}

		return all
	})
}

// drop calls a transfer off, or no longer shows one that ended.
func (t *transfers) drop(id string) {
	t.lock.Lock()
	cancel := t.callOff[id]
	t.lock.Unlock()

	if cancel != nil {
		cancel()
	}

	t.forget(id)
}

func (t *transfers) forget(id string) {
	t.lock.Lock()
	delete(t.callOff, id)
	t.lock.Unlock()

	t.list.Update(func(all []carried) []carried {
		return slices.DeleteFunc(all, func(c carried) bool { return c.id == id })
	})
}

// strip shows what is on its way under the page, while something is.
func (t *transfers) strip(s scope) fluidui.Element {
	type shown struct {
		ids  []string
		more int
	}

	const most = 4

	which := fluidui.Computed2(t.list, t.places.at, func(all []carried, v view) shown {
		var at shown

		for _, c := range all {
			if len(c.upload) > 0 && len(c.failure) == 0 && v.page == pageFiles {
				continue
			}

			if len(at.ids) == most {
				at.more++

				continue
			}

			at.ids = append(at.ids, c.id)
		}

		return at
	})

	return slot(s, which, func(s scope, at shown) fluidui.Element {
		if len(at.ids) == 0 {
			return fluidui.FlexRow()
		}

		rows := make([]fluidui.Element, 0, len(at.ids)+1)
		for _, id := range at.ids {
			rows = append(rows, t.row(id))
		}

		if at.more > 0 {
			rows = append(rows, quiet("and "+counted(at.more, "more file")))
		}

		return column(8, rows...).NoShrink().Padding(12, 20).Background(fluidui.Solid(fluidui.ColorCard)).Border(1, fluidui.Solid(fluidui.ColorBorder))
	})
}

// one is the transfer of id, nothing once it is forgotten.
func (t *transfers) one(id string) fluidui.Ref[carried] {
	return fluidui.Computed(t.list, func(all []carried) carried {
		at := slices.IndexFunc(all, func(c carried) bool { return c.id == id })
		if at < 0 {
			return carried{}
		}

		return all[at]
	})
}

// row is one transfer: how far it came, or why it did not.
func (t *transfers) row(id string) fluidui.Element {
	one := t.one(id)
	failed := fluidui.Computed(one, func(c carried) bool { return len(c.failure) > 0 })
	under := fluidui.Computed(one, func(c carried) bool { return !c.ended() })

	return row(12,
		fluidui.FlexColumn(
			row(6,
				body("").FontSize(13).Weight(500).Truncate().MinWidth(fluidui.Px(0)).BindText(fluidui.Computed(one, func(c carried) string { return c.name })),
				quiet("").Truncate().Grow(1).MinWidth(fluidui.Px(0)).BindText(fluidui.Computed(one, carried.said)),
			).Fluid(),
			progress(0).Height(fluidui.Px(4)).BindVisible(under).
				BindNumber(fluidui.Computed(one, carried.part)),
			quiet("").Tone(fluidui.ToneDestructive).Fluid().BindVisible(failed).BindText(fluidui.Computed(one, func(c carried) string { return c.failure })),
		).Gap(5).Grow(1).MinWidth(fluidui.Px(0)),
		iconButton(lucide.X, "Cancel", func() { t.drop(id) }),
	).Fluid().NoShrink()
}

// part is how much of it is there, of 1.
func (c carried) part() float64 {
	return share(float64(c.done), float64(c.total)) / 100
}

// said is where a transfer goes, and how far it came.
func (c carried) said() string {
	switch {
	case len(c.failure) > 0:
		return joined(c.what, "failed")
	case c.finished:
		return joined(c.what, "done")
	case c.waiting:
		return joined(c.what, "waiting")
	case c.total > 0:
		return joined(c.what, sizeText(c.done)+" of "+sizeText(c.total))
	case c.done > 0:
		return joined(c.what, sizeText(c.done)+" so far")
	default:
		return c.what
	}
}

// saveTo asks for a folder of this device, and has write put something
// called name there, under a name nothing there has.
func (a *app) saveTo(name string, write func(ctx context.Context, local string, progress func(done, total int64)) error) {
	go func() {
		folder, err := a.host.ChooseFolder("Save " + name + " to")
		if err != nil {
			a.failed("Choosing a folder", err)

			return
		}

		if len(folder) == 0 {
			return
		}

		local := freePath(folder, name)

		a.transfers.begin(name, "to "+filepath.Base(folder), func(ctx context.Context, progress func(done, total int64)) error {
			return write(ctx, local, progress)
		}, func() {})
	}()
}
