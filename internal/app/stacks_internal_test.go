package app

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/Tarhche/cli/internal/workload/workloadtest"
)

func TestStacks(t *testing.T) {
	t.Parallel()

	const (
		stacksPath = "/api/dashboard/my/workload/stacks"
		deployPath = "/api/dashboard/workload/stacks"
	)

	blog := workloadtest.Stack("k-1", "blog", "v-1", "shop")

	t.Run("one is opened, and its containers", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, api: workloadtest.New().
			On(http.MethodGet, stacksPath, http.StatusOK, workloadtest.Page(blog)).
			On(http.MethodGet, stacksPath+"/k-1", http.StatusOK, blog.With("status.state", "degraded").With("status.reason", "the database is not running")).
			On(http.MethodGet, vmsPath+"/v-1/containers/c-web", http.StatusOK, workloadtest.Container("c-web", "abc", "blog-a1b2_web", "running", "v-1", "shop"))})
		w.press("Stacks")
		w.press("blog")
		w.see("What is not running")
		w.see("The database is not running")
		w.press("blog-a1b2_web")
		w.see("nginx:1.27 · in shop")
	})

	t.Run("one is deleted from its page, which is left", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, api: workloadtest.New().
			On(http.MethodGet, stacksPath, http.StatusOK, workloadtest.Page(blog)).
			On(http.MethodGet, stacksPath+"/k-1", http.StatusOK, blog).
			On(http.MethodDelete, stacksPath+"/k-1", http.StatusNoContent, nil)})
		w.press("Stacks")
		w.press("blog")
		w.choose("What else to do with blog", "Delete")
		w.press("Delete", fluidui.AccessibilityButton)
		w.sent(http.MethodDelete, stacksPath+"/k-1")
		w.see("Services of a compose file, each a container of a Docker VM.")
	})

	t.Run("one is deployed from a compose file", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, size: tallSize, api: workloadtest.New().
			On(http.MethodGet, stacksPath, http.StatusOK, workloadtest.Page()).
			On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page()).
			On(http.MethodPost, deployPath, http.StatusUnprocessableEntity, workloadtest.Refused(map[string]string{"compose.services.web.image": "there is no such image"})).
			On(http.MethodPost, deployPath, http.StatusCreated, workloadtest.Object{"stack": blog, "vm": workloadtest.Object{"uuid": "v-9", "name": "fresh", "created": true}})})
		w.press("Stacks")
		w.press("Deploy stack", fluidui.AccessibilityButton)
		w.write("Name", "blog")
		w.write("Compose file", "services: {}")
		w.press("Deploy", fluidui.AccessibilityButton)
		w.see("There is no such image")

		var asked map[string]any
		require.NoError(t, json.Unmarshal([]byte(w.sent(http.MethodPost, deployPath).Body), &asked))
		assert.Equal(t, map[string]any{"name": "blog", "compose": "services: {}"}, asked)

		w.press("Deploy", fluidui.AccessibilityButton)
		w.see("blog is being deployed in a new Docker VM, fresh.")
	})
}
