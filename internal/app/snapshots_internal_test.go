package app

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/Tarhche/cli/internal/workload/workloadtest"
)

func TestSnapshots(t *testing.T) {
	t.Parallel()

	const snapshotsPath = "/api/dashboard/my/workload/snapshots"

	kept := workloadtest.Snapshot("s-1", "before", "v-2", "lab")
	lab := workloadtest.VM("v-2", "lab", false, "running")

	t.Run("one is renamed", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, api: workloadtest.New().
			On(http.MethodGet, snapshotsPath, http.StatusOK, workloadtest.Page(kept)).
			On(http.MethodPatch, snapshotsPath+"/s-1", http.StatusOK, kept)})
		w.press("Snapshots")
		w.choose("What to do with before", "Rename")
		w.write("Name", "after")
		w.press("Rename", fluidui.AccessibilityButton)
		assert.JSONEq(t, `{"name":"after"}`, w.sent(http.MethodPatch, snapshotsPath+"/s-1").Body)
	})

	t.Run("one that is not ready cannot be restored", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, api: workloadtest.New().On(http.MethodGet, snapshotsPath, http.StatusOK, workloadtest.Page(kept.With("status.state", "taking")))})
		w.press("Snapshots")
		assert.Equal(t, []string{"Rename", "Delete"}, w.offers("What to do with before"))
	})

	t.Run("one is restored onto a VM of its kind, large enough", func(t *testing.T) {
		t.Parallel()

		small := workloadtest.VM("v-3", "tiny", false, "stopped").With("spec.resources.disk", 1<<30)
		w := open(t, estate{permissions: granted, api: workloadtest.New().
			On(http.MethodGet, snapshotsPath, http.StatusOK, workloadtest.Page(kept)).
			On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page(lab, small, workloadtest.VM("v-1", "shop", true, "running"))).
			On(http.MethodPost, vmsPath+"/v-2/restore", http.StatusAccepted, nil)})
		w.press("Snapshots")
		w.choose("What to do with before", "Restore onto a VM")
		assert.Equal(t, []string{"lab", "tiny: its disk is too small"}, w.offers("VM"))
		w.press("lab", fluidui.AccessibilityMenuItem)
		w.see("This replaces the VM's disk")
		w.press("Restore", fluidui.AccessibilityButton)
		assert.JSONEq(t, `{"snapshot_uuid":"s-1"}`, w.sent(http.MethodPost, vmsPath+"/v-2/restore").Body)
		w.see("The VM is being restored. It restarts once its disk is replaced.")
	})

	t.Run("a VM is made from one", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, size: tallSize, api: workloadtest.New().
			On(http.MethodGet, snapshotsPath, http.StatusOK, workloadtest.Page(kept)).
			On(http.MethodPost, snapshotsPath+"/s-1/vms", http.StatusCreated, lab).
			On(http.MethodGet, vmsPath+"/v-2", http.StatusOK, lab)})
		w.press("Snapshots")
		w.choose("What to do with before", "Restore as new VM")
		w.write("Name", "copy")
		w.until("the snapshot chosen", func() bool {
			return !w.mentions("An OCI image to boot.") && w.mentions("Its kind and image are the snapshot's")
		})
		w.press("Create", fluidui.AccessibilityButton)
		assert.JSONEq(t, `{"name":"copy","resources":{"cpus":1,"memory":134217728,"disk":1073741824},"ports":[],"network":{"ingress":"allow","egress":"allow"},
			"persistent_disk":true,"lifetime_seconds":0}`, w.sent(http.MethodPost, snapshotsPath+"/s-1/vms").Body)
	})

	t.Run("one is taken of a VM, and a VM restored to one", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, api: workloadtest.New().
			On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page(lab)).
			On(http.MethodGet, vmsPath+"/v-2", http.StatusOK, lab).
			On(http.MethodGet, snapshotsPath, http.StatusOK, workloadtest.Page(kept)).
			On(http.MethodPost, vmsPath+"/v-2/snapshots", http.StatusAccepted, kept).
			On(http.MethodPost, vmsPath+"/v-2/restore", http.StatusAccepted, nil)})
		w.press("VMs")
		w.press("lab")
		w.choose("What else to do with lab", "Take a snapshot")
		w.write("Name", "now")
		w.press("Take")
		assert.JSONEq(t, `{"name":"now"}`, w.sent(http.MethodPost, vmsPath+"/v-2/snapshots").Body)
		w.see("A snapshot of lab is being taken.")
		w.gone("Take")

		w.choose("What else to do with lab", "Restore a snapshot")
		w.choose("Snapshot", "before, 3 hours ago")
		w.press("Restore", fluidui.AccessibilityButton)
		w.sent(http.MethodPost, vmsPath+"/v-2/restore")
		w.see("lab is being restored.")
	})
}
