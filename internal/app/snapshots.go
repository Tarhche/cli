package app

import (
	"context"
	"slices"
	"time"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"

	"github.com/Tarhche/cli/internal/api"
	"github.com/Tarhche/cli/internal/desktop"
	"github.com/Tarhche/cli/internal/workload"
)

// snapshotReady is the state a snapshot can be restored in.
const snapshotReady = "ready"

// snapshotKind is which kind of VM a snapshot is of.
func snapshotKind(snapshot workload.SnapshotManifest) string {
	if snapshot.Docker {
		return workload.KindDocker
	}

	return workload.KindMachine
}

// snapshotsPage are the snapshots, one's own or everybody's: VMs' disks,
// kept to restore as a new VM or onto one.
func snapshotsPage(s scope, v view) fluidui.Element {
	may := s.session.access.Get().abilities
	of := listedBy(v, may.Snapshots)

	description, none := "VMs' disks as they were, to make a VM from or restore one to.", ""
	if may.TakeSnapshots {
		description += " A snapshot is taken on its VM's page."
		none = "Take one on a VM's page."
	}

	page := fluidui.NewProperty(1)
	snapshots := paged(s, of.way, page, func(ctx context.Context, c *workload.Client, page uint) (api.Page[workload.SnapshotManifest], error) {
		return c.SnapshotPage(ctx, page)
	})
	from := func(snapshot workload.SnapshotManifest) string {
		return firstOf(snapshot.Spec.VM.Name, snapshot.Spec.VM.UUID)
	}

	listing := table[workload.SnapshotManifest]{
		key:     func(snapshot workload.SnapshotManifest) string { return snapshot.Metadata.UUID },
		icon:    func(workload.SnapshotManifest) lucide.Icon { return lucide.Camera },
		title:   func(snapshot workload.SnapshotManifest) string { return snapshot.Metadata.Name },
		heading: "Name",
		detail:  snapshotKind,
		brief: func(snapshot workload.SnapshotManifest) string {
			return joined(of.said(s, snapshot.Metadata.OwnerUUID, snapshot.Owner), "of "+from(snapshot), sizeText(snapshot.Status.Size), ago(snapshot.Metadata.CreatedAt))
		},
		fields: []field[workload.SnapshotManifest]{
			{title: "Of", text: from},
			{title: "Size", width: 90, text: func(snapshot workload.SnapshotManifest) string { return sizeText(snapshot.Status.Size) }},
			{title: of.last("Taken"), width: lastWidth, text: func(snapshot workload.SnapshotManifest) string {
				return of.lastText(s, snapshot.Metadata.CreatedAt, snapshot.Metadata.OwnerUUID, snapshot.Owner)
			}},
		},
		state: func(snapshot workload.SnapshotManifest) (string, string) {
			return snapshot.Status.State, snapshot.Status.Reason
		},
		actions: func(snapshot workload.SnapshotManifest) []action {
			uuid, ready := snapshot.Metadata.UUID, snapshot.Status.State == snapshotReady
			own := of.own(s, snapshot.Metadata.OwnerUUID)
			can := may.Snapshot(uuid, own)

			return offered(
				action{title: "Restore as new VM", icon: lucide.CopyPlus, do: when(can.Restore.Open() && ready, func() { s.open(view{page: pageCreateVM, id: uuid}) })},
				action{title: "Restore onto a VM", icon: lucide.ArchiveRestore, do: when(own && may.RestoreVMs && ready, func() { restoreOnto(s, snapshot) })},
				action{title: "Rename", icon: lucide.Pencil, do: when(can.Update.Open(), func() { renameSnapshot(s, snapshot, can.Update, snapshots.reload) })},
				action{title: "Delete", icon: lucide.Trash, severe: true, do: when(can.Delete.Open(), func() {
					s.remove(deletion{kind: "snapshot", name: snapshot.Metadata.Name, description: "It cannot be restored once it is gone.", then: snapshots.reload,
						do: func(ctx context.Context, _, _ bool) error {
							return s.estate(can.Delete, func(ctx context.Context, c *workload.Client) error { return c.DeleteSnapshot(ctx, uuid) })(ctx)
						},
					})
				})},
			)
		},
	}

	return fluidui.NewFlex(filling(), append(of.headed(s, v, may.Snapshots, "Snapshots", description),
		snapshots.shown(s, of.unread("snapshots"), func(s scope, read fluidui.Ref[api.Page[workload.SnapshotManifest]]) fluidui.Element {
			all := itemsOf(read)

			return filled(s, all, nothing(lucide.Camera, "No snapshots yet", of.none(none)), func(s scope) fluidui.Element {
				return fluidui.NewFlex(filling(), listing.element(s, all), pager(s, pagesOf(read), page))
			})
		}),
	)...)
}

