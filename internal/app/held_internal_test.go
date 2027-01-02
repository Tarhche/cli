package app

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/Tarhche/cli/internal/workload/workloadtest"
)

func TestHeld(t *testing.T) {
	t.Parallel()

	// A Docker VM that runs is chosen over one that does not.
	vms := workloadtest.Page(workloadtest.VM("v-0", "old", true, "stopped"), workloadtest.VM("v-1", "shop", true, "running"), workloadtest.VM("v-2", "lab", false, "running"))

	on := func(api *workloadtest.API) estate {
		return estate{permissions: granted, api: api.On(http.MethodGet, vmsPath, http.StatusOK, vms)}
	}

	t.Run("images are pulled and deleted", func(t *testing.T) {
		t.Parallel()

		images := vmsPath + "/v-1/images"
		w := open(t, on(workloadtest.New().
			On(http.MethodGet, images, http.StatusOK, workloadtest.Items(workloadtest.Image("i-1", "sha256:0123456789abcdef", "nginx:1.27"))).
			On(http.MethodPost, images, http.StatusAccepted, workloadtest.Image("i-2", "sha256:fedcba", "redis:8")).
			On(http.MethodDelete, images+"/i-1", http.StatusNoContent, nil)))
		w.press("Images")
		w.see("nginx:1.27")
		w.see("in use")
		w.write("Image to pull", " redis:8 ")
		w.press("Pull")
		assert.JSONEq(t, `{"reference":"redis:8"}`, w.sent(http.MethodPost, images).Body)

		w.choose("What to do with nginx:1.27", "Delete")
		w.press("Delete it though a container uses it", fluidui.AccessibilityCheckbox)
		w.press("Delete", fluidui.AccessibilityButton)
		assert.Equal(t, "true", w.sent(http.MethodDelete, images+"/i-1").Query.Get("force"))
	})

	t.Run("volumes are created, and deleted with what needs them", func(t *testing.T) {
		t.Parallel()

		volumes := vmsPath + "/v-1/volumes"
		w := open(t, on(workloadtest.New().
			On(http.MethodGet, volumes, http.StatusOK, workloadtest.Items(workloadtest.Volume("o-1", "data"))).
			On(http.MethodPost, volumes, http.StatusUnprocessableEntity, workloadtest.Refused(map[string]string{"name": "there is one of this name"})).
			On(http.MethodGet, volumes+"/data/dependents", http.StatusOK, workloadtest.Object{"dependents": []workloadtest.Object{}}).
			On(http.MethodDelete, volumes+"/data", http.StatusOK, workloadtest.Object{})))
		w.press("Volumes")
		w.see("data")
		w.write("Volume to create", "data")
		w.press("Create")
		w.see("There is one of this name")

		w.choose("What to do with data", "Delete")
		w.press("Delete", fluidui.AccessibilityButton)
		w.sent(http.MethodDelete, volumes+"/data")
	})

	t.Run("Docker's own networks are not anybody's to delete", func(t *testing.T) {
		t.Parallel()

		networks := vmsPath + "/v-1/networks"
		w := open(t, on(workloadtest.New().
			On(http.MethodGet, networks, http.StatusOK, workloadtest.Items(workloadtest.Network("", "n-0", "bridge"), workloadtest.Network("n-1", "n-1", "backend"))).
			On(http.MethodPost, networks, http.StatusCreated, workloadtest.Network("n-2", "n-2", "inside"))))
		w.press("Networks")
		w.see("Docker's own")

		said := w.says()
		assert.Contains(t, said, "What to do with backend")
		assert.NotContains(t, said, "What to do with bridge")

		w.write("Network to create", "inside")
		w.press("Internal", fluidui.AccessibilitySwitch)
		w.press("Create")
		assert.JSONEq(t, `{"name":"inside","internal":true}`, w.sent(http.MethodPost, networks).Body)
	})

	t.Run("without a Docker VM there is nothing to show", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, api: workloadtest.New().On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page())})
		w.press("Images")
		w.until("no Docker VM", func() bool {
			_, asked := w.api.Sent(http.MethodGet, vmsPath)

			return asked
		})
		assert.NotContains(t, w.says(), "No images")
	})
}
