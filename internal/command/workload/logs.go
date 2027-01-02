package workload

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strconv"
	"time"

	"github.com/danceable/console"

	"github.com/Tarhche/cli/internal/workload"
)

const (
	// followEvery is how often a log followed is read again: its node ships
	// what was written every two seconds.
	followEvery = time.Second

	// drainsAtEnd is how many times a log is read again once what writes it
	// has ended, for what it wrote last, which its node ships a beat later.
	drainsAtEnd = 2
)

const (
	// defaultTail is how many lines of a log are shown from its end when it
	// is not said how many: the page the API answers at once.
	defaultTail = 50

	// everyLine is the tail of a log that is all of it.
	everyLine = -1
)

// logFlags are what docker's logs takes.
type logFlags struct {
	follow     bool
	tail       string
	since      string
	until      string
	timestamps bool
}

func (f *logFlags) define(flags *console.FlagSet) {
	console.Var(flags, &f.follow, console.Long("follow"), "follows what is written, until interrupted.", console.Short("f"))
	console.Var(flags, &f.tail, console.Long("tail"), fmt.Sprintf("how many lines to show from the end, or all (default %d).", defaultTail), console.Short("n"))
	console.Var(flags, &f.since, console.Long("since"), "shows what was written since a time (2026-11-22T10:00:00Z) or a duration ago (42m).")
	console.Var(flags, &f.until, console.Long("until"), "shows what was written until a time or a duration ago.")
	console.Var(flags, &f.timestamps, console.Long("timestamps"), "shows when each line was written.", console.Short("t"))
}

// query is what of a log the flags ask for, and how many lines of it to show
// from its end: every one for everyLine, and none for 0, which only follows
// what is written from now on.
func (f *logFlags) query(flags *console.FlagSet, now time.Time) (workload.LogsQuery, int, error) {
	since, err := momentOf(f.since, now)
	if err != nil {
		return workload.LogsQuery{}, 0, usageError(flags, "%s", err)
	}

	until, err := momentOf(f.until, now)
	if err != nil {
		return workload.LogsQuery{}, 0, usageError(flags, "%s", err)
	}

	query := workload.LogsQuery{From: since, To: until}

	switch f.tail {
	case "":
		return query, defaultTail, nil
	case "all":
		return query, everyLine, nil
	}

	tail, err := strconv.ParseUint(f.tail, 10, 31)
	if err != nil {
		return workload.LogsQuery{}, 0, usageError(flags, "%q is not a number of lines: give one, or all", f.tail)
	}

	return query, int(tail), nil
}

// older says on out that a log has older lines than those shown, when it was
// not said how many to show.
func (f *logFlags) older(out io.Writer) func() error {
	if len(f.tail) > 0 {
		return nil
	}

	return func() error {
		_, err := fmt.Fprintf(out, "Only the last %d lines are shown: --tail shows more, or all.\n", defaultTail)

		return err
	}
}

// logFollower writes what a log says, each line once, and follows it. The
// API answers a log a page at a time from its end back.
type logFollower struct {
	// read reads a page of the log as query narrows it.
	read func(ctx context.Context, query workload.LogsQuery) (workload.Logs, error)

	// ended reports whether what writes the log will write no more, which a
	// follow ends at; a follow without one goes on until it is interrupted.
	ended func(ctx context.Context) (bool, error)

	// write writes one line.
	write func(line workload.LogLine) error

	// older says the log has older lines than those shown; nil says nothing.
	older func() error

	every time.Duration

	// last is the last line read, which what is written after is read from;
	// nil while there is none.
	last *workload.LogLine
}

