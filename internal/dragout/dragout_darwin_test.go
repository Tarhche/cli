//go:build darwin && !ios

package dragout

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// dropped asks for what was promised of item at path, as the system does
// once it is dropped there, and answers whether it was told it failed.
func dropped(t *testing.T, item Item, path string) bool {
	t.Helper()

	provider, keeper, err := promise(item)
	require.NoError(t, err)
	require.NotZero(t, provider)
	assert.Equal(t, keeper, provider.Send(sel("delegate")), "the provider asks what answers for it")
	assert.Equal(t, item.Name, said(keeper.Send(sel("filePromiseProvider:fileNameForType:"), provider, provider.Send(sel("fileType")))))
	assert.NotZero(t, keeper.Send(sel("operationQueueForFilePromiseProvider:"), provider))

	ended := make(chan bool, 1)
	done := objc.NewBlock(func(_ objc.Block, failure objc.ID) { ended <- failure != 0 })
	t.Cleanup(done.Release)

	keeper.Send(sel("filePromiseProvider:writePromiseToURL:completionHandler:"), provider, class("NSURL").Send(sel("fileURLWithPath:"), text(path)), done)

	select {
	case failed := <-ended:
		assert.Eventually(t, func() bool { return promised(keeper).Fetch == nil }, 5*time.Second, time.Millisecond, "nothing is kept of it")

		return failed
	case <-time.After(20 * time.Second):
		require.FailNow(t, "the promise was never kept")

		return true
	}
}

func TestPromise(t *testing.T) {
	t.Parallel()

	t.Run("a file dropped is fetched to where it was", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "notes.txt")

		assert.False(t, dropped(t, Item{Name: "notes.txt", Fetch: func(_ context.Context, path string) error {
			return os.WriteFile(path, []byte("hello"), 0o600)
		}}, path))

		content, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, "hello", string(content))
	})

	t.Run("a folder is too", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "site")

		assert.False(t, dropped(t, Item{Name: "site", Dir: true, Fetch: func(_ context.Context, path string) error {
			return errors.Join(os.Mkdir(path, 0o700), os.WriteFile(filepath.Join(path, "index.html"), []byte("hi"), 0o600))
		}}, path))
		assert.FileExists(t, filepath.Join(path, "index.html"))
	})

	t.Run("what cannot be fetched is said to have failed", func(t *testing.T) {
		t.Parallel()

		assert.True(t, dropped(t, Item{Name: "gone.txt", Fetch: func(context.Context, string) error { return errors.New("no such file") }}, filepath.Join(t.TempDir(), "gone.txt")))
	})

	t.Run("a pasteboard takes the promise, and says what it is of", func(t *testing.T) {
		t.Parallel()

		provider, keeper, err := promise(Item{Name: "notes.txt"})
		require.NoError(t, err)

		board := class("NSPasteboard").Send(sel("pasteboardWithUniqueName"))
		board.Send(sel("clearContents"))
		assert.True(t, objc.Send[bool](board, sel("writeObjects:"), class("NSArray").Send(sel("arrayWithObject:"), provider)))
		assert.Contains(t, said(board.Send(sel("types")).Send(sel("description"))), "com.apple.pasteboard.promised-file-content-type")

		forget(keeper)
	})
}

func TestSource(t *testing.T) {
	t.Parallel()

	session := objc.ID(0)

	t.Run("it is copied, and never moved", func(t *testing.T) {
		t.Parallel()

		_, keeper, err := promise(Item{Name: "notes.txt"})
		require.NoError(t, err)
		assert.Equal(t, operationCopy, objc.Send[uint](keeper, sel("draggingSession:sourceOperationMaskForDraggingContext:"), session, 0))

		forget(keeper)
	})

	t.Run("nothing is kept of what was dropped nowhere", func(t *testing.T) {
		t.Parallel()

		_, keeper, err := promise(Item{Name: "notes.txt"})
		require.NoError(t, err)

		keeper.Send(sel("draggingSession:endedAtPoint:operation:"), session, point{X: 10, Y: 20}, operationCopy)
		assert.Equal(t, "notes.txt", promised(keeper).Name, "what was dropped may still be asked for")

		keeper.Send(sel("draggingSession:endedAtPoint:operation:"), session, point{X: 10, Y: 20}, operationNone)
		assert.Empty(t, promised(keeper).Name)
	})
}

func TestIcon(t *testing.T) {
	t.Parallel()

	_, err := keeperClass()
	require.NoError(t, err)

	for _, item := range []Item{{Name: "notes.txt"}, {Name: "hostname"}, {Name: "etc", Dir: true}} {
		assert.NotZero(t, icon(item), item.Name)
	}
}
