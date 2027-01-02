package access

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tarhche/cli/internal/api"
	"github.com/Tarhche/cli/internal/stream"
	"github.com/Tarhche/cli/internal/workload"
)

func TestStatementsOf(t *testing.T) {
	t.Parallel()

	read := func(t *testing.T, status int, answer string) ([]Statement, error) {
		t.Helper()

		server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			assert.Equal(t, StatementsPath, r.URL.Path)
			rw.WriteHeader(status)
			_, _ = io.WriteString(rw, answer)
		}))
		t.Cleanup(server.Close)

		client, err := api.New(server.URL)
		require.NoError(t, err)

		return StatementsOf(context.Background(), client)
	}

	t.Run("what the roles say, in the same order however it is answered", func(t *testing.T) {
		t.Parallel()

		one, oneErr := read(t, http.StatusOK, `{"items":[{"title":"Editor"}],"statements":[{"effect":"allow","action":"pages.show","resources":["*"]},{"effect":"allow","action":"pages.delete","resources":["p-1"]}]}`)
		other, otherErr := read(t, http.StatusOK, `{"statements":[{"effect":"allow","action":"pages.delete","resources":["p-1"]},{"effect":"allow","action":"pages.show","resources":["*"]}]}`)

		require.NoError(t, oneErr)
		require.NoError(t, otherErr)
		assert.Len(t, one, 2)
		assert.Equal(t, one, other)
	})

	t.Run("roles that say nothing say so, which is not the same as unread", func(t *testing.T) {
		t.Parallel()

		statements, err := read(t, http.StatusOK, `{"items":[]}`)

		require.NoError(t, err)
		assert.NotNil(t, statements)
		assert.Empty(t, statements)
	})

	t.Run("what cannot be read is an error", func(t *testing.T) {
		t.Parallel()

		statements, err := read(t, http.StatusInternalServerError, ``)

		assert.Error(t, err)
		assert.Nil(t, statements)
	})
}

func TestAccess(t *testing.T) {
	t.Parallel()

	statement := func(effect, action string, records ...string) Statement {
		return Statement{Effect: effect, Action: action, Resources: records}
	}

	cases := []struct {
		name       string
		statements []Statement
		record     string
		on         bool
		somewhere  bool
	}{
		{name: "nothing said", statements: []Statement{}, record: "p-1"},
		{name: "allowed everywhere", statements: []Statement{statement("allow", "pages.show", "*")}, record: "p-1", on: true, somewhere: true},
		{name: "every action allowed", statements: []Statement{statement("allow", "*", "*")}, record: "p-1", on: true, somewhere: true},
		{name: "another action allowed", statements: []Statement{statement("allow", "pages.update", "*")}, record: "p-1"},
		{name: "an action of nothing", statements: []Statement{statement("allow", "", "*")}, record: "p-1"},
		{name: "allowed on it", statements: []Statement{statement("allow", "pages.show", "p-1")}, record: "p-1", on: true, somewhere: true},
		{name: "allowed on another", statements: []Statement{statement("allow", "pages.show", "p-2")}, record: "p-1", somewhere: true},
		{name: "allowed on one, asked of none", statements: []Statement{statement("allow", "pages.show", "p-1")}, somewhere: true},
		{name: "allowed on nothing named, asked of none", statements: []Statement{statement("allow", "pages.show", "")}, somewhere: true},
		{name: "disallowed on it, whatever allows it", statements: []Statement{statement("allow", "*", "*"), statement("disallow", "pages.show", "p-1")}, record: "p-1", somewhere: true},
		{name: "disallowed on another", statements: []Statement{statement("disallow", "pages.show", "p-2"), statement("allow", "*", "*")}, record: "p-1", on: true, somewhere: true},
		{name: "disallowed everywhere, allowed on it", statements: []Statement{statement("allow", "pages.show", "p-1"), statement("disallow", "pages.show", "*")}, record: "p-1"},
		{name: "an effect nobody knows disallows", statements: []Statement{statement("allow", "*", "*"), statement("maybe", "*", "*")}, record: "p-1"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			may := Access{Granted: Granted{"pages.show"}, Statements: c.statements}

			assert.Equal(t, c.on, may.On("pages.show", c.record))
			assert.Equal(t, c.somewhere, may.Somewhere("pages.show"))
		})
	}

	t.Run("the token says alone while the roles could not be read", func(t *testing.T) {
		t.Parallel()

		may := Access{Granted: Granted{"pages.show"}}

		assert.True(t, may.On("pages.show", "p-1"))
		assert.True(t, may.Somewhere("pages.show"))
		assert.False(t, may.On("pages.delete", "p-1"))
		assert.False(t, may.Somewhere("pages.delete"))
	})

	t.Run("a route is allowed on the record its path or its body names", func(t *testing.T) {
		t.Parallel()

		may := Access{Statements: []Statement{
			statement("allow", "pages.index", "p-1"), statement("allow", "pages.show", "p-1"), statement("allow", "pages.update", "p-1"), statement("allow", "users.index", "*"),
		}}

		assert.True(t, may.Allows(http.MethodGet, "/api/dashboard/pages/p-1/en", nil))
		assert.False(t, may.Allows(http.MethodGet, "/api/dashboard/pages/p-2/en", nil))
		assert.True(t, may.Allows(http.MethodGet, "/api/dashboard/pages/{correlation_uuid}/{language_code}", nil), "some page")
		assert.True(t, may.Allows(http.MethodPut, "/api/dashboard/pages", map[string]any{"correlation_uuid": "p-1"}))
		assert.False(t, may.Allows(http.MethodPut, "/api/dashboard/pages", map[string]any{"correlation_uuid": "p-2"}))
		assert.True(t, may.Allows(http.MethodPut, "/api/dashboard/pages", nil), "some page")
		assert.False(t, may.Allows(http.MethodGet, "/api/dashboard/pages", nil), "a listing is of no one page")
		assert.True(t, may.Allows(http.MethodGet, "/api/dashboard/users", nil))
		assert.True(t, may.Allows(http.MethodGet, "/api/dashboard/profile", nil), "whoever is signed in")
		assert.True(t, may.Allows(http.MethodGet, "/api/home", nil), "nobody needs a session for it")
	})

	t.Run("a stream of one's own vm is under its self permission, and of anybody's under the anybody's", func(t *testing.T) {
		t.Parallel()

		owner := Access{Statements: []Statement{statement("allow", "self.workload.vms.exec", "v-1")}}
		administrator := Access{Statements: []Statement{statement("allow", "workload.vms.exec", "*")}}

		assert.True(t, owner.AllowsStream(stream.ActionExec, workload.Mine, "v-1"))
		assert.False(t, owner.AllowsStream(stream.ActionExec, workload.Mine, "v-2"))
		assert.True(t, owner.AllowsStream(stream.ActionExec, workload.Mine, ""), "some vm")
		assert.False(t, owner.AllowsStream(stream.ActionExec, workload.Everyone, "v-1"))
		assert.True(t, administrator.AllowsStream(stream.ActionExec, workload.Everyone, "v-1"))
		assert.False(t, administrator.AllowsStream(stream.ActionAttach, workload.Everyone, ""))
		assert.True(t, administrator.AllowsStream("logs", workload.Everyone, "v-1"), "an action of no vm's")
	})
}
