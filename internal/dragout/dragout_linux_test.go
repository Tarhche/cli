//go:build linux && !android

package dragout

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pasted is what whatever an item is dropped on is given of it, asked for
// as GTK asks, and why it was not.
func pasted(t *testing.T, item Item) (string, bool) {
	t.Helper()

	gtk, err := gtk()
	if err != nil {
		t.Skip("GTK 4 is not installed here:", err)
	}

	gio, err := purego.Dlopen("libgio-2.0.so.0", purego.RTLD_NOW)
	require.NoError(t, err)
	gdk, err := purego.Dlopen("libgtk-4.so.1", purego.RTLD_NOW)
	require.NoError(t, err)

	var (
		memory    func(data, size, grow, free uintptr) uintptr
		taken     func(stream uintptr) uintptr
		size      func(stream uintptr) uintptr
		offers    func(provider uintptr) uintptr
		contains  func(formats uintptr, kind string) bool
		ask       func(provider uintptr, kind string, stream uintptr, priority int32, cancellable, done, data uintptr)
		answer    func(provider, result uintptr, failure *uintptr) bool
		iterate   func(context uintptr, block bool) bool
		answeredB = make(chan bool, 1)
	)

	purego.RegisterLibFunc(&memory, gio, "g_memory_output_stream_new")
	purego.RegisterLibFunc(&taken, gio, "g_memory_output_stream_get_data")
	purego.RegisterLibFunc(&size, gio, "g_memory_output_stream_get_data_size")
	purego.RegisterLibFunc(&iterate, gio, "g_main_context_iteration")
	purego.RegisterLibFunc(&offers, gdk, "gdk_content_provider_ref_formats")
	purego.RegisterLibFunc(&contains, gdk, "gdk_content_formats_contain_mime_type")
	purego.RegisterLibFunc(&ask, gdk, "gdk_content_provider_write_mime_type_async")
	purego.RegisterLibFunc(&answer, gdk, "gdk_content_provider_write_mime_type_finish")

	grow, err := purego.Dlsym(gio, "g_realloc")
	require.NoError(t, err)

	made, err := provider(gtk, item)
	require.NoError(t, err)
	assert.True(t, contains(offers(made), uriList), "it is offered as files")

	stream := memory(0, 0, grow, 0)
	ask(made, uriList, stream, 0, 0, purego.NewCallback(func(asked, result, _ uintptr) uintptr {
		var failure uintptr

		answeredB <- answer(asked, result, &failure)

		return 0
	}), 0)

	deadline := time.Now().Add(20 * time.Second)

	for {
		iterate(0, false)

		select {
		case there := <-answeredB:
			said := string(unsafe.Slice((*byte)(address(taken(stream))), size(stream)))

			gtk.unref(made)

			_, held := offered.Load(made)
			assert.False(t, held, "nothing is kept of it")

			return said, there
		default:
			require.True(t, time.Now().Before(deadline), "what was dropped was never answered")
			time.Sleep(time.Millisecond)
		}
	}
}

func TestProvider(t *testing.T) { //nolint:paralleltest // GTK is asked from one thread at a time.
	t.Cleanup(Clean)

	t.Run("what is dropped is fetched once it is asked for", func(t *testing.T) { //nolint:paralleltest // as above.
		said, there := pasted(t, Item{Name: "my notes.txt", Fetch: func(_ context.Context, path string) error {
			return os.WriteFile(path, []byte("hello"), 0o600)
		}})

		require.True(t, there)

		at, err := url.Parse(strings.TrimSuffix(said, "\r\n"))
		require.NoError(t, err)
		assert.Equal(t, "file", at.Scheme)

		content, err := os.ReadFile(at.Path)
		require.NoError(t, err)
		assert.Equal(t, "hello", string(content))
	})

	t.Run("what cannot be fetched is said to have failed", func(t *testing.T) { //nolint:paralleltest // as above.
		said, there := pasted(t, Item{Name: "gone.txt", Fetch: func(context.Context, string) error { return errors.New("no such file") }})

		assert.False(t, there)
		assert.Empty(t, said)
	})
}
