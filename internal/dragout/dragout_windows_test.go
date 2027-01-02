package dragout

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"unsafe"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

// asked calls a function of an object the way COM does, by its place in the
// table that the object starts with the address of.
//
//go:uintptrescapes
func asked(this uintptr, place int, arguments ...uintptr) uintptr {
	table := ***(***[12]uintptr)(unsafe.Pointer(&this))
	result, _, _ := syscall.SyscallN(table[place], append([]uintptr{this}, arguments...)...)

	return uintptr(uint32(result))
}

// Where the functions are that are asked for here.
const (
	queryInterface    = 0
	release           = 2
	getDataAt         = 3
	queryGetData      = 5
	queryContinueDrag = 3
	giveFeedback      = 4
)

func TestDataObject(t *testing.T) { //nolint:paralleltest // OLE and the clipboard are one thread's.
	t.Cleanup(Clean)

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	result, _, _ := oleInitialize.Call(0)
	require.LessOrEqual(t, result, uintptr(resultFalse))

	defer func() { _, _, _ = oleUninitialize.Call() }()

	data, source, err := offer(Item{Name: "یادداشت my notes.txt"})
	require.NoError(t, err)

	at := live(data)

	t.Run("it is what it says it is, and nothing else", func(t *testing.T) { //nolint:paralleltest // as above.
		var answer uintptr

		assert.EqualValues(t, resultOK, asked(at, queryInterface, uintptr(unsafe.Pointer(&dataObjectID)), uintptr(unsafe.Pointer(&answer))))
		assert.Equal(t, at, answer)
		assert.EqualValues(t, 1, asked(at, release))

		assert.EqualValues(t, resultNoInterface, asked(at, queryInterface, uintptr(unsafe.Pointer(&dropSourceID)), uintptr(unsafe.Pointer(&answer))))
		assert.Zero(t, answer)
	})

	t.Run("it is offered as a list of files alone", func(t *testing.T) { //nolint:paralleltest // as above.
		files := format{kind: formatDrop, aspect: aspectContent, index: -1, medium: mediumMemory}
		text := format{kind: 1, aspect: aspectContent, index: -1, medium: mediumMemory}

		assert.EqualValues(t, resultOK, asked(at, queryGetData, uintptr(unsafe.Pointer(&files))))
		assert.EqualValues(t, resultNoFormat, asked(at, queryGetData, uintptr(unsafe.Pointer(&text))))
		assert.EqualValues(t, resultNoFormat, asked(at, getDataAt, uintptr(unsafe.Pointer(&text)), uintptr(unsafe.Pointer(&medium{}))))
	})

	t.Run("Windows reads the path of the file off it", func(t *testing.T) { //nolint:paralleltest // as above.
		var given medium

		files := format{kind: formatDrop, aspect: aspectContent, index: -1, medium: mediumMemory}
		require.EqualValues(t, resultOK, asked(at, getDataAt, uintptr(unsafe.Pointer(&files)), uintptr(unsafe.Pointer(&given))))

		defer func() { _, _, _ = ole32.NewProc("ReleaseStgMedium").Call(uintptr(unsafe.Pointer(&given))) }()

		name := make([]uint16, windows.MAX_LONG_PATH)
		count, _, _ := shell32.NewProc("DragQueryFileW").Call(given.handle, 0xFFFFFFFF, 0, 0)
		_, _, _ = shell32.NewProc("DragQueryFileW").Call(given.handle, 0, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))

		assert.EqualValues(t, 1, count)
		assert.Equal(t, source.path, windows.UTF16ToString(name))
	})

	t.Run("nothing is kept of it once nobody holds it", func(t *testing.T) { //nolint:paralleltest // as above.
		assert.Zero(t, asked(at, release))
		assert.Nil(t, of[dataObject](at))
	})
}

func TestDropSource(t *testing.T) { //nolint:paralleltest // it takes the messages of its thread.
	t.Cleanup(Clean)

	tests := map[string]struct {
		effect        uint32
		escaped, keys uintptr
		failure       error
		want          uintptr
		fetched       bool
	}{
		"it is dragged on while the button is held":      {effect: effectCopy, keys: leftButton, want: resultOK},
		"Escape calls it off":                            {effect: effectCopy, escaped: 1, keys: leftButton, want: resultCancel},
		"it is fetched once it is let go of":             {effect: effectCopy, want: resultDrop, fetched: true},
		"nothing is fetched for what does not take it":   {effect: effectNone, want: resultCancel},
		"it is not dropped when it could not be fetched": {effect: effectCopy, failure: errors.New("no such file"), want: resultCancel},
	}

	for name, tt := range tests { //nolint:paralleltest // as above.
		t.Run(name, func(t *testing.T) {
			_, source, err := offer(Item{Name: "notes.txt", Fetch: func(_ context.Context, path string) error {
				if tt.failure != nil {
					return tt.failure
				}

				return os.WriteFile(path, []byte("hello"), 0o600)
			}})
			require.NoError(t, err)

			at := live(source)
			defer letGo(at)

			assert.EqualValues(t, resultDefaultCursors, asked(at, giveFeedback, uintptr(tt.effect)))
			assert.Equal(t, tt.want, asked(at, queryContinueDrag, tt.escaped, tt.keys))

			if tt.fetched {
				assert.FileExists(t, source.path)
			} else {
				assert.NoFileExists(t, source.path)
			}

			assert.True(t, Fetched(filepath.Join(filepath.Dir(source.path), "notes.txt")))
		})
	}
}
