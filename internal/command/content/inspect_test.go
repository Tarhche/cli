package content

import (
	"net/http"
	"testing"

	"github.com/danceable/console"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tarhche/cli/internal/command"
)

func TestInspectCommand(t *testing.T) {
	t.Parallel()

	const page = `{"title":"Hello","view_count":31536000,"language_code":"en","correlation_uuid":"c1"}`

	pages := func() *fakeAPI {
		return newFakeAPI(map[string][]reply{
			"GET /api/dashboard/my/pages/c1/en": answer(page),
			"GET /api/dashboard/pages/c1/fa":    answer(`{"title":"سلام <b>","language_code":"fa","correlation_uuid":"c1"}`),
			"GET /api/dashboard/my/pages/c3/en": answered(http.StatusInternalServerError, ""),
			"GET /api/dashboard/my/pages/c4/en": answered(http.StatusOK, ""),
		})
	}

	t.Run("one's own by default, as an indented array, its fields in the order they came", func(t *testing.T) {
		t.Parallel()

		api := pages()
		h := harness(t, api)

		status := h.Run(newInspectCommand(h.Cli, lookup("page"), "tarhche page"), "c1/en")

		require.Equal(t, console.ExitSuccess, status, h.Err.String())
		assert.Equal(t, []string{"GET /api/dashboard/my/pages/c1/en"}, api.routes())
		assert.Equal(t, "[\n    {\n        \"title\": \"Hello\",\n        \"view_count\": 31536000,\n        \"language_code\": \"en\",\n        \"correlation_uuid\": \"c1\"\n    }\n]\n", h.Out.String())
	})

	t.Run("everybody's when asked", func(t *testing.T) {
		t.Parallel()

		api := pages()
		h := harness(t, api)

		status := h.Run(newInspectCommand(h.Cli, lookup("page"), "tarhche page"), "-A", "--format", "{{.title}}", "c1/fa")

		require.Equal(t, console.ExitSuccess, status, h.Err.String())
		assert.Equal(t, []string{"GET /api/dashboard/pages/c1/fa"}, api.routes())
		assert.Equal(t, "سلام <b>\n", h.Out.String())
	})

	t.Run("as it was at a revision", func(t *testing.T) {
		t.Parallel()

		api := newFakeAPI(map[string][]reply{"GET /api/dashboard/my/pages/c1/en?revision=3": answer(page)})
		h := harness(t, api)

		status := h.Run(newInspectCommand(h.Cli, lookup("page"), "tarhche page"), "--revision", "3", "--format", "{{.title}}", "c1/en")

		require.Equal(t, console.ExitSuccess, status, h.Err.String())
		assert.Equal(t, "Hello\n", h.Out.String())
	})

	t.Run("no revision of what keeps none", func(t *testing.T) {
		t.Parallel()

		h := harness(t, nil)

		assert.Equal(t, console.ExitUsageError, h.Run(newInspectCommand(h.Cli, lookup("element"), "tarhche element"), "--revision", "3", "e1/en"))
	})

	t.Run("in the language its key says, where its route does not", func(t *testing.T) {
		t.Parallel()

		api := newFakeAPI(map[string][]reply{"GET /api/exams/x1": answer(`{"title":"Go"}`)})
		h := harness(t, api)

		status := h.Run(newInspectCommand(h.Cli, lookup("attendable-exam"), "tarhche attendable-exam"), "--format", "{{.title}}", "x1/fa")

		require.Equal(t, console.ExitSuccess, status, h.Err.String())
		assert.Equal(t, "fa", api.requests()[0].Header.Get("X-Language-Code"))
	})

	t.Run("each as JSON on a line", func(t *testing.T) {
		t.Parallel()

		h := harness(t, pages())

		status := h.Run(newInspectCommand(h.Cli, lookup("page"), "tarhche page"), "-f", "json", "c1/en", "c1/en")

		require.Equal(t, console.ExitSuccess, status, h.Err.String())
		assert.Equal(t, page+"\n"+page+"\n", h.Out.String())
	})

	t.Run("what was found, and an error for what was not", func(t *testing.T) {
		t.Parallel()

		h := harness(t, pages())

		status := h.Run(newInspectCommand(h.Cli, lookup("page"), "tarhche page"), "c2/en", "c1/en", "c3/en")

		assert.Equal(t, console.ExitFailure, status)
		assert.Contains(t, h.Out.String(), `"correlation_uuid": "c1"`)
		assert.Contains(t, h.Err.String(), "no such page: c2/en")
		assert.Contains(t, h.Err.String(), "c3/en: internal server error")
	})

	t.Run("nothing found is an empty array", func(t *testing.T) {
		t.Parallel()

		h := harness(t, pages())

		status := h.Run(newInspectCommand(h.Cli, lookup("page"), "tarhche page"), "c2/en")

		assert.Equal(t, console.ExitFailure, status)
		assert.Equal(t, "[]\n", h.Out.String())
	})

	t.Run("an empty answer is null", func(t *testing.T) {
		t.Parallel()

		h := harness(t, pages())

		status := h.Run(newInspectCommand(h.Cli, lookup("page"), "tarhche page"), "c4/en")

		require.Equal(t, console.ExitSuccess, status, h.Err.String())
		assert.Equal(t, "[\n    null\n]\n", h.Out.String())
	})

	t.Run("a template that cannot be parsed", func(t *testing.T) {
		t.Parallel()

		h := harness(t, pages())

		status := h.Run(newInspectCommand(h.Cli, lookup("page"), "tarhche page"), "-f", "{{", "c1/en")

		assert.Equal(t, console.ExitFailure, status)
		assert.Contains(t, h.Err.String(), "parsing the format")
	})

	t.Run("no choice of whose where one audience is served", func(t *testing.T) {
		t.Parallel()

		api := newFakeAPI(map[string][]reply{"GET /api/dashboard/languages/en": answer(`{"code":"en"}`)})
		h := harness(t, api)

		assert.Equal(t, console.ExitUsageError, h.Run(newInspectCommand(h.Cli, lookup("language"), "tarhche language"), "-A", "en"))
		assert.Equal(t, console.ExitSuccess, h.Run(newInspectCommand(h.Cli, lookup("language"), "tarhche language"), "en"))
		assert.Equal(t, []string{"GET /api/dashboard/languages/en"}, api.routes())
	})

	t.Run("its name and what it does", func(t *testing.T) {
		t.Parallel()

		inspect := newInspectCommand(nil, lookup("page"), "tarhche page")

		assert.Equal(t, "inspect", inspect.Name())
		assert.Equal(t, "Display detailed information on one or more pages", inspect.Description())
		assert.Equal(t, "tarhche page inspect [OPTIONS] CORRELATION_UUID/LANGUAGE_CODE [CORRELATION_UUID/LANGUAGE_CODE...]", inspect.Usage())
	})

	for name, args := range map[string][]string{
		"no key":            nil,
		"a key it is not":   {"c1"},
		"a key of dot dots": {"../en"},
	} {
		t.Run(name+" is a usage error", func(t *testing.T) {
			t.Parallel()

			api := newFakeAPI(nil)
			h := harness(t, api)

			status := h.Run(newInspectCommand(h.Cli, lookup("page"), "tarhche page"), args...)

			assert.Equal(t, console.ExitUsageError, status)
			assert.Empty(t, api.routes())
		})
	}

	t.Run("without a client", func(t *testing.T) {
		t.Parallel()

		noClient(t, func(cli *command.Cli) console.Command {
			return newInspectCommand(cli, lookup("page"), "tarhche page")
		}, "c1/en")
	})
}
