package desktop

import (
	"net/http"

	"github.com/Tarhche/cli/internal/access"
	"github.com/Tarhche/cli/internal/stream"
	"github.com/Tarhche/cli/internal/workload"
)

// What marks a VM the code runner runs something in.
const (
	labelManagedBy = "workload.managed-by"
	codeRunner     = "code-runner"
)

// Way is through whose routes the session may ask something of the
// workload, each under a permission of its own: one's own, or anybody's.
type Way int

const (
	// NoWay is what the session may not ask.
	NoWay Way = iota

	// OwnWay asks it as one's own, which the API sees that it is.
	OwnWay

	// AnybodysWay asks it as anybody's, one's own among them.
	AnybodysWay
)

// Open reports whether there is a way at all.
func (w Way) Open() bool {
	return w != NoWay
}

// audience is whose routes the way goes through.
func (w Way) audience() workload.Audience {
	if w == AnybodysWay {
		return workload.Everyone
	}

	return workload.Mine
}

// Listings say whose things of a kind the session may list.
type Listings struct {
	Mine     bool
	Everyone bool
}

// Any reports whether any of them may be listed.
func (l Listings) Any() bool {
	return l.Mine || l.Everyone
}

// Of is the way things are listed to choose among: everybody's, or one's
// own, whichever routes that goes through, what comes of anybody's then
// being narrowed to them.
func (l Listings) Of(everyone bool) Way {
	switch {
	case l.Mine && !everyone:
		return OwnWay
	case l.Everyone:
		return AnybodysWay
	default:
		return NoWay
	}
}

// KindAbilities say which way each thing may be done with one thing of the
// workload's; what its kind does not have has none.
type KindAbilities struct {
	Start   Way
	Stop    Way
	Restart Way

	// Update is changing it: a snapshot renamed.
	Update Way

	// Restore is, of a VM, replacing its disk with a snapshot's, and of a
	// snapshot making a VM from it.
	Restore Way

	// Delete is deleting it, what needs it read first where something can.
	Delete Way

	// Logs is reading what it wrote, and Usage what it used and uses.
	Logs  Way
	Usage Way

	// Snapshot is taking a snapshot of a VM, and Snapshots listing those of
	// it.
	Snapshot  Way
	Snapshots Way

	// Attach, Exec and Forward are the streams into it: a VM's own shell, a
	// command run in it, and a connection to a port it publishes. A
	// container is reached through its Docker VM's Exec alone.
	Attach  Way
	Exec    Way
	Forward Way
}

// Abilities say which of the workload's and the files' pages and actions the
// session's roles allow, on which of its things, each read off the routes
// they are asked of, and its streams off the permissions a node opens them
// under: what to offer, as the API and the nodes decide every request.
type Abilities struct {
	access access.Access

	VMs        Listings
	Containers Listings
	Stacks     Listings
	Snapshots  Listings

	// Held are the images, the networks and the volumes of Docker VMs.
	Held Listings

	// What is created is one's own: a VM, a container, a stack.
	CreateVM     bool
	RunContainer bool
	DeployStack  bool

	// TakeSnapshots says a snapshot of some VM of one's own may be taken,
	// RestoreSnapshots that a VM may be made from some snapshot, and
	// RestoreVMs that one may be restored onto some VM of one's own.
	TakeSnapshots    bool
	RestoreSnapshots bool
	RestoreVMs       bool

	// ForwardPorts and Exec say a port of some VM of one's own may be
	// forwarded, and a command run in one, which reaches the ports it does
	// not publish and its containers.
	ForwardPorts bool
	Exec         bool

	Files FileAbilities
}

// FileAbilities say what may be done with the files uploaded to the estate:
// one's own, and everybody's.
type FileAbilities struct {
	Listings

	Upload bool

	access access.Access
}

// Deletes reports whether the file of uuid may be deleted, as one's own or
// as anybody's.
func (f FileAbilities) Deletes(uuid string, everyone bool) bool {
	return f.access.Allows(http.MethodDelete, filesPath(everyone)+"/"+uuid, nil)
}

// NewAbilities are what a session that may do what may says may do with the
// workload and the files.
func NewAbilities(may access.Access) Abilities {
	a := Abilities{access: may}

	a.VMs = a.listings(listVMs)
	a.Containers = a.listings(listContainers)
	a.Stacks = a.listings(listStacks)
	a.Snapshots = a.listings(listSnapshots)
	a.Held = Listings{
		Mine:     a.VMs.Of(false).Open() && a.way(true, "", listImages, listNetworks, listVolumes).Open(),
		Everyone: a.VMs.Everyone && a.allows(AnybodysWay, "", listImages, listNetworks, listVolumes),
	}

	a.CreateVM = a.allows(AnybodysWay, "", createVM)
	a.RunContainer = a.allows(AnybodysWay, "", runContainer)
	a.DeployStack = a.allows(AnybodysWay, "", deployStack)
	a.TakeSnapshots = a.VMs.Of(false).Open() && a.way(true, "", createSnapshot).Open()
	a.RestoreSnapshots = a.Snapshots.Any() && a.way(true, "", restoreSnapshot).Open()
	a.RestoreVMs = a.VMs.Of(false).Open() && a.way(true, "", restoreVM).Open()
	a.ForwardPorts = a.stream(true, "", stream.ActionForward).Open()
	a.Exec = a.stream(true, "", stream.ActionExec).Open()

	a.Files = FileAbilities{
		Mine:     may.Allows(http.MethodGet, filesPath(false), nil),
		Everyone: may.Allows(http.MethodGet, filesPath(true), nil),
		Upload:   may.Allows(http.MethodPost, filesPath(true), nil),
		access:   may,
	}

	return a
}

