package desktop_test

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tarhche/cli/internal/api"
	"github.com/Tarhche/cli/internal/desktop"
)

func TestLibrary(t *testing.T) {
	t.Parallel()

	t.Run("a page of one's own files, or of everybody's", func(t *testing.T) {
		t.Parallel()

		asked := newRecorder(http.StatusOK, `{"items":[{"uuid":"f1","name":"cat.png","size":4,"mimetype":"image/png"}],"pagination":{"total_pages":3,"current_page":2}}`)
		w, _ := newWorkspace(t, asked)
		library := desktop.NewLibrary(w)

		page, err := library.List(t.Context(), false, 2)

		require.NoError(t, err)
		assert.Equal(t, []desktop.LibraryFile{{UUID: "f1", Name: "cat.png", Size: 4, MimeType: "image/png"}}, page.Items)
		assert.Equal(t, api.Pagination{TotalPages: 3, CurrentPage: 2}, page.Pagination)
		assert.Equal(t, "/api/dashboard/my/files", asked.last(t).Path)
		assert.Equal(t, "page=2", asked.last(t).Query)

		_, err = library.List(t.Context(), true, 1)

		require.NoError(t, err)
		assert.Equal(t, "/api/dashboard/files", asked.last(t).Path)
	})

	t.Run("a file is deleted as one's own, or as anybody's", func(t *testing.T) {
		t.Parallel()

		asked := newRecorder(http.StatusNoContent, "")
		w, _ := newWorkspace(t, asked)
		library := desktop.NewLibrary(w)

		require.NoError(t, library.Delete(t.Context(), false, "f1"))
		assert.Equal(t, http.MethodDelete, asked.last(t).Method)
		assert.Equal(t, "/api/dashboard/my/files/f1", asked.last(t).Path)

		require.NoError(t, library.Delete(t.Context(), true, "f1"))
		assert.Equal(t, "/api/dashboard/files/f1", asked.last(t).Path)
	})

	t.Run("a file is uploaded, telling how much of it was sent", func(t *testing.T) {
		t.Parallel()

		asked := newRecorder(http.StatusCreated, `{"uuid":"f1"}`)
		w, _ := newWorkspace(t, asked)
		path := filepath.Join(t.TempDir(), "notes.txt")
		require.NoError(t, os.WriteFile(path, []byte("a note"), 0o600))

		var sent, whole int64

		require.NoError(t, desktop.NewLibrary(w).Upload(t.Context(), path, func(done, total int64) { sent, whole = done, total }))

		assert.Equal(t, "/api/dashboard/files", asked.last(t).Path)
		assert.Contains(t, asked.last(t).Body, "a note")
		assert.Positive(t, whole)
		assert.Equal(t, whole, sent)
	})

	t.Run("a file is downloaded, and how large a converted video is is not known", func(t *testing.T) {
		t.Parallel()

		w, _ := newWorkspace(t, http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(rw, "meow") }))
		path := filepath.Join(t.TempDir(), "cat")

		for mimeType, want := range map[string]int64{"image/png": 4, "video/mp4": 0} {
			var total int64

			require.NoError(t, desktop.NewLibrary(w).Download(t.Context(), desktop.LibraryFile{UUID: "f1", Size: 4, MimeType: mimeType}, path, func(_, of int64) { total = of }))

			written, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, "meow", string(written))
			assert.Equal(t, want, total, mimeType)
		}
	})

	t.Run("a picture is read whole, unless it is too large to be shown", func(t *testing.T) {
		t.Parallel()

		w, _ := newWorkspace(t, http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/files/huge" {
				_, _ = io.CopyN(rw, strings.NewReader(strings.Repeat("x", 21<<20)), 21<<20)

				return
			}

			_, _ = io.WriteString(rw, "meow")
		}))
		library := desktop.NewLibrary(w)

		picture, err := library.Picture(t.Context(), "f1")
		require.NoError(t, err)
		assert.Equal(t, "meow", string(picture))

		_, err = library.Picture(t.Context(), "huge")
		assert.ErrorIs(t, err, desktop.ErrTooLarge)
	})

	t.Run("its address is where the context's API serves it", func(t *testing.T) {
		t.Parallel()

		w, _ := newWorkspace(t, nil)
		c, err := w.Context()
		require.NoError(t, err)

		address, err := desktop.NewLibrary(w).Address("f1")

		require.NoError(t, err)
		assert.Equal(t, strings.TrimSuffix(c.API, "/")+"/files/f1", address)
	})

	t.Run("what one's subscription lets one upload", func(t *testing.T) {
		t.Parallel()

		w, _ := newWorkspace(t, newRecorder(http.StatusOK, `{"subscription":{"quotas":{"uploads":{"max":10,"max_size":1024}}},"usage":{"files":10}}`))

		limits, err := desktop.NewLibrary(w).Limits(t.Context())

		require.NoError(t, err)
		assert.Equal(t, desktop.UploadLimits{Held: 10, Max: 10, Largest: 1024}, limits)
		assert.True(t, limits.Full())
	})

	t.Run("without a subscription nothing but the platform limits one", func(t *testing.T) {
		t.Parallel()

		w, _ := newWorkspace(t, newRecorder(http.StatusOK, `{"subscription":null,"usage":{"files":10}}`))

		limits, err := desktop.NewLibrary(w).Limits(t.Context())

		require.NoError(t, err)
		assert.Equal(t, desktop.UploadLimits{Held: 10}, limits)
		assert.False(t, limits.Full())
	})

	t.Run("nothing is asked of a context that cannot be read", func(t *testing.T) {
		t.Parallel()

		library := desktop.NewLibrary(brokenWorkspace(t))

		_, listing := library.List(t.Context(), false, 1)
		_, picture := library.Picture(t.Context(), "f1")
		_, address := library.Address("f1")
		_, limits := library.Limits(t.Context())

		for _, err := range []error{
			listing, picture, address, limits,
			library.Delete(t.Context(), false, "f1"),
			library.Upload(t.Context(), "x", nil),
			library.Download(t.Context(), desktop.LibraryFile{UUID: "f1"}, "x", nil),
		} {
			assert.Error(t, err)
		}
	})
}