// renameSnapshot renames a snapshot, which is all there is to change about
// one, the way way.
func renameSnapshot(s scope, snapshot workload.SnapshotManifest, way desktop.Way, then func()) {
	s.dialog("Rename snapshot", "", func(s scope, shut func()) []fluidui.Element {
		name := fluidui.NewProperty(snapshot.Metadata.Name)
		try := newAttempt(s)

		rename := func() {
			try.do(s.estate(way, func(ctx context.Context, c *workload.Client) error {
				_, err := c.RenameSnapshot(ctx, snapshot.Metadata.UUID, name.Get())

				return err
			}), func() {
				shut()
				then()
			})
		}

		return []fluidui.Element{
			input("Name", "", fluidui.Input().BindValue(name).OnCommit(func(string) { rename() }), try.field("name")),
			failureLine("It could not be renamed", try.failure),
			foot(button("Cancel", noIcon, fluidui.Outline, shut), try.button("Rename", noIcon, fluidui.Default, rename)),
		}
	})
}

// takeSnapshot takes a snapshot of a VM, the way way: it is the VM's
// owner's.
func takeSnapshot(s scope, vm workload.VMManifest, way desktop.Way) {
	s.dialog("Take a snapshot of "+vmName(vm), "Its disk is kept as it is now; a VM can be made from it, or restored to it.", func(s scope, shut func()) []fluidui.Element {
		name := fluidui.NewProperty(vmName(vm) + "-" + time.Now().Format(time.DateOnly))
		try := newAttempt(s)

		take := func() {
			try.do(s.estate(way, func(ctx context.Context, c *workload.Client) error {
				_, err := c.CreateSnapshot(ctx, vm.Metadata.UUID, name.Get())

				return err
			}), func() {
				shut()
				s.told("A snapshot of " + vmName(vm) + " is being taken.")
			})
		}

		return []fluidui.Element{
			input("Name", "", fluidui.Input().BindValue(name).OnCommit(func(string) { take() }), try.field("name")),
			failureLine("The snapshot could not be taken", try.failure),
			foot(button("Cancel", noIcon, fluidui.Outline, shut), try.button("Take", noIcon, fluidui.Default, take)),
		}
	})
}

// restoreVM replaces a VM's disk with one of its snapshots', each as far as
// it may be.
func restoreVM(s scope, vm workload.VMManifest, may desktop.KindAbilities) {
	s.dialog("Restore "+vmName(vm), "What is on its disk now is replaced by what the snapshot kept.", func(s scope, shut func()) []fluidui.Element {
		chosen := fluidui.NewProperty("")
		try := newAttempt(s)
		kept := read(s, 0, ask(s.app, may.Snapshots, func(ctx context.Context, c *workload.Client) ([]workload.SnapshotManifest, error) {
			return c.Snapshots(ctx, vm.Metadata.UUID)
		}))

		choose := slot[reading[[]workload.SnapshotManifest]](s, kept.state, func(_ scope, r reading[[]workload.SnapshotManifest]) fluidui.Element {
			var options []fluidui.SelectOption

			for _, snapshot := range r.Value {
				if snapshot.Status.State == snapshotReady {
					options = append(options, fluidui.SelectOption{Value: snapshot.Metadata.UUID, Label: snapshot.Metadata.Name + ", " + ago(snapshot.Metadata.CreatedAt)})
				}
			}

			placeholder := "Choose one"

			switch {
			case len(r.Failure) > 0:
				placeholder = "Its snapshots could not be read"
			case !r.Ready:
				placeholder = "Reading…"
			case len(options) == 0:
				placeholder = "It has no snapshot ready"
			}

			return input("Snapshot", "", picked(options, placeholder, chosen), try.field("snapshot_uuid"))
		})

		return []fluidui.Element{choose, failureLine("It could not be restored", try.failure), foot(
			button("Cancel", noIcon, fluidui.Outline, shut),
			try.button("Restore", noIcon, fluidui.Destructive, func() {
				try.do(s.estate(may.Restore, func(ctx context.Context, c *workload.Client) error {
					return c.RestoreVM(ctx, vm.Metadata.UUID, chosen.Get())
				}), func() {
					shut()
					s.told(vmName(vm) + " is being restored.")
				})
			}),
		)}
	})
}

