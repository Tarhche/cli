package app

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/Tarhche/cli/internal/workload/workloadtest"
)

// containersPath is where the estate answers one's containers.
const containersPath = "/api/dashboard/my/workload/containers"

func TestContainers(t *testing.T) {
	t.Parallel()

	proxy := workloadtest.Container("c-1", "abc123", "proxy", "running", "v-1", "shop")
	proxyPath := vmsPath + "/v-1/containers/c-1"

	t.Run("each says what it runs, and is offered what its state allows", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, api: workloadtest.New().On(http.MethodGet, containersPath, http.StatusOK, workloadtest.Items(proxy))})
		w.press("Containers")
		w.see("proxy")
		w.see("8080->80/tcp")
		w.see("shop")
		assert.Equal(t, []string{"Stop", "Restart", "Delete"}, w.offers("What to do with proxy"))
	})

	t.Run("one that runs is deleted when that is meant", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, api: workloadtest.New().
			On(http.MethodGet, containersPath, http.StatusOK, workloadtest.Items(proxy)).
			On(http.MethodGet, containersPath, http.StatusOK, workloadtest.Items()).
			On(http.MethodDelete, proxyPath, http.StatusNoContent, nil)})
		w.press("Containers")
		w.choose("What to do with proxy", "Delete")
		w.press("Delete it though it runs", fluidui.AccessibilityCheckbox)
		w.press("Delete", fluidui.AccessibilityButton)

		assert.Equal(t, "true", w.sent(http.MethodDelete, proxyPath).Query.Get("force"))
		w.see("No containers yet")
	})

	t.Run("one is opened, and says all that is known of it", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, api: workloadtest.New().
			On(http.MethodGet, containersPath, http.StatusOK, workloadtest.Items(proxy)).
			On(http.MethodGet, proxyPath, http.StatusOK, proxy.With("status.failure", workloadtest.Object{"code": "exited", "message": "it was killed"}))})
		w.press("Containers")
		w.press("proxy")
		w.see("nginx:1.27 · in shop")
		w.see("/docker-entrypoint.sh nginx -g 'daemon off;'")
		w.see("exited: it was killed")
		w.see("Everything Docker says about it")
	})

	t.Run("what it uses is shown", func(t *testing.T) {
		t.Parallel()

		at := time.Now().UTC()
		w := open(t, estate{permissions: granted, api: workloadtest.New().
			On(http.MethodGet, containersPath, http.StatusOK, workloadtest.Items(proxy)).
			On(http.MethodGet, proxyPath, http.StatusOK, proxy).
			On(http.MethodGet, proxyPath+"/stats", http.StatusOK, workloadtest.Object{"cpu_percent": 12.5, "memory_used": 128 << 20, "memory_limit": 512 << 20, "sampled_at": at}).
			On(http.MethodGet, proxyPath+"/usage", http.StatusOK, workloadtest.Object{"step": 60, "points": []workloadtest.Object{{"at": at, "cpu_percent": 10, "memory_used": 1 << 20, "memory_limit": 2 << 20}}})})
		w.press("Containers")
		w.press("proxy")
		w.press("Stats", fluidui.AccessibilityTab)
		w.see("12.5%")
		w.see("128 MiB of 512 MiB")
	})
}

func TestRunContainer(t *testing.T) {
	t.Parallel()

	const runPath = "/api/dashboard/workload/containers"

	form := func(t *testing.T, api *workloadtest.API) *viewer {
		t.Helper()

		w := open(t, estate{permissions: granted, size: tallSize, api: api.
			On(http.MethodGet, containersPath, http.StatusOK, workloadtest.Items()).
			On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page(workloadtest.VM("v-1", "shop", true, "running")))})
		w.press("Containers")
		w.press("Run container", fluidui.AccessibilityButton)
		w.write("Image", "nginx:1.27")

		return w
	}

	t.Run("one runs in a new Docker VM, with what it is given", func(t *testing.T) {
		t.Parallel()

		made := workloadtest.Container("c-1", "abc123", "proxy", "running", "v-9", "edge")
		w := form(t, workloadtest.New().
			On(http.MethodPost, runPath, http.StatusCreated, workloadtest.Object{"container": made, "vm": workloadtest.Object{"uuid": "v-9", "name": "edge", "created": true}}).
			On(http.MethodGet, vmsPath+"/v-9/containers/c-1", http.StatusOK, made))
		w.write("Name of the new Docker VM", "edge")
		w.write("Name", "proxy")
		w.write("Command", `nginx -g "daemon off;"`)
		w.write("Environment", "A=1")
		w.press("Publish a port")
		w.write("Container port", "80")
		w.write("VM port", "8080")
		w.write("Memory, in MiB", "64")
		w.press("Run", fluidui.AccessibilityButton)

		assert.JSONEq(t, `{"vm":{"name":"edge"},"image":"nginx:1.27","name":"proxy","command":["nginx","-g","daemon off;"],"env":["A=1"],
			"ports":[{"container_port":80,"host_port":8080,"protocol":"tcp"}],"memory":67108864}`, w.sent(http.MethodPost, runPath).Body)
		w.see("nginx:1.27 · in edge")
	})

	t.Run("one runs in a Docker VM one has", func(t *testing.T) {
		t.Parallel()

		w := form(t, workloadtest.New().On(http.MethodPost, runPath, http.StatusUnprocessableEntity, workloadtest.Refused(map[string]string{"command.0": "there is no such command"})))
		w.press("A Docker VM of mine")
		w.choose("Docker VM", "shop (running)")
		w.press("Run", fluidui.AccessibilityButton)

		assert.JSONEq(t, `{"vm_uuid":"v-1","image":"nginx:1.27"}`, w.sent(http.MethodPost, runPath).Body)
		w.see("There is no such command")
	})

	t.Run("a port added is taken away again", func(t *testing.T) {
		t.Parallel()

		w := form(t, workloadtest.New())
		w.press("Publish a port")
		w.press("Remove the port")
		w.gone("Container port")
	})
}
