package app

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/wailsapp/wails/v3/pkg/fluidui"

	accesspkg "github.com/Tarhche/cli/internal/access"
	"github.com/Tarhche/cli/internal/desktop"
	"github.com/Tarhche/cli/internal/workload"
	"github.com/Tarhche/cli/internal/workload/workloadtest"
)

// The routes of everybody's workload.
const (
	everyonesVMs        = "/api/dashboard/workload/vms"
	everyonesContainers = "/api/dashboard/workload/containers"
	everyonesSnapshots  = "/api/dashboard/workload/snapshots"
	everyonesStacks     = "/api/dashboard/workload/stacks"
)

// managing are what somebody who manages everybody's workload, and has none
// of the permissions of one's own, is allowed.
var managing = []string{
	"workload.vms.index", "workload.vms.show", "workload.vms.manage", "workload.vms.delete", "workload.vms.logs",
	"workload.containers.index", "workload.containers.show", "workload.containers.manage", "workload.containers.delete", "workload.containers.create",
	"workload.stacks.index", "workload.stacks.show", "workload.stacks.manage", "workload.stacks.delete",
	"workload.snapshots.index", "workload.snapshots.update", "workload.snapshots.delete", "workload.snapshots.restore",
}

// of is a thing of the workload that is somebody else's, called name.
func of(thing workloadtest.Object, uuid, name string) workloadtest.Object {
	return thing.With("metadata.owner_uuid", uuid).With("owner", workloadtest.Object{"uuid": uuid, "name": name})
}

func TestEverybodys(t *testing.T) {
	t.Parallel()

	mine := workloadtest.VM("v-1", "shop", true, "running")
	theirs := of(workloadtest.VM("v-2", "forum", true, "running"), "u-2", "Grace Example")

	t.Run("whoever may list both goes from one's own to everybody's", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: append([]string{"workload.vms.index", "workload.vms.manage"}, granted...), api: workloadtest.New().
			On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page(mine)).
			On(http.MethodGet, everyonesVMs, http.StatusOK, workloadtest.Page(mine, theirs)).
			On(http.MethodPost, vmsPath+"/v-1/restart", http.StatusAccepted, nil).
			On(http.MethodPost, everyonesVMs+"/v-2/restart", http.StatusAccepted, nil)})
		w.press("VMs")
		w.see("shop")
		assert.NotContains(t, w.says(), "Owner", "one's own are nobody else's")

		w.press("Everybody's")
		w.see("forum")
		w.see("Grace Example")
		w.see("You")

		assert.Equal(t, []string{"Stop", "Restart"}, w.offers("What to do with forum"), "what is allowed of anybody's alone")
		w.press("Restart", fluidui.AccessibilityMenuItem)
		w.press("Restart", fluidui.AccessibilityButton)
		w.sent(http.MethodPost, everyonesVMs+"/v-2/restart")

		assert.Equal(t, []string{"Stop", "Restart", "Delete"}, w.offers("What to do with shop"))
		w.press("Restart", fluidui.AccessibilityMenuItem)
		w.press("Restart", fluidui.AccessibilityButton)
		w.sent(http.MethodPost, vmsPath+"/v-1/restart")
	})

	t.Run("whoever may list everybody's alone is shown them", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: managing, api: workloadtest.New().
			On(http.MethodGet, everyonesVMs, http.StatusOK, workloadtest.Page(mine, theirs)).
			On(http.MethodGet, everyonesVMs+"/v-2", http.StatusOK, theirs)})
		w.press("VMs")
		w.see("forum")
		assert.NotContains(t, w.says(), "Mine")

		w.press("forum")
		w.reads("of Grace Example")
		w.see("Logs")

		_, asked := w.api.Sent(http.MethodGet, vmsPath)
		assert.False(t, asked)
	})

	t.Run("a role says what of one thing alone", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, api: workloadtest.New().
			On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page(mine, workloadtest.VM("v-3", "lab", false, "running"))),
			statements: append(statementsOf(granted...),
				accesspkg.Statement{Effect: "disallow", Action: "self.workload.vms.manage", Resources: []string{"v-1"}},
				accesspkg.Statement{Effect: "disallow", Action: "self.workload.vms.delete", Resources: []string{"v-3"}},
			)})
		w.press("VMs")
		w.see("shop")
		assert.Equal(t, []string{"Delete"}, w.offers("What to do with shop"))
		w.press("Delete")
		w.press("Cancel")
		w.gone("Cancel")
		assert.Equal(t, []string{"Stop", "Restart"}, w.offers("What to do with lab"))
	})

	t.Run("a container is its Docker VM's owner's", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: append([]string{"workload.vms.index", "workload.containers.index", "workload.containers.delete"}, granted...), api: workloadtest.New().
			On(http.MethodGet, containersPath, http.StatusOK, workloadtest.Items()).
			On(http.MethodGet, everyonesVMs, http.StatusOK, workloadtest.Page(mine, theirs)).
			On(http.MethodGet, everyonesContainers, http.StatusOK, workloadtest.Items(
				workloadtest.Container("c-1", "abc", "proxy", "running", "v-1", "shop"), workloadtest.Container("c-2", "def", "mailer", "running", "v-2", "forum"))).
			On(http.MethodDelete, everyonesVMs+"/v-2/containers/c-2", http.StatusNoContent, nil)})
		w.press("Containers")
		w.press("Everybody's")
		w.see("Grace Example")
		assert.Equal(t, []string{"Delete"}, w.offers("What to do with mailer"))
		w.press("Delete", fluidui.AccessibilityMenuItem)
		w.press("Delete it though it runs", fluidui.AccessibilityCheckbox)
		w.press("Delete", fluidui.AccessibilityButton)
		w.sent(http.MethodDelete, everyonesVMs+"/v-2/containers/c-2")
		w.gone("Cancel")
		assert.Equal(t, []string{"Stop", "Restart", "Delete"}, w.offers("What to do with proxy"))
	})

	t.Run("stacks and snapshots are everybody's too", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: managing, api: workloadtest.New().
			On(http.MethodGet, everyonesStacks, http.StatusOK, workloadtest.Page(of(workloadtest.Stack("k-1", "blog", "v-2", "forum"), "u-2", "Grace Example"))).
			On(http.MethodGet, everyonesSnapshots, http.StatusOK, workloadtest.Page(of(workloadtest.Snapshot("s-1", "before", "v-2", "forum"), "u-2", "Grace Example")))})
		w.press("Stacks")
		w.see("blog")
		w.see("Grace Example")
		w.press("Snapshots")
		w.see("before")
		assert.Equal(t, []string{"Restore as new VM", "Rename", "Delete"}, w.offers("What to do with before"), "somebody else's is put onto no VM of one's own")
	})

	t.Run("what a Docker VM of somebody else's holds is shown, and added to as far as that is allowed", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: append([]string{"workload.vms.index", "workload.containers.index"}, granted...), api: workloadtest.New().
			On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page(mine)).
			On(http.MethodGet, vmsPath+"/v-1/volumes", http.StatusOK, workloadtest.Items(workloadtest.Volume("o-1", "data"))).
			On(http.MethodGet, everyonesVMs, http.StatusOK, workloadtest.Page(theirs)).
			On(http.MethodGet, everyonesVMs+"/v-2/volumes", http.StatusOK, workloadtest.Items(workloadtest.Volume("o-2", "letters")))})
		w.press("Volumes")
		w.see("What to do with data")
		w.see("Volume to create")
		w.press("Everybody's")
		w.see("letters")
		assert.NotContains(t, w.says(), "What to do with letters")
		assert.NotContains(t, w.says(), "Volume to create")
		assert.Equal(t, []string{"forum (running · of Grace Example)"}, w.offers("Docker VM"))
	})
}

