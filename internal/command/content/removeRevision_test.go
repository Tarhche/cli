package content

import (
	"net/http"
	"testing"

	"github.com/danceable/console"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tarhche/cli/internal/command"
)

func TestRemoveRevisionCommand(t *testing.T) {
	t.Parallel()

	t.Run("those of one's own page, writing the number of each", func(t *testing.T) {
		t.Parallel()

		api := newFakeAPI(map[string][]reply{
			"DELETE /api/dashboard/my/pages/c1/en/revisions/1": answered(http.StatusOK, ""),
			"DELETE /api/dashboard/my/pages/c1/en/revisions/2": answered(http.StatusOK, ""),
		})
		h := harness(t, api)

		status := h.Run(newRemoveRevisionCommand(h.Cli, lookup("page"), "tarhche page"), "c1/en", "1", "2")

		require.Equal(t, console.ExitSuccess, status, h.Err.String())
		assert.Equal(t, []string{"DELETE /api/dashboard/my/pages/c1/en/revisions/1", "DELETE /api/dashboard/my/pages/c1/en/revisions/2"}, api.routes())
		assert.Equal(t, "1\n2\n", h.Out.String())
	})

	t.Run("those that can be of everybody's, and an error for each that cannot", func(t *testing.T) {
		t.Parallel()

		h := harness(t, newFakeAPI(map[string][]reply{
			"DELETE /api/dashboard/pages/c1/en/revisions/2": answered(http.StatusInternalServerError, ""),
			"DELETE /api/dashboard/pages/c1/en/revisions/3": answered(http.StatusOK, ""),
		}))

		status := h.Run(newRemoveRevisionCommand(h.Cli, lookup("page"), "tarhche page"), "-A", "c1/en", "1", "2", "3")

		assert.Equal(t, console.ExitFailure, status)
		assert.Equal(t, "3\n", h.Out.String())
		assert.Contains(t, h.Err.String(), "no such revision of c1/en: 1")
		assert.Contains(t, h.Err.String(), "revision 2: internal server error")
	})

	for name, args := range map[string][]string{
		"no revision":        {"c1/en"},
		"a key it is not":    {"c1", "1"},
		"a revision of none": {"c1/en", "0"},
		"no number":          {"c1/en", "latest"},
	} {
		t.Run(name+" is a usage error", func(t *testing.T) {
			t.Parallel()

			api := newFakeAPI(nil)
			h := harness(t, api)

			assert.Equal(t, console.ExitUsageError, h.Run(newRemoveRevisionCommand(h.Cli, lookup("page"), "tarhche page"), args...))
			assert.Empty(t, api.routes())
		})
	}

	t.Run("its name and what it does", func(t *testing.T) {
		t.Parallel()

		remove := newRemoveRevisionCommand(nil, lookup("page"), "tarhche page")

		assert.Equal(t, "rm-revision", remove.Name())
		assert.Equal(t, "Remove one or more revisions of a page, which goes with its only one", remove.Description())
		assert.Equal(t, "tarhche page rm-revision [OPTIONS] CORRELATION_UUID/LANGUAGE_CODE REVISION [REVISION...]", remove.Usage())
	})

	t.Run("without a client", func(t *testing.T) {
		t.Parallel()

		noClient(t, func(cli *command.Cli) console.Command {
			return newRemoveRevisionCommand(cli, lookup("page"), "tarhche page")
		}, "c1/en", "1")
	})
}
