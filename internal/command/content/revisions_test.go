package content

import (
	"net/http"
	"testing"

	"github.com/danceable/console"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tarhche/cli/internal/command"
)

func TestRevisionsCommand(t *testing.T) {
	t.Parallel()

	revisions := func() *fakeAPI {
		return newFakeAPI(map[string][]reply{
			"GET /api/dashboard/my/pages/c1/en/revisions?page=1": answer(`{"items":[{"revision":3,"pattern":"/hello","title":"Hello","published_at":"","created_at":"","latest":true,"published":false}],"pagination":{"total_pages":2,"current_page":1}}`),
			"GET /api/dashboard/my/pages/c1/en/revisions?page=2": answer(`{"items":[{"revision":1,"pattern":"/hi","title":"Hi","published_at":"","created_at":"","latest":false,"published":true}],"pagination":{"total_pages":2,"current_page":2}}`),
			"GET /api/dashboard/pages/c1/en/revisions":           answer(`{"items":[],"pagination":{"total_pages":1,"current_page":1}}`),
		})
	}

	t.Run("every one of one's own page", func(t *testing.T) {
		t.Parallel()

		api := revisions()
		h := harness(t, api)

		status := h.Run(newRevisionsCommand(h.Cli, lookup("page"), "tarhche page"), "c1/en")

		require.Equal(t, console.ExitSuccess, status, h.Err.String())
		assert.Equal(t, []string{"GET /api/dashboard/my/pages/c1/en/revisions?page=1", "GET /api/dashboard/my/pages/c1/en/revisions?page=2"}, api.routes())
		assert.Equal(t, ""+
			"REVISION   LATEST    TITLE     PATH      PUBLISHED   CREATED\n"+
			"3          yes       Hello     /hello                \n"+
			"1                    Hi        /hi                   \n", h.Out.String())
	})

	t.Run("of one of everybody's pages", func(t *testing.T) {
		t.Parallel()

		api := revisions()
		h := harness(t, api)

		require.Equal(t, console.ExitSuccess, h.Run(newRevisionsCommand(h.Cli, lookup("page"), "tarhche page"), "-A", "c1/en"), h.Err.String())
		assert.Equal(t, []string{"GET /api/dashboard/pages/c1/en/revisions?page=1"}, api.routes())
	})

	t.Run("the numbers of a page of them", func(t *testing.T) {
		t.Parallel()

		h := harness(t, revisions())

		require.Equal(t, console.ExitSuccess, h.Run(newRevisionsCommand(h.Cli, lookup("page"), "tarhche page"), "--page", "2", "-q", "c1/en"), h.Err.String())
		assert.Equal(t, "1\n", h.Out.String())
	})

	for _, args := range [][]string{{"c9/en"}, {"--page", "1", "c9/en"}} {
		t.Run("of a page that is not there", func(t *testing.T) {
			t.Parallel()

			h := harness(t, newFakeAPI(nil))

			assert.Equal(t, console.ExitFailure, h.Run(newRevisionsCommand(h.Cli, lookup("page"), "tarhche page"), args...))
			assert.Equal(t, "Error: no such page: c9/en\n", h.Err.String())
		})
	}

	t.Run("an answer that holds no objects", func(t *testing.T) {
		t.Parallel()

		h := harness(t, newFakeAPI(map[string][]reply{"GET /api/dashboard/my/pages/c1/en/revisions": answered(http.StatusOK, `{"items":"none"}`)}))

		assert.Equal(t, console.ExitFailure, h.Run(newRevisionsCommand(h.Cli, lookup("page"), "tarhche page"), "c1/en"))
	})

	for name, args := range map[string][]string{"no page": nil, "a key it is not": {"c1"}, "two pages": {"c1/en", "c1/fa"}} {
		t.Run(name+" is a usage error", func(t *testing.T) {
			t.Parallel()

			h := harness(t, nil)

			assert.Equal(t, console.ExitUsageError, h.Run(newRevisionsCommand(h.Cli, lookup("page"), "tarhche page"), args...))
		})
	}

	t.Run("its name and what it does", func(t *testing.T) {
		t.Parallel()

		revisions := newRevisionsCommand(nil, lookup("page"), "tarhche page")

		assert.Equal(t, "revisions", revisions.Name())
		assert.Equal(t, "List the revisions of a page", revisions.Description())
		assert.Equal(t, "tarhche page revisions [OPTIONS] CORRELATION_UUID/LANGUAGE_CODE", revisions.Usage())
	})

	t.Run("without a client", func(t *testing.T) {
		t.Parallel()

		noClient(t, func(cli *command.Cli) console.Command {
			return newRevisionsCommand(cli, lookup("page"), "tarhche page")
		}, "c1/en")
	})
}
