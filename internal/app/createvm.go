package app

import (
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/Tarhche/cli/internal/desktop"
	"github.com/Tarhche/cli/internal/workload"
)

const (
	mebibyte = 1 << 20
	gibibyte = 1 << 30
)

// machineImages are the images a machine is offered; anything else is typed
// in.
var machineImages = []string{"ubuntu:24.04", "debian:12", "alpine:3.20"}

// keeping is how long a VM may be kept; nothing keeps it until it is
// deleted.
var keeping = []struct {
	text string
	kept time.Duration
}{
	{text: "Until it is deleted"},
	{text: "An hour", kept: time.Hour},
	{text: "Eight hours", kept: 8 * time.Hour},
	{text: "A day", kept: 24 * time.Hour},
	{text: "A week", kept: 7 * 24 * time.Hour},
	{text: "Thirty days", kept: 30 * 24 * time.Hour},
}

// vmFields are the fields of the VM form what the API refuses is said
// beside.
var vmFields = beneath{
	{path: "name", own: "name"}, {path: "kind", own: "kind"}, {path: "image", own: "image"},
	{path: "resources.cpus", own: "cpus"}, {path: "resources.disk", own: "disk"}, {path: "resources", own: "memory"},
	{path: "ports", own: "ports"}, {path: "network", own: "network"}, {path: "lifetime_seconds", own: "lifetime"}, {path: "snapshot_uuid", own: "snapshot"},
}

// kindSize is what a VM of a kind starts with.
type kindSize struct {
	cpus, memory, disk, ports string
}

// kindSizes are the least the workload gives a VM of each kind, which is
// more for a Docker VM, for dockerd and what it pulls, and the ports a
// Docker VM made for a container is given.
var kindSizes = map[string]kindSize{
	workload.KindMachine: {cpus: "1", memory: "128", disk: "1"},
	workload.KindDocker:  {cpus: "1", memory: "512", disk: "4", ports: "80, 443, 8080"},
}

// vmForm is what a VM to create is asked for with.
type vmForm struct {
	name, kind, image *fluidui.Property[string]

	// cpus are cores, memory MiB and disk GiB.
	cpus, memory, disk, ports *fluidui.Property[string]

	ingress, egress, persistent *fluidui.Property[bool]

	// kept is how long, by its place among keeping.
	kept *fluidui.Property[string]

	// snapshot is the one it is made from, by its uuid, if it is.
	snapshot *fluidui.Property[string]
}

// newVMForm is the form of a new VM, from a snapshot when one is given.
func newVMForm(snapshot string) *vmForm {
	starts := kindSizes[workload.KindMachine]

	return &vmForm{
		name: fluidui.NewProperty(""), kind: fluidui.NewProperty(workload.KindMachine), image: fluidui.NewProperty(machineImages[0]),
		cpus: fluidui.NewProperty(starts.cpus), memory: fluidui.NewProperty(starts.memory), disk: fluidui.NewProperty(starts.disk), ports: fluidui.NewProperty(starts.ports),
		ingress: fluidui.NewProperty(true), egress: fluidui.NewProperty(true), persistent: fluidui.NewProperty(true),
		kept: fluidui.NewProperty("0"), snapshot: fluidui.NewProperty(snapshot),
	}
}

// switchTo takes what a VM of kind starts with wherever what one of was
// starts with was left as it is.
func (f *vmForm) switchTo(was, kind string) {
	from, to := kindSizes[was], kindSizes[kind]

	for _, size := range []struct {
		at       *fluidui.Property[string]
		from, to string
	}{{f.cpus, from.cpus, to.cpus}, {f.memory, from.memory, to.memory}, {f.disk, from.disk, to.disk}, {f.ports, from.ports, to.ports}} {
		if size.at.Get() == size.from {
			size.at.Set(size.to)
		}
	}
}

// request is the VM asked for, as the API takes it.
func (f *vmForm) request() workload.CreateVMRequest {
	allowed := func(allowed bool) string {
		if allowed {
			return "allow"
		}

		return "deny"
	}

	request := workload.CreateVMRequest{
		Name: trimmed(f.name.Get()),
		Kind: f.kind.Get(),
		Resources: workload.Resources{
			CPUs: uint(numberIn(f.cpus.Get())), Memory: uint64(numberIn(f.memory.Get()) * mebibyte), Disk: uint64(numberIn(f.disk.Get()) * gibibyte),
		},
		Ports:           numbersIn(f.ports.Get()),
		Network:         workload.Network{Ingress: allowed(f.ingress.Get()), Egress: allowed(f.egress.Get())},
		PersistentDisk:  f.persistent.Get(),
		LifetimeSeconds: int64(keeping[int(numberIn(f.kept.Get()))].kept / time.Second),
	}

	if request.Kind == workload.KindMachine {
		request.Image = trimmed(f.image.Get())
	}

	return request
}

// way is the way the VM asked for is made: as a snapshot may be restored,
// when it is made from one.
func (f *vmForm) way(may desktop.Abilities) desktop.Way {
	if snapshot := f.snapshot.Get(); len(snapshot) > 0 {
		return may.RestoreSnapshot(snapshot)
	}

	return desktop.AnybodysWay
}

// create makes the VM asked for, from the snapshot chosen when one is.
func (f *vmForm) create(ctx context.Context, client *workload.Client) (workload.VMManifest, error) {
	asked := f.request()

	if snapshot := f.snapshot.Get(); len(snapshot) > 0 {
		return client.RestoreSnapshot(ctx, snapshot, workload.RestoreSnapshotRequest{
			Name: asked.Name, Resources: asked.Resources, Ports: asked.Ports, Network: asked.Network,
			PersistentDisk: asked.PersistentDisk, LifetimeSeconds: asked.LifetimeSeconds,
		})
	}

	return client.CreateVM(ctx, asked)
}

