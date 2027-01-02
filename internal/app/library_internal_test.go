package app

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	testify "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/Tarhche/cli/internal/desktop"
	"github.com/Tarhche/cli/internal/dragout"
	"github.com/Tarhche/cli/internal/workload/workloadtest"
)

func TestLibrary(t *testing.T) {
	t.Parallel()

	const (
		minePath  = "/api/dashboard/my/files"
		everyones = "/api/dashboard/files"
		plan      = "/api/dashboard/profile/subscription"
	)

	invoice := workloadtest.Object{"uuid": "f-1", "name": "invoice.pdf", "size": 2048, "mimetype": "application/pdf"}

	// limited is a plan that keeps so many files, so large, of which held are
	// there.
	limited := func(held, most, largest int) workloadtest.Object {
		return workloadtest.Object{"subscription": workloadtest.Object{"quotas": workloadtest.Object{"uploads": workloadtest.Object{"max": most, "max_size": largest}}}, "usage": workloadtest.Object{"files": held}}
	}

	library := func(t *testing.T, api *workloadtest.API) *viewer {
		t.Helper()

		w := open(t, estate{permissions: granted, api: api})
		w.press("Files")

		return w
	}

	// local is a file of the computer's.
	local := func(t *testing.T, name string, size int) string {
		t.Helper()

		at := filepath.Join(t.TempDir(), name)
		require.NoError(t, os.WriteFile(at, []byte(strings.Repeat("x", size)), 0o600))

		return at
	}

	t.Run("a file is deleted once it is pressed again", func(t *testing.T) {
		t.Parallel()

		w := library(t, workloadtest.New().
			On(http.MethodGet, minePath, http.StatusOK, workloadtest.Page(invoice)).
			On(http.MethodGet, minePath, http.StatusOK, workloadtest.Page()).
			On(http.MethodGet, plan, http.StatusOK, limited(1, 10, 0)).
			On(http.MethodDelete, minePath+"/f-1", http.StatusNoContent, nil))
		w.see("2 KiB")
		w.press("Delete invoice.pdf")
		w.see("Delete invoice.pdf: press again to do it")

		_, asked := w.api.Sent(http.MethodDelete, minePath+"/f-1")
		assert.False(t, asked, "one press removes nothing")

		w.press("Delete invoice.pdf: press again to do it")
		w.sent(http.MethodDelete, minePath+"/f-1")
		w.see("No file found")
	})

	t.Run("everybody's are their own listing", func(t *testing.T) {
		t.Parallel()

		w := library(t, workloadtest.New().
			On(http.MethodGet, minePath, http.StatusOK, workloadtest.Page()).
			On(http.MethodGet, everyones, http.StatusOK, workloadtest.Page(invoice)).
			On(http.MethodDelete, everyones+"/f-1", http.StatusNoContent, nil))
		w.press("All files")
		w.press("Delete invoice.pdf")
		w.press("Delete invoice.pdf: press again to do it")
		w.sent(http.MethodDelete, everyones+"/f-1")
	})

	t.Run("files added are uploaded, and one too large is not", func(t *testing.T) {
		t.Parallel()

		w := library(t, workloadtest.New().
			On(http.MethodGet, minePath, http.StatusOK, workloadtest.Page()).
			On(http.MethodGet, minePath, http.StatusOK, workloadtest.Page(invoice)).
			On(http.MethodGet, plan, http.StatusOK, limited(1, 10, 1024)).
			On(http.MethodPost, everyones, http.StatusCreated, workloadtest.Object{"uuid": "f-1"}))
		w.see("Drop files here to upload them, up to 1 KiB each.")
		w.device.On("ChooseFiles", "Upload files").Return([]string{local(t, "invoice.pdf", 10), local(t, "film.mp4", 4096), t.TempDir()}, nil).Once()
		w.press("Add files")
		w.sent(http.MethodPost, everyones)
		w.see("film.mp4: this file is larger than your plan allows")
		w.reads("folders cannot be uploaded")
		w.see("Delete invoice.pdf")
	})

	t.Run("a plan that is full takes no more", func(t *testing.T) {
		t.Parallel()

		w := library(t, workloadtest.New().
			On(http.MethodGet, minePath, http.StatusOK, workloadtest.Page(invoice)).
			On(http.MethodGet, plan, http.StatusOK, limited(1, 1, 0)))
		w.see("You keep the 1 file your plan allows: delete one to upload another.")
		assert.True(t, w.find("Add files").disabled)
	})

	t.Run("only as many as there is room for are uploaded", func(t *testing.T) {
		t.Parallel()

		w := library(t, workloadtest.New().
			On(http.MethodGet, minePath, http.StatusOK, workloadtest.Page(invoice)).
			On(http.MethodGet, plan, http.StatusOK, limited(1, 2, 0)).
			On(http.MethodPost, everyones, http.StatusCreated, workloadtest.Object{"uuid": "f-2"}))
		w.see("Drop files here to upload them.")
		w.device.On("ChooseFiles", testify.Anything).Return([]string{local(t, "a.txt", 1), local(t, "b.txt", 1)}, nil).Once()
		w.press("Add files")
		w.reads("Not every file was uploaded")
		w.sent(http.MethodPost, everyones)

		sent := 0

		for _, route := range w.api.Routes() {
			if route == http.MethodPost+" "+everyones {
				sent++
			}
		}

		assert.Equal(t, 1, sent)
	})

	t.Run("one is viewed in the browser, and dragged out", func(t *testing.T) {
		t.Parallel()

		w := library(t, workloadtest.New().On(http.MethodGet, minePath, http.StatusOK, workloadtest.Page(invoice)))
		w.device.On("OpenURL", testify.MatchedBy(func(address string) bool { return strings.HasSuffix(address, "/files/f-1") })).Return(nil).Once()
		w.press("View invoice.pdf")
		w.did()

		var dragged dragout.Item

		w.device.On("DragOut", testify.Anything).Run(func(args testify.Arguments) { dragged, _ = args.Get(0).(dragout.Item) }).Once()
		w.drag("invoice.pdf", 200, 40)
		assert.Equal(t, "invoice.pdf", dragged.Name)
	})
}

func TestUploadable(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	at := filepath.Join(folder, "a.txt")
	require.NoError(t, os.WriteFile(at, []byte("hello"), 0o600))

	require.NoError(t, uploadable(at, desktop.UploadLimits{}))
	require.NoError(t, uploadable(at, desktop.UploadLimits{Largest: 5}))
	require.ErrorIs(t, uploadable(at, desktop.UploadLimits{Largest: 4}), errTooLarge)
	require.ErrorIs(t, uploadable(folder, desktop.UploadLimits{}), errFolder)
	require.ErrorIs(t, uploadable(filepath.Join(folder, "none"), desktop.UploadLimits{}), os.ErrNotExist)
}

func TestUploadsHint(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Files still uploading: 2", uploadsHint(desktop.UploadLimits{}, 2, true))
	assert.Equal(t, "Drop files here to upload them.", uploadsHint(desktop.UploadLimits{}, 0, true))
	assert.Equal(t, "Add files to upload them, up to 1 MiB each.", uploadsHint(desktop.UploadLimits{Largest: 1 << 20}, 0, false))
}
