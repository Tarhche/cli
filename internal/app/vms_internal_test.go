package app

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/Tarhche/cli/internal/workload/workloadtest"
)

// vmsPath is where the estate answers one's VMs.
const vmsPath = "/api/dashboard/my/workload/vms"

func TestVMs(t *testing.T) {
	t.Parallel()

	shop := workloadtest.VM("v-1", "shop", true, "running")
	lab := workloadtest.VM("v-2", "lab", false, "stopped")

	t.Run("each is offered what its state allows", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, api: workloadtest.New().On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page(shop, lab))})
		w.press("VMs")
		w.see("shop")

		assert.Equal(t, []string{"Stop", "Restart", "Delete"}, w.offers("What to do with shop"))
		w.press("Stop")
		w.press("Cancel")
		w.gone("Cancel")
		assert.Equal(t, []string{"Start", "Delete"}, w.offers("What to do with lab"))
	})

	t.Run("stopping one is asked about first", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, api: workloadtest.New().
			On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page(shop)).
			On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page(shop.With("status.state", "stopped"))).
			On(http.MethodPost, vmsPath+"/v-1/stop", http.StatusAccepted, nil)})
		w.press("VMs")
		w.choose("What to do with shop", "Stop")
		w.see(`Stop "shop"? Everything running in it stops with it.`)

		_, asked := w.api.Sent(http.MethodPost, vmsPath+"/v-1/stop")
		assert.False(t, asked, "not before it is confirmed")

		w.press("Stop")
		w.sent(http.MethodPost, vmsPath+"/v-1/stop")
		w.see("stopped")
	})

	t.Run("starting one that is refused says why", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, api: workloadtest.New().
			On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page(lab)).
			On(http.MethodPost, vmsPath+"/v-2/start", http.StatusUnprocessableEntity, workloadtest.Refused(map[string]string{"uuid": "no node has room for it"}))})
		w.press("VMs")
		w.choose("What to do with lab", "Start")

		w.reads("no node has room for it")
	})

	t.Run("what needs one can be deleted with it", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, api: workloadtest.New().
			On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page(shop)).
			On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page()).
			On(http.MethodGet, vmsPath+"/v-1/dependents", http.StatusOK, workloadtest.Object{"dependents": []workloadtest.Object{{"kind": "stack", "uuid": "s-1", "name": "blog", "recreates": true}}}).
			On(http.MethodDelete, vmsPath+"/v-1", http.StatusAccepted, workloadtest.Object{})})
		w.press("VMs")
		w.choose("What to do with shop", "Delete")
		w.see("stack blog, which makes it again unless it goes too")
		w.press("Delete what needs it too", fluidui.AccessibilityCheckbox)
		w.press("Delete", fluidui.AccessibilityButton)

		assert.Equal(t, "true", w.sent(http.MethodDelete, vmsPath+"/v-1").Query.Get("cascade"))
		w.see("No VMs yet")
	})

	t.Run("one is opened, and says what it is", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, api: workloadtest.New().
			On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page(shop)).
			On(http.MethodGet, vmsPath+"/v-1", http.StatusOK, shop)})
		w.press("VMs")
		w.press("shop")
		w.see("Docker VM · shop-x1y2")
		w.see("4 GiB, kept across restarts")

		w.device.On("OpenURL", "https://shop-x1y2-8080.workload.example").Return(nil).Once()
		w.press("https://shop-x1y2-8080.workload.example")
		w.did()

		w.press("Back")
		w.see("Machines a terminal is opened in, and Docker VMs containers and stacks run in.")
	})

	t.Run("nobody is offered what their roles do not let them do", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: []string{"self.workload.vms.index"}, api: workloadtest.New().On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page(shop))})
		w.press("VMs")
		w.see("shop")

		said := w.says()
		assert.NotContains(t, said, "Create VM")
		assert.NotContains(t, said, "What to do with shop")
		assert.NotContains(t, said, "Containers")
	})

	t.Run("why they could not be read is said, and they are read again", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, api: workloadtest.New().
			On(http.MethodGet, vmsPath, http.StatusInternalServerError, nil).
			On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page(shop))})
		w.press("VMs")
		w.see("Your VMs could not be read")
		w.press("Try again")
		w.see("shop")
	})
}

func TestCreateVM(t *testing.T) {
	t.Parallel()

	const createPath = "/api/dashboard/workload/vms"

	t.Run("a Docker VM starts with what one needs", func(t *testing.T) {
		t.Parallel()

		made := workloadtest.VM("v-9", "shop", true, "starting")
		w := open(t, estate{permissions: granted, size: tallSize, api: workloadtest.New().
			On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page()).
			On(http.MethodPost, createPath, http.StatusCreated, made).
			On(http.MethodGet, vmsPath+"/v-9", http.StatusOK, made)})
		w.press("VMs")
		w.press("Create VM")
		w.write("Name", " shop ")
		w.press("Docker VM")
		w.press("Create")

		assert.JSONEq(t, `{"name":"shop","kind":"docker","resources":{"cpus":1,"memory":536870912,"disk":4294967296},"ports":[80,443,8080],
			"network":{"ingress":"allow","egress":"allow"},"persistent_disk":true,"lifetime_seconds":0}`, w.sent(http.MethodPost, createPath).Body)
		w.see("Docker VM · shop-x1y2")
	})

	t.Run("what is refused is said beside its field", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, size: tallSize, api: workloadtest.New().
			On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page()).
			On(http.MethodPost, createPath, http.StatusUnprocessableEntity, workloadtest.Refused(map[string]string{"resources.memory": "at least 128 MiB", "node": "none is free"}))})
		w.press("VMs")
		w.press("Create VM")
		w.write("Memory, in MiB", "64")
		w.press("Create")

		w.see("At least 128 MiB")
		w.reads("none is free")
	})
}