// restorable are the states a VM's disk can be replaced in.
var restorable = []string{"running", "stopped", "failed"}

// unfit says why a VM of a snapshot's kind cannot take its disk, if it
// cannot.
func unfit(vm workload.VMManifest, snapshot workload.SnapshotManifest) string {
	switch {
	case vm.Spec.Resources.Disk < snapshot.Status.Disk:
		return "its disk is too small"
	case !slices.Contains(restorable, vm.Status.State):
		return "cannot be restored right now"
	default:
		return ""
	}
}

// restoreOnto restores a snapshot onto one of one's VMs of its kind: that
// is stopped, its disk replaced, and started again, which is said before it
// is done.
func restoreOnto(s scope, snapshot workload.SnapshotManifest) {
	kind := "machine"
	if snapshot.Docker {
		kind = "Docker"
	}

	s.dialog("Restore "+snapshot.Metadata.Name, "", func(s scope, shut func()) []fluidui.Element {
		chosen := fluidui.NewProperty("")
		try := newAttempt(s)
		may := s.session.access.Get().abilities
		own := vmsOf(s, false, snapshot.Docker)
		vms := read(s, 0, func(ctx context.Context) ([]workload.VMManifest, error) {
			all, err := own(ctx)

			return slices.DeleteFunc(all, func(vm workload.VMManifest) bool {
				return vm.Docker != snapshot.Docker || !may.VM(vm, true).Restore.Open()
			}), err
		})

		choose := slot[reading[[]workload.VMManifest]](s, vms.state, func(s scope, r reading[[]workload.VMManifest]) fluidui.Element {
			switch {
			case len(r.Failure) > 0:
				return body("Your VMs could not be read: " + r.Failure).Tone(fluidui.ToneDestructive).Fluid()
			case !r.Ready:
				return waiting("")
			case len(r.Value) == 0:
				return body("You have no " + kind + " VM to restore it onto. You can restore it as a new VM instead.").Muted().Fluid()
			}

			options := make([]fluidui.SelectOption, len(r.Value))
			for i, vm := range r.Value {
				options[i] = fluidui.SelectOption{Value: vm.Metadata.UUID, Label: vmName(vm)}
				if why := unfit(vm, snapshot); len(why) > 0 {
					options[i].Label += ": " + why
					options[i].Disabled = true
				}
			}

			return column(14,
				input("VM", "One of your "+kind+" VMs, with a disk of at least "+sizeText(snapshot.Status.Disk)+".", picked(options, "Choose a VM", chosen), try.field("snapshot_uuid")),
				slot[string](s, chosen, func(_ scope, uuid string) fluidui.Element {
					at := slices.IndexFunc(r.Value, func(vm workload.VMManifest) bool { return vm.Metadata.UUID == uuid })
					if at < 0 {
						return fluidui.FlexRow()
					}

					name := vmName(r.Value[at])

					return notice("triangle-alert", "This replaces the VM's disk",
						"Restoring "+snapshot.Metadata.Name+" onto "+name+" restarts the VM and replaces its disk with the snapshot's. Whatever is on its disk now is lost.", fluidui.ToneWarning)
				}),
			)
		})

		return []fluidui.Element{choose, failureLine("It could not be restored", try.failure), foot(
			button("Cancel", noIcon, fluidui.Outline, shut),
			try.button("Restore", noIcon, fluidui.Destructive, func() {
				at := slices.IndexFunc(vms.value().Get(), func(vm workload.VMManifest) bool { return vm.Metadata.UUID == chosen.Get() })
				if at < 0 {
					return
				}

				onto := vms.value().Get()[at]

				try.do(s.estate(may.VM(onto, true).Restore, func(ctx context.Context, c *workload.Client) error {
					return c.RestoreVM(ctx, onto.Metadata.UUID, snapshot.Metadata.UUID)
				}), func() {
					shut()
					s.told("The VM is being restored. It restarts once its disk is replaced.")
				})
			}),
		)}
	})
}