// createVMPage is a VM to create: a machine, or a Docker VM, from scratch
// or from a snapshot. Whoever may not make one from scratch makes one from
// a snapshot.
func createVMPage(s scope, snapshot string) fluidui.Element {
	may := s.session.access.Get().abilities
	form := newVMForm(snapshot)
	try := newAttempt(s)
	try.named = vmFields.own

	was := form.kind.Get()
	s.ends(form.kind.Watch(func(kind string) {
		form.switchTo(was, kind)
		was = kind
	}))

	create := func() {
		if len(form.snapshot.Get()) == 0 && !may.CreateVM {
			try.field("snapshot").Set("Choose one: your roles do not let you create a VM from scratch.")

			return
		}

		var made workload.VMManifest

		try.do(s.estate(form.way(may), func(ctx context.Context, c *workload.Client) error {
			var err error
			made, err = form.create(ctx, c)

			return err
		}), func() {
			if uuid := made.Metadata.UUID; len(uuid) > 0 && may.ReadVM(uuid).Open() {
				s.replace(view{page: pageVM, vm: uuid})

				return
			}

			s.replace(view{page: pageVMs})
		})
	}

	what := []fluidui.Element{input("Name", "", fluidui.Input().BindValue(form.name), try.field("name"))}
	if may.RestoreSnapshots {
		what = append(what, snapshotInput(s, form, try.field("snapshot")))
	}

	fromScratch := fluidui.Computed(form.snapshot, func(uuid string) bool { return len(uuid) == 0 })
	what = append(what,
		input("Kind", "", choice(form.kind, option{value: workload.KindMachine, text: "Machine"}, option{value: workload.KindDocker, text: "Docker VM"}), try.field("kind")).BindVisible(fromScratch),
		column(8,
			input("Image", "An OCI image to boot.", fluidui.Input().BindValue(form.image), try.field("image")),
			offeredWords(machineImages, form.image),
		).BindVisible(fluidui.Computed2(form.kind, form.snapshot, func(kind, snapshot string) bool { return kind == workload.KindMachine && len(snapshot) == 0 })),
	)

	options := make([]fluidui.SelectOption, len(keeping))
	for i, k := range keeping {
		options[i] = fluidui.SelectOption{Value: strconv.Itoa(i), Label: k.text}
	}

	return formPage(s, "Create VM", "A machine to open a terminal in, or a Docker VM to run containers and stacks in.", "The VM could not be created", "Create", try, create,
		card("", what...),
		card("", beside(
			input("vCPUs", "", fluidui.Input().BindValue(form.cpus), try.field("cpus")),
			input("Memory, in MiB", "", fluidui.Input().BindValue(form.memory), try.field("memory")),
			input("Disk, in GiB", "", fluidui.Input().BindValue(form.disk), try.field("disk")),
		)),
		card("",
			input("Ports", "The ports of it that are served on the web, one after another.", fluidui.Input().Placeholder("80, 8080").BindValue(form.ports), try.field("ports")),
			toggled("Its ports can be reached", "", form.ingress),
			toggled("It reaches the internet", "", form.egress),
			toggled("Its disk is kept across restarts", "", form.persistent),
			input("Kept", "", picked(options, "", form.kept), try.field("lifetime")),
		),
	)
}

// snapshotInput is the snapshot a VM is made from, if it is, among those the
// session may restore, anybody's with them: its kind is the snapshot's then,
// and so is its owner.
func snapshotInput(s scope, form *vmForm, refused fluidui.Ref[string]) fluidui.Element {
	const none = "none"

	may := s.session.access.Get().abilities
	of := listedBy(view{audience: audienceEveryone}, may.Snapshots)
	ready := read(s, 0, ask(s.app, of.way, func(ctx context.Context, c *workload.Client) ([]workload.SnapshotManifest, error) {
		all, err := c.Snapshots(ctx, "")

		return slices.DeleteFunc(all, func(snapshot workload.SnapshotManifest) bool {
			return snapshot.Status.State != snapshotReady || !may.Snapshot(snapshot.Metadata.UUID, of.own(s, snapshot.Metadata.OwnerUUID)).Restore.Open()
		}), err
	}))

	return slot[reading[[]workload.SnapshotManifest]](s, ready.state, func(s scope, r reading[[]workload.SnapshotManifest]) fluidui.Element {
		options := []fluidui.SelectOption{{Value: none, Label: "None"}}
		for _, snapshot := range r.Value {
			options = append(options, fluidui.SelectOption{Value: snapshot.Metadata.UUID, Label: snapshot.Metadata.Name + " (" + joined(snapshotKind(snapshot), sizeText(snapshot.Status.Disk), ownerText(s, snapshot.Metadata.OwnerUUID, snapshot.Owner, "of ")) + ")"})
		}

		pick := func(uuid string) {
			at := slices.IndexFunc(r.Value, func(snapshot workload.SnapshotManifest) bool { return snapshot.Metadata.UUID == uuid })
			if at < 0 {
				form.snapshot.Set("")

				return
			}

			form.kind.Set(snapshotKind(r.Value[at]))
			form.snapshot.Set(uuid)
		}

		chosen, placeholder := "", "None"

		switch asked := form.snapshot.Get(); {
		case len(asked) == 0:
		case r.Ready:
			pick(asked)
			chosen = form.snapshot.Get()
		case len(r.Failure) > 0:
			placeholder = "The snapshots could not be read"
		default:
			placeholder = "Reading…"
		}

		return input("From a snapshot", "Its kind and image are the snapshot's, and its disk at least as large.",
			fluidui.NewSelect(fluidui.SelectProps{Options: options, Placeholder: placeholder, Value: chosen, OnChange: pick}), refused)
	})
}