func TestListedBy(t *testing.T) {
	t.Parallel()

	both, own, everyones := desktop.Listings{Mine: true, Everyone: true}, desktop.Listings{Mine: true}, desktop.Listings{Everyone: true}

	assert.Equal(t, whose{way: desktop.OwnWay}, listedBy(view{}, both), "one's own first")
	assert.Equal(t, whose{everyone: true, way: desktop.AnybodysWay}, listedBy(view{audience: audienceEveryone}, both))
	assert.Equal(t, whose{way: desktop.OwnWay}, listedBy(view{audience: audienceEveryone}, own))
	assert.Equal(t, whose{everyone: true, way: desktop.AnybodysWay}, listedBy(view{audience: audienceMine}, everyones))
}

func TestOwnerName(t *testing.T) {
	t.Parallel()

	s := scope{app: &app{session: &session{access: fluidui.NewProperty(allowing())}}}

	assert.Equal(t, "You", ownerName(s, me, nil))
	assert.Equal(t, "A guest", ownerName(s, guestOwner, nil))
	assert.Equal(t, "Grace Example", ownerName(s, "u-2", &workload.Owner{UUID: "u-2", Name: "Grace Example", Username: "grace"}))
	assert.Equal(t, "grace", ownerName(s, "u-2", &workload.Owner{UUID: "u-2", Username: "grace"}))
	assert.Equal(t, "0190d562", ownerName(s, "0190d562-39c0-7000", nil), "whose account is gone")
	assert.Empty(t, ownerName(s, "", nil))
	assert.Empty(t, ownerText(s, me, nil, "of "))
	assert.Equal(t, "of A guest", ownerText(s, guestOwner, nil, "of "))
}
