package desktop_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/Tarhche/cli/internal/access"
	"github.com/Tarhche/cli/internal/desktop"
	"github.com/Tarhche/cli/internal/workload"
)

// The ways something may be asked, in short.
const (
	no       = desktop.NoWay
	own      = desktop.OwnWay
	anybodys = desktop.AnybodysWay
)

// vm is a VM of uuid.
func vm(uuid string) workload.VMManifest {
	return workload.VMManifest{Metadata: workload.Metadata{UUID: uuid}}
}

func TestAbilities(t *testing.T) {
	t.Parallel()

	abilitiesOf := func(actions ...string) desktop.Abilities { return desktop.NewAbilities(allowed(actions...)) }

	t.Run("a session whose roles allow nothing may do nothing", func(t *testing.T) {
		t.Parallel()

		may := abilitiesOf()

		assert.Equal(t, desktop.KindAbilities{}, may.VM(vm("v-1"), true))
		assert.Equal(t, desktop.KindAbilities{}, may.Container("v-1", "c-1", true))
		assert.Equal(t, desktop.KindAbilities{}, may.Stack("s-1", true))
		assert.Equal(t, desktop.KindAbilities{}, may.Snapshot("n-1", true))
		assert.False(t, may.VMs.Any() || may.Containers.Any() || may.Stacks.Any() || may.Snapshots.Any() || may.Held.Any() || may.Files.Any())
		assert.False(t, may.CreateVM || may.RunContainer || may.DeployStack || may.TakeSnapshots || may.RestoreSnapshots || may.RestoreVMs || may.ForwardPorts || may.Exec || may.Files.Upload)
	})

	t.Run("one's own is asked through one's own routes, and nobody else's is", func(t *testing.T) {
		t.Parallel()

		may := abilitiesOf(
			"self.workload.vms.index", "self.workload.vms.show", "self.workload.vms.manage", "self.workload.vms.delete", "self.workload.vms.logs",
			"self.workload.vms.attach", "self.workload.vms.exec", "self.workload.vms.forward",
			"self.workload.snapshots.index", "self.workload.snapshots.create", "self.workload.snapshots.restore", "self.workload.snapshots.update", "self.workload.snapshots.delete",
			"self.workload.containers.index", "self.workload.containers.show", "self.workload.containers.manage", "self.workload.containers.delete", "self.workload.containers.logs",
			"self.workload.stacks.index", "self.workload.stacks.show", "self.workload.stacks.manage", "self.workload.stacks.delete",
		)

		assert.Equal(t, desktop.KindAbilities{
			Start: own, Stop: own, Restart: own, Restore: own, Delete: own, Logs: own, Usage: own, Snapshot: own, Snapshots: own, Attach: own, Exec: own, Forward: own,
		}, may.VM(vm("v-1"), true))
		assert.Equal(t, desktop.KindAbilities{Start: own, Stop: own, Restart: own, Delete: own, Logs: own, Usage: own, Exec: own}, may.Container("v-1", "c-1", true))
		assert.Equal(t, desktop.KindAbilities{Start: own, Stop: own, Restart: own, Delete: own}, may.Stack("s-1", true))
		assert.Equal(t, desktop.KindAbilities{Update: own, Restore: own, Delete: own}, may.Snapshot("n-1", true))
		assert.Equal(t, desktop.KindAbilities{}, may.VM(vm("v-2"), false))
		assert.Equal(t, desktop.KindAbilities{}, may.Container("v-2", "c-2", false))

		for name, listings := range map[string]desktop.Listings{"vms": may.VMs, "containers": may.Containers, "stacks": may.Stacks, "snapshots": may.Snapshots, "held": may.Held} {
			assert.Equal(t, desktop.Listings{Mine: true}, listings, name)
		}

		assert.Equal(t, own, may.ReadVM("v-1"))
		assert.Equal(t, own, may.ReadContainer("c-1"))
		assert.Equal(t, own, may.ReadStack("s-1"))
		assert.Equal(t, own, may.RestoreSnapshot("n-1"))
	})

	t.Run("anybody's is asked through the workload's routes, one's own among them", func(t *testing.T) {
		t.Parallel()

		may := abilitiesOf("workload.vms.index", "workload.vms.show", "workload.vms.manage", "workload.vms.exec", "workload.containers.index", "workload.containers.delete")

		for _, mine := range []bool{true, false} {
			assert.Equal(t, desktop.KindAbilities{Start: anybodys, Stop: anybodys, Restart: anybodys, Restore: anybodys, Usage: anybodys, Exec: anybodys}, may.VM(vm("v-1"), mine))

			list, create := may.Hold(mine)
			assert.Equal(t, anybodys, list)
			assert.Equal(t, no, create)
			assert.Equal(t, anybodys, may.DeleteHeld("i-1", mine))
		}

		assert.Equal(t, desktop.Listings{Everyone: true}, may.VMs)
		assert.Equal(t, desktop.Listings{Mine: true, Everyone: true}, may.Held, "one's own are found among everybody's")
		assert.Equal(t, anybodys, may.ReadVM("v-1"))
	})

	t.Run("one's own routes are taken first of one's own, and the workload's first of what is not known to be", func(t *testing.T) {
		t.Parallel()

		may := abilitiesOf("self.workload.vms.show", "workload.vms.show", "self.workload.vms.manage", "workload.vms.manage")

		assert.Equal(t, own, may.VM(vm("v-1"), true).Start)
		assert.Equal(t, anybodys, may.VM(vm("v-1"), false).Start)
		assert.Equal(t, anybodys, may.ReadVM("v-1"))
	})

	t.Run("what is allowed or disallowed on one thing is so on that one alone", func(t *testing.T) {
		t.Parallel()

		may := desktop.NewAbilities(access.Access{Subject: "u-1", Statements: []access.Statement{
			{Effect: "allow", Action: "workload.vms.*", Resources: []string{"*"}},
			{Effect: "allow", Action: "workload.vms.manage", Resources: []string{"*"}},
			{Effect: "disallow", Action: "workload.vms.manage", Resources: []string{"v-1"}},
			{Effect: "allow", Action: "self.workload.vms.delete", Resources: []string{"v-2"}},
			{Effect: "allow", Action: "workload.vms.forward", Resources: []string{"v-3"}},
			{Effect: "allow", Action: "self.workload.stacks.index", Resources: []string{"s-1"}},
		}})

		assert.Equal(t, no, may.VM(vm("v-1"), true).Stop)
		assert.Equal(t, anybodys, may.VM(vm("v-2"), true).Stop)
		assert.Equal(t, own, may.VM(vm("v-2"), true).Delete)
		assert.Equal(t, no, may.VM(vm("v-1"), true).Delete)
		assert.Equal(t, anybodys, may.VM(vm("v-3"), true).Forward)
		assert.Equal(t, no, may.VM(vm("v-1"), true).Forward)
		assert.True(t, may.ForwardPorts, "of some")
		assert.False(t, may.Stacks.Any(), "a listing is of no one stack")
	})

	t.Run("what a VM the code runner runs something in was is kept as anybody's", func(t *testing.T) {
		t.Parallel()

		run := vm("v-1")
		run.Metadata.Labels = map[string]string{"workload.managed-by": "code-runner"}

		assert.Equal(t, no, abilitiesOf("self.workload.snapshots.create").VM(run, true).Snapshot)
		assert.Equal(t, anybodys, abilitiesOf("self.workload.snapshots.create", "workload.snapshots.create").VM(run, true).Snapshot)
	})

	t.Run("files are one's own and everybody's, each by its own permissions", func(t *testing.T) {
		t.Parallel()

		mine := abilitiesOf("self.files.index", "self.files.delete", "files.create").Files
		everyones := abilitiesOf("files.index", "files.delete").Files

		assert.Equal(t, desktop.Listings{Mine: true}, mine.Listings)
		assert.True(t, mine.Upload)
		assert.True(t, mine.Deletes("f-1", false))
		assert.False(t, mine.Deletes("f-1", true))
		assert.Equal(t, desktop.Listings{Everyone: true}, everyones.Listings)
		assert.False(t, everyones.Upload)
		assert.False(t, everyones.Deletes("f-1", false))
		assert.True(t, everyones.Deletes("f-1", true))
	})

	t.Run("a file is deleted as its own statements say", func(t *testing.T) {
		t.Parallel()

		files := desktop.NewAbilities(access.Access{Subject: "u-1", Statements: []access.Statement{{Effect: "allow", Action: "files.delete", Resources: []string{"f-1"}}}}).Files

		assert.True(t, files.Deletes("f-1", true))
		assert.False(t, files.Deletes("f-2", true))
	})

	t.Run("a Docker VM's images, networks and volumes are listed only with VMs to choose it among", func(t *testing.T) {
		t.Parallel()

		assert.False(t, abilitiesOf("self.workload.containers.index").Held.Any())
		assert.Equal(t, desktop.Listings{Mine: true}, abilitiesOf("self.workload.containers.index", "self.workload.vms.index").Held)
		assert.Equal(t, desktop.Listings{Mine: true}, abilitiesOf("workload.containers.index", "self.workload.vms.index").Held)
	})

	t.Run("one's own are created under anybody's permissions", func(t *testing.T) {
		t.Parallel()

		may := abilitiesOf("self.workload.vms.create", "self.workload.containers.create", "workload.stacks.create")

		assert.False(t, may.CreateVM)
		assert.False(t, may.RunContainer)
		assert.True(t, may.DeployStack)
	})

	t.Run("a VM is made from a snapshot, or has one put onto it, where there are some to choose among", func(t *testing.T) {
		t.Parallel()

		assert.False(t, abilitiesOf("self.workload.snapshots.restore", "self.workload.vms.manage").RestoreSnapshots)
		assert.False(t, abilitiesOf("self.workload.snapshots.restore", "self.workload.vms.manage").RestoreVMs)
		assert.True(t, abilitiesOf("self.workload.snapshots.restore", "self.workload.snapshots.index").RestoreSnapshots)
		assert.True(t, abilitiesOf("self.workload.vms.manage", "self.workload.vms.index").RestoreVMs)
		assert.True(t, abilitiesOf("self.workload.snapshots.create", "workload.vms.index").TakeSnapshots)
	})

	t.Run("one's own are listed through the workload's routes by whoever may list those alone", func(t *testing.T) {
		t.Parallel()

		assert.Equal(t, no, desktop.Listings{}.Of(false))
		assert.Equal(t, no, desktop.Listings{Mine: true}.Of(true))
		assert.Equal(t, own, desktop.Listings{Mine: true, Everyone: true}.Of(false))
		assert.Equal(t, anybodys, desktop.Listings{Mine: true, Everyone: true}.Of(true))
		assert.Equal(t, anybodys, desktop.Listings{Everyone: true}.Of(false))
	})

	t.Run("one owns what says one does, and nobody what says nothing", func(t *testing.T) {
		t.Parallel()

		assert.True(t, abilitiesOf().Owns("u-1"))
		assert.False(t, abilitiesOf().Owns("u-2"))
		assert.False(t, abilitiesOf().Owns(""))
		assert.False(t, desktop.NewAbilities(access.Access{}).Owns(""))
	})
}