// Owns reports whether what is of owner is the session's own.
func (a Abilities) Owns(owner string) bool {
	return a.access.Owns(owner)
}

// VM are the ways things may be done with a VM, one's own or not. One the
// code runner runs something in is nobody's to keep: a snapshot of it is
// taken as of anybody's.
func (a Abilities) VM(vm workload.VMManifest, own bool) KindAbilities {
	uuid := vm.Metadata.UUID

	return KindAbilities{
		Start:     a.way(own, uuid, startVM),
		Stop:      a.way(own, uuid, stopVM),
		Restart:   a.way(own, uuid, restartVM),
		Restore:   a.way(own, uuid, restoreVM),
		Delete:    a.way(own, uuid, deleteVM, vmDependents),
		Logs:      a.way(own, uuid, vmLogs),
		Usage:     a.way(own, uuid, vmUsage),
		Snapshot:  a.way(own && vm.Metadata.Labels[labelManagedBy] != codeRunner, "", createSnapshot),
		Snapshots: a.way(own, "", listSnapshots),
		Attach:    a.stream(own, uuid, stream.ActionAttach),
		Exec:      a.stream(own, uuid, stream.ActionExec),
		Forward:   a.stream(own, uuid, stream.ActionForward),
	}
}

// Container are the ways things may be done with the container of id in the
// Docker VM of vm, whose owner's it is.
func (a Abilities) Container(vm, id string, own bool) KindAbilities {
	return KindAbilities{
		Start:   a.way(own, id, startContainer),
		Stop:    a.way(own, id, stopContainer),
		Restart: a.way(own, id, restartContainer),
		Delete:  a.way(own, id, deleteContainer),
		Logs:    a.way(own, id, containerLogs),
		Usage:   a.way(own, id, containerStats, containerUsage),
		Exec:    a.stream(own, vm, stream.ActionExec),
	}
}

// Stack are the ways things may be done with the stack of uuid, one's own or
// not.
func (a Abilities) Stack(uuid string, own bool) KindAbilities {
	return KindAbilities{
		Start:   a.way(own, uuid, startStack),
		Stop:    a.way(own, uuid, stopStack),
		Restart: a.way(own, uuid, restartStack),
		Delete:  a.way(own, uuid, deleteStack),
	}
}

// Snapshot are the ways things may be done with the snapshot of uuid, one's
// own or not.
func (a Abilities) Snapshot(uuid string, own bool) KindAbilities {
	return KindAbilities{
		Update:  a.way(own, uuid, renameSnapshot),
		Restore: a.way(own, uuid, restoreSnapshot),
		Delete:  a.way(own, uuid, deleteSnapshot),
	}
}

// Hold is the way the images, the networks and the volumes of a Docker VM,
// one's own or not, are listed, and the way another is made in it.
func (a Abilities) Hold(own bool) (list, create Way) {
	return a.way(own, "", listImages, listNetworks, listVolumes), a.way(own, "", pullImage, createNetwork, createVolume)
}

// DeleteHeld is the way what a Docker VM, one's own or not, holds as id is
// deleted: an image, a network or a volume, what needs it read first.
func (a Abilities) DeleteHeld(id string, own bool) Way {
	return a.way(own, id, deleteImage, deleteNetwork, networkDependents, deleteVolume, volumeDependents)
}

// ReadVM is the way a VM is read on a page of its own, whose it is not being
// known yet: as anybody's by whoever may read anybody's, and as one's own
// otherwise, which the API sees that it is.
func (a Abilities) ReadVM(uuid string) Way {
	return a.reading(uuid, readVM)
}

// ReadContainer is the way a container is read: see ReadVM.
func (a Abilities) ReadContainer(id string) Way {
	return a.reading(id, readContainer)
}

// ReadStack is the way a stack is read: see ReadVM.
func (a Abilities) ReadStack(uuid string) Way {
	return a.reading(uuid, readStack)
}

// RestoreSnapshot is the way a VM is made from a snapshot named before it was
// read: see ReadVM.
func (a Abilities) RestoreSnapshot(uuid string) Way {
	return a.reading(uuid, restoreSnapshot)
}

// way is the way every one of routes may be asked of the thing of id: as
// one's own where it is and that is allowed, which is the narrower, and as
// anybody's otherwise.
func (a Abilities) way(own bool, id string, routes ...route) Way {
	return firstWay(own, func(w Way) bool { return a.allows(w, id, routes...) })
}

// stream is the way a stream of the VM of vm may be opened.
func (a Abilities) stream(own bool, vm, action string) Way {
	return firstWay(own, func(w Way) bool { return a.access.AllowsStream(action, w.audience(), vm) })
}

// reading is the way the thing of id is asked whose it is not being known.
func (a Abilities) reading(id string, r route) Way {
	switch {
	case a.allows(AnybodysWay, id, r):
		return AnybodysWay
	case a.allows(OwnWay, id, r):
		return OwnWay
	default:
		return NoWay
	}
}

// listings are whose things a listing is allowed of.
func (a Abilities) listings(r route) Listings {
	return Listings{Mine: a.allows(OwnWay, "", r), Everyone: a.allows(AnybodysWay, "", r)}
}

// allows reports whether every one of routes is allowed the way w, of the
// thing of id.
func (a Abilities) allows(w Way, id string, routes ...route) bool {
	for _, r := range routes {
		if !a.access.Allows(r.method, r.path(w, id), nil) {
			return false
		}
	}

	return true
}

// firstWay is the first way allowed: one's own, where a thing is that, and
// then anybody's.
func firstWay(own bool, allowed func(w Way) bool) Way {
	switch {
	case own && allowed(OwnWay):
		return OwnWay
	case allowed(AnybodysWay):
		return AnybodysWay
	default:
		return NoWay
	}
}
