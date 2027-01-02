package app

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/Tarhche/cli/internal/workload"
)

// logLines are count lines from a moment on, a second apart, numbered from
// first.
func logLines(first, count int) []workload.LogLine {
	from := time.Date(2027, time.January, 2, 0, 0, 0, 0, time.UTC)

	lines := make([]workload.LogLine, count)
	for i := range lines {
		lines[i] = workload.LogLine{At: from.Add(time.Duration(first+i) * time.Second), Seq: uint32(first + i), Line: fmt.Sprintf("line %d", first+i)}
	}

	return lines
}

// numbered are the lines of a log, by their numbers.
func numbered(l log) string {
	var said []string

	for _, block := range l.blocks {
		for _, line := range block.lines {
			said = append(said, strings.TrimPrefix(line.Line, "line "))
		}
	}

	return strings.Join(said, " ")
}

func TestLog(t *testing.T) {
	t.Parallel()

	t.Run("what was written since is added once", func(t *testing.T) {
		t.Parallel()

		l := logOf(workload.Logs{Items: logLines(1, 3), Next: "before-1"})
		l = l.written(workload.Logs{Items: logLines(3, 3)})

		assert.Equal(t, "1 2 3 4 5", numbered(l))
		assert.Equal(t, "before-1", l.older)
		assert.Equal(t, 5, l.lines())

		assert.Equal(t, "1 2 3 4 5", numbered(l.written(workload.Logs{Items: logLines(5, 1)})), "nothing new is nothing more")
	})

	t.Run("more written since than a page carries is shown from that page on", func(t *testing.T) {
		t.Parallel()

		l := logOf(workload.Logs{Items: logLines(1, 2)}).written(workload.Logs{Items: logLines(50, 2), Next: "before-50"})

		assert.Equal(t, "50 51", numbered(l))
		assert.Equal(t, "before-50", l.older)
	})

	t.Run("the page before comes in front", func(t *testing.T) {
		t.Parallel()

		l := logOf(workload.Logs{Items: logLines(4, 2), Next: "before-4"}).before(workload.Logs{Items: logLines(1, 3), Next: ""})

		assert.Equal(t, "1 2 3 4 5", numbered(l))
		assert.Empty(t, l.older)
		assert.Equal(t, []int{-1, 0}, []int{l.blocks[0].place, l.blocks[1].place}, "a block keeps its place")
	})

	t.Run("a block holds so many lines, and no block changes that was given away", func(t *testing.T) {
		t.Parallel()

		first := logOf(workload.Logs{Items: logLines(0, blockLines-1)})
		second := first.with(logLines(blockLines-1, 3))

		assert.Len(t, first.blocks, 1)
		assert.Len(t, first.blocks[0].lines, blockLines-1)
		assert.Len(t, second.blocks, 2)
		assert.Len(t, second.blocks[0].lines, blockLines)
		assert.Equal(t, 1, second.blocks[1].place)
	})

	t.Run("an empty log has no last line", func(t *testing.T) {
		t.Parallel()

		_, read := log{}.last()
		assert.False(t, read)
		assert.Zero(t, logOf(workload.Logs{}).lines())
	})
}

func TestLogLine(t *testing.T) {
	t.Parallel()

	at := time.Date(2027, time.January, 2, 10, 20, 30, 0, time.Local)

	assert.Equal(t, "10:20:30 [stderr] boom", logLine(workload.LogLine{At: at, Stream: "stderr", Line: "boom"}))
	assert.Equal(t, "10:20:30 [api] boom", logLine(workload.LogLine{At: at, Source: "api", Stream: "stderr", Line: "boom"}))
	assert.Equal(t, "10:20:30 boom\n10:20:30 bang", logBlock{lines: []workload.LogLine{{At: at, Line: "boom"}, {At: at, Line: "bang"}}}.text())
}
