package file

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tarhche/cli/internal/api"
)

// heard is how much of something was told to have arrived, and of how much.
type heard struct {
	done, total int64
}

func clientOf(t *testing.T, handler http.HandlerFunc) *api.Client {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	client, err := api.New(server.URL, api.WithHTTPClient(server.Client()))
	require.NoError(t, err)

	return client
}

func fileOf(t *testing.T, name, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	return path
}

func TestUpload(t *testing.T) {
	t.Parallel()

	t.Run("sends the file under its name and tells how much of it was sent", func(t *testing.T) {
		t.Parallel()

		client := clientOf(t, func(rw http.ResponseWriter, r *http.Request) {
			content, header, err := r.FormFile("file")
			if err != nil || header.Filename != "notes.txt" {
				rw.WriteHeader(http.StatusBadRequest)

				return
			}

			read, _ := io.ReadAll(content)
			_, _ = rw.Write([]byte(`{"uuid":"` + string(read) + `"}`))
		})

		var last heard

		uuid, err := Upload(t.Context(), client, fileOf(t, "notes.txt", "f1"), func(done, total int64) {
			last = heard{done: done, total: total}
		})

		require.NoError(t, err)
		assert.Equal(t, "f1", uuid)
		assert.Positive(t, last.total)
		assert.Equal(t, last.total, last.done)
	})

	t.Run("stops when it is called off", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		client := clientOf(t, func(http.ResponseWriter, *http.Request) {})

		_, err := Upload(ctx, client, fileOf(t, "a.txt", "a"), nil)

		assert.ErrorIs(t, err, context.Canceled)
	})
}

func TestForm(t *testing.T) {
	t.Parallel()

	t.Run("a file that is gone before it is sent", func(t *testing.T) {
		t.Parallel()

		path := fileOf(t, "a.txt", "a")

		form, err := newForm(path, nil)
		require.NoError(t, err)
		require.NoError(t, os.Remove(path))

		_, err = form.open()
		assert.ErrorIs(t, err, os.ErrNotExist)
	})
}

func TestOpen(t *testing.T) {
	t.Parallel()

	client := clientOf(t, func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/files/f1" {
			rw.WriteHeader(http.StatusNotFound)

			return
		}

		_, _ = rw.Write([]byte("meow"))
	})

	content, err := Open(t.Context(), client, "f1")
	require.NoError(t, err)

	read, err := readAll(content)
	require.NoError(t, err)
	assert.Equal(t, "meow", string(read))

	_, err = Open(t.Context(), client, "f2")
	assert.True(t, api.IsNotFound(err))
}

func TestSave(t *testing.T) {
	t.Parallel()

	t.Run("writes it all, telling how much", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "cat.png")

		var last heard

		require.NoError(t, Save(path, strings.NewReader("meow"), 4, func(done, total int64) {
			last = heard{done: done, total: total}
		}))

		written, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, "meow", string(written))
		assert.Equal(t, heard{done: 4, total: 4}, last)
	})

	t.Run("leaves nothing behind of what could not be read", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "cat.png")
		broken := errors.New("broken")

		err := Save(path, io.MultiReader(strings.NewReader("me"), iotest.ErrReader(broken)), 0, nil)

		require.ErrorIs(t, err, broken)
		assert.NoFileExists(t, path)
	})
}

func TestIsVideo(t *testing.T) {
	t.Parallel()

	assert.True(t, IsVideo("video/mp4"))
	assert.False(t, IsVideo("image/png"))
}
