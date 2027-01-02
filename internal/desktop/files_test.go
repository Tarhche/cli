package desktop_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	testify "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/Tarhche/cli/internal/desktop"
	"github.com/Tarhche/cli/internal/desktop/mock"
	"github.com/Tarhche/cli/internal/transfer"
)

func TestFiles(t *testing.T) {
	t.Parallel()

	container := desktop.Target{VM: "v-1", Container: "web"}
	request := desktop.CopyRequest{Target: container, Path: "/tmp", LocalPath: "/home/me/notes.txt"}

	newFiles := func(t *testing.T) (*desktop.Files, *mock.Copier, *desktop.Workspace) {
		t.Helper()

		w, _ := newWorkspace(t, nil)
		copier := &mock.Copier{}
		t.Cleanup(func() { copier.AssertExpectations(t) })

		return desktop.NewFiles(w, copier), copier, w
	}

	t.Run("what a directory of a workload holds is listed in the context the app talks to", func(t *testing.T) {
		t.Parallel()

		files, copier, w := newFiles(t)
		held := []transfer.Entry{{Name: "etc", Dir: true}}
		copier.On("List", testify.Anything, w.Cli(), container, "/").Return(held, nil).Once()

		entries, err := files.List(t.Context(), container, "/")

		require.NoError(t, err)
		assert.Equal(t, held, entries)
	})

	t.Run("what is on this device is copied into the workload, and back", func(t *testing.T) {
		t.Parallel()

		files, copier, w := newFiles(t)
		copier.On("CopyIn", testify.Anything, w.Cli(), request).Return(nil).Once()
		copier.On("CopyOut", testify.Anything, w.Cli(), request).Return(nil).Once()

		assert.NoError(t, files.CopyIn(t.Context(), request))
		assert.NoError(t, files.CopyOut(t.Context(), request))
	})

	t.Run("a copy that fails says why", func(t *testing.T) {
		t.Parallel()

		files, copier, _ := newFiles(t)
		failure := errors.New("no such file")
		copier.On("CopyIn", testify.Anything, testify.Anything, testify.Anything).Return(failure).Once()
		copier.On("CopyOut", testify.Anything, testify.Anything, testify.Anything).Return(failure).Once()

		assert.ErrorIs(t, files.CopyIn(t.Context(), request), failure)
		assert.ErrorIs(t, files.CopyOut(t.Context(), request), failure)
	})
}
