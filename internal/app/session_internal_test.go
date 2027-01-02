package app

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	accesspkg "github.com/Tarhche/cli/internal/access"
	"github.com/Tarhche/cli/internal/desktop"
	"github.com/Tarhche/cli/internal/workload"
	"github.com/Tarhche/cli/internal/workload/workloadtest"
)

func TestSessionRules(t *testing.T) {
	t.Parallel()

	const vms, files = "self.workload.vms.index", "self.files.index"

	// saying is an API whose roles say each of answers in turn.
	saying := func(answers ...[]accesspkg.Statement) *workloadtest.API {
		api := workloadtest.New()
		for _, statements := range answers {
			api.On(http.MethodGet, accesspkg.StatementsPath, http.StatusOK, workloadtest.Object{"items": []any{}, "statements": statements})
		}

		return api
	}

	// asked is how often the roles were asked what they say.
	asked := func(w *viewer) int {
		times := 0

		for _, route := range w.api.Routes() {
			if route == "GET "+accesspkg.StatementsPath {
				times++
			}
		}

		return times
	}

	may := func(w *viewer, page string) bool { return w.session.access.Get().allows(view{page: page}) }

	restarts := func(w *viewer, uuid string) bool {
		vm := workload.VMManifest{}
		vm.Metadata.UUID = uuid

		return w.session.access.Get().abilities.VM(vm, true).Restart.Open()
	}

	t.Run("what the roles say is asked with the session, and not every time what the token says is looked at", func(t *testing.T) {
		t.Parallel()

		w := closed(t, estate{permissions: []string{vms}})
		w.session.read(t.Context())
		assert.Equal(t, stageApp, w.session.stage.Get())
		assert.True(t, may(w, pageVMs))
		assert.False(t, may(w, pageFiles))

		w.session.recheck(t.Context())
		w.session.recheck(t.Context())
		assert.Equal(t, 1, asked(w))
	})

	t.Run("it is asked again once the token says something else", func(t *testing.T) {
		t.Parallel()

		w := closed(t, estate{permissions: []string{vms}, api: saying(statementsOf(vms), statementsOf(vms, files))})
		w.session.read(t.Context())
		w.grants(vms, files)
		w.session.recheck(t.Context())

		assert.Equal(t, 2, asked(w))
		assert.True(t, may(w, pageFiles))
	})

	t.Run("it is asked again after a while, as the token does not say what is allowed on single things", func(t *testing.T) {
		t.Parallel()

		refusing := append(statementsOf(vms, "self.workload.vms.manage"), accesspkg.Statement{Effect: "disallow", Action: "self.workload.vms.manage", Resources: []string{"v-1"}})
		w := closed(t, estate{permissions: []string{vms, "self.workload.vms.manage"}, api: saying(statementsOf(vms, "self.workload.vms.manage"), refusing)})
		w.session.read(t.Context())
		assert.True(t, restarts(w, "v-1"))

		w.session.ruled = time.Now().Add(-rulesPoll)
		w.session.recheck(t.Context())
		assert.Equal(t, 2, asked(w))
		assert.False(t, restarts(w, "v-1"))
		assert.True(t, restarts(w, "v-2"))
	})

	t.Run("it is asked again once the estate refused what it was thought to allow", func(t *testing.T) {
		t.Parallel()

		w := closed(t, estate{permissions: []string{vms}})
		w.session.read(t.Context())
		assert.False(t, w.session.over(desktop.Failure{Denied: true}))
		assert.Len(t, w.session.refusals, 1)
		assert.False(t, w.session.over(desktop.Failure{}))
		assert.False(t, w.session.over(desktop.Failure{Denied: true}), "however often it refuses")
		assert.Len(t, w.session.refusals, 1)

		w.session.doubted = true
		w.session.recheck(t.Context())
		w.session.recheck(t.Context())
		assert.Equal(t, 2, asked(w))
	})

	t.Run("it goes on being what it was while it cannot be read, unless the token says something else", func(t *testing.T) {
		t.Parallel()

		refusing := []accesspkg.Statement{
			{Effect: "allow", Action: vms, Resources: []string{"*"}}, {Effect: "allow", Action: "self.workload.vms.manage", Resources: []string{"v-1"}},
		}

		api := saying(refusing).On(http.MethodGet, accesspkg.StatementsPath, http.StatusBadGateway, nil).On(http.MethodGet, accesspkg.StatementsPath, http.StatusBadGateway, nil)
		w := closed(t, estate{permissions: []string{vms, "self.workload.vms.manage"}, api: api})
		w.session.read(t.Context())

		w.session.doubted = true
		w.session.recheck(t.Context())
		assert.Equal(t, 2, asked(w))
		assert.Equal(t, stageApp, w.session.stage.Get())
		assert.True(t, restarts(w, "v-1"))
		assert.False(t, restarts(w, "v-2"))

		w.grants(vms, files, "self.workload.vms.manage")
		w.session.recheck(t.Context())
		assert.Equal(t, 3, asked(w))
		assert.True(t, may(w, pageFiles))
		assert.True(t, restarts(w, "v-2"), "the token says it is allowed on something, and nothing says on what")
	})
}