// run writes the last lines of what query reads, as many as tail says, and
// then, when follow says so, what is written after them.
func (f *logFollower) run(ctx context.Context, query workload.LogsQuery, tail int, follow bool) error {
	f.last = nil

	if err := f.show(ctx, query, tail); err != nil {
		return err
	}

	if !follow {
		return nil
	}

	var err error

	ended, drains := false, 0

	for {
		if err := wait(ctx, f.every); err != nil {
			return err
		}

		if !ended && f.ended != nil {
			if ended, err = f.ended(ctx); err != nil {
				return err
			}
		}

		if err := f.next(ctx, query); err != nil {
			return err
		}

		if ended {
			if drains++; drains > drainsAtEnd {
				return nil
			}
		}

		if !query.To.IsZero() && time.Now().After(query.To) {
			return nil
		}
	}
}

// show writes the last lines of what query reads, as many as tail says.
func (f *logFollower) show(ctx context.Context, query workload.LogsQuery, tail int) error {
	lines, older, err := f.back(ctx, query, func(_ []workload.LogLine, read int) bool { return tail != everyLine && read >= tail })
	if err != nil {
		return err
	}

	f.keep(lines)

	if tail != everyLine && len(lines) > tail {
		lines, older = lines[len(lines)-tail:], true
	}

	if older && f.older != nil {
		if err := f.older(); err != nil {
			return err
		}
	}

	return f.writeAll(lines)
}

// next writes what was written since the last line read, within query.
func (f *logFollower) next(ctx context.Context, query workload.LogsQuery) error {
	if f.last != nil {
		query.From = f.last.At
	}

	lines, _, err := f.back(ctx, query, func(page []workload.LogLine, _ int) bool { return slices.ContainsFunc(page, f.isLast) })
	if err != nil {
		return err
	}

	lines = slices.DeleteFunc(lines, f.wasRead)
	f.keep(lines)

	return f.writeAll(lines)
}

// back reads what query reads from its end back, a page at a time, until
// enough says that the page just read, and how many lines were read with it,
// are enough. Its lines are the oldest first, and older says there are more
// before them.
func (f *logFollower) back(ctx context.Context, query workload.LogsQuery, enough func(page []workload.LogLine, read int) bool) (lines []workload.LogLine, older bool, err error) {
	var pages [][]workload.LogLine

	for read := 0; ; {
		logs, err := f.read(ctx, query)
		if err != nil {
			return nil, false, err
		}

		pages = append(pages, logs.Items)
		read += len(logs.Items)
		query.Before = logs.Next
		older = len(logs.Next) > 0

		if !older || enough(logs.Items, read) {
			break
		}
	}

	slices.Reverse(pages)

	return slices.Concat(pages...), older, nil
}

// keep keeps the last of lines, which are all after the last line read.
func (f *logFollower) keep(lines []workload.LogLine) {
	if len(lines) > 0 {
		last := lines[len(lines)-1]
		f.last = &last
	}
}

// isLast reports whether line is the last one read.
func (f *logFollower) isLast(line workload.LogLine) bool {
	return f.last != nil && line.At.Equal(f.last.At) && line.Seq == f.last.Seq
}

// wasRead reports whether line is the last one read, or before it.
func (f *logFollower) wasRead(line workload.LogLine) bool {
	return f.last != nil && (line.At.Before(f.last.At) || (line.At.Equal(f.last.At) && line.Seq <= f.last.Seq))
}

func (f *logFollower) writeAll(lines []workload.LogLine) error {
	for _, line := range lines {
		if err := f.write(line); err != nil {
			return err
		}
	}

	return nil
}

// wait waits for every, or until ctx is done.
func wait(ctx context.Context, every time.Duration) error {
	timer := time.NewTimer(every)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// lineWriter writes the lines of a log, each on out but a container's
// stderr, which is written on errOut as docker writes it, and with when it
// was written first when timestamps says so.
func lineWriter(out, errOut io.Writer, timestamps bool) func(line workload.LogLine) error {
	return func(line workload.LogLine) error {
		to := out
		if line.Stream == workload.Stderr {
			to = errOut
		}

		if timestamps {
			_, err := fmt.Fprintf(to, "%s %s\n", line.At.Format(time.RFC3339Nano), line.Line)

			return err
		}

		_, err := fmt.Fprintln(to, line.Line)

		return err
	}
}
