package desktop_test

import (
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	testify "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/Tarhche/cli/internal/command"
	"github.com/Tarhche/cli/internal/desktop"
	"github.com/Tarhche/cli/internal/desktop/mock"
)

func TestTerminals(t *testing.T) {
	t.Parallel()

	shell := desktop.TerminalRequest{Target: desktop.Target{VM: "v-1"}, Size: desktop.TerminalSize{Rows: 24, Cols: 80}}

	t.Run("a terminal is opened in the context the app talks to", func(t *testing.T) {
		t.Parallel()

		w, _ := newWorkspace(t, nil)
		opener := &mock.TerminalOpener{}
		terminal := mock.NewTerminal()
		opener.On("Open", testify.Anything, w.Cli(), shell).Return(terminal, nil).Once()

		opened, err := desktop.NewTerminals(w, opener).Open(t.Context(), shell)

		require.NoError(t, err)
		assert.Same(t, terminal, opened)
		opener.AssertExpectations(t)
	})

	t.Run("a terminal that cannot be opened says why", func(t *testing.T) {
		t.Parallel()

		w, _ := newWorkspace(t, nil)
		opener := &mock.TerminalOpener{}
		failure := errors.New("the VM is not running")
		opener.On("Open", testify.Anything, w.Cli(), shell).Return(nil, failure).Once()

		_, err := desktop.NewTerminals(w, opener).Open(t.Context(), shell)

		assert.ErrorIs(t, err, failure)
	})
}

func TestEndOf(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		err  error
		want desktop.TerminalEnd
	}{
		{name: "well, once it said all it had", err: io.EOF},
		{name: "with the status of what ran on it", err: fmt.Errorf("reading: %w", command.StatusError{Code: 3, Message: "exit status 3"}), want: desktop.TerminalEnd{Code: 3, Reason: "exit status 3"}},
		{name: "broken", err: errors.New("the connection was lost"), want: desktop.TerminalEnd{Code: -1, Reason: "the connection was lost"}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, c.want, desktop.EndOf(c.err))
		})
	}
}
