package app

import (
	"context"
	"slices"
	"strconv"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"

	"github.com/Tarhche/cli/internal/workload"
)

// held is a page of what one of one's Docker VMs holds: its images, its
// volumes or its networks.
type held[T any] struct {
	title       string
	description string
	icon        lucide.Icon

	// none titles the page while the VM holds none, and hint says what to do
	// about it.
	none string
	hint string

	// trouble titles why they could not be read.
	trouble string

	load func(ctx context.Context, client *workload.Client, vm string) ([]T, error)

	// maker is what makes another, when the session may.
	maker *maker

	table func(s scope, vm string, reload func()) table[T]
}

// maker makes something in a Docker VM of a name.
type maker struct {
	// name is what is asked for, example one of it, and verb what making it
	// is called.
	name    string
	example string
	verb    string
	icon    lucide.Icon

	// trouble titles why it could not be made.
	trouble string

	// field is what the API calls the name.
	field string

	// extra is asked for beside the name.
	extra []fluidui.Element

	do func(ctx context.Context, client *workload.Client, vm, name string) error
}

// page is the page: the Docker VM it is of, what makes another, and what is
// there.
func (h held[T]) page(s scope) fluidui.Element {
	chosen := fluidui.NewProperty("")
	made := fluidui.NewProperty(0)

	tools := []fluidui.Element{dockerVMSelect(s, chosen).Basis(fluidui.Px(240)).Grow(1).MaxWidth(fluidui.Px(360))}
	refused := fluidui.FlexRow()

	if h.maker != nil {
		making, said := h.maker.element(s, chosen, func() { made.Update(func(n int) int { return n + 1 }) })
		tools, refused = append(tools, making), said
	}

	return fluidui.NewFlex(gapped(filling(), 10),
		header(h.title, h.description),
		fluidui.FlexRow(tools...).Wrap().Gap(12).Fluid().NoShrink(),
		refused,
		fillingSlot[string](s, chosen, func(s scope, vm string) fluidui.Element {
			if len(vm) == 0 {
				return fluidui.FlexRow()
			}

			return h.listing(s, vm, made)
		}),
	)
}

// listing is what vm holds, read again once another was made.
func (h held[T]) listing(s scope, vm string, made *fluidui.Property[int]) fluidui.Element {
	all := read(s, poll, ask(s.app, func(ctx context.Context, c *workload.Client) ([]T, error) { return h.load(ctx, c, vm) }))
	context.AfterFunc(s.ctx, made.Watch(func(int) { all.reload() }))

	return all.shown(s, h.trouble, func(s scope, records fluidui.Ref[[]T]) fluidui.Element {
		return filled(s, records, nothing(h.icon, h.none, h.hint), func(s scope) fluidui.Element {
			return h.table(s, vm, all.reload).element(s, records)
		})
	})
}

// element is the name of another, what makes it, and, apart, why it could
// not be made.
func (m *maker) element(s scope, vm fluidui.Ref[string], then func()) (element, refused fluidui.Element) {
	named := fluidui.NewProperty("")
	try := newAttempt(s)

	create := func() {
		try.do(s.estate(func(ctx context.Context, c *workload.Client) error { return m.do(ctx, c, vm.Get(), named.Get()) }), func() {
			named.Set("")
			then()
		})
	}

	control := fluidui.Input().Placeholder(m.example).BindValue(named).OnCommit(func(string) { create() })
	parts := append([]fluidui.Element{input(m.name, "", control, try.field(m.field)).Grow(1).Basis(fluidui.Px(180))}, m.extra...)

	return fluidui.FlexRow(append(parts, labelled(try.button(m.verb, m.icon, fluidui.Default, create)))...).Wrap().Gap(12).Grow(2).Basis(fluidui.Px(300)).MinWidth(fluidui.Px(0)),
		failureLine(m.trouble, try.failure)
}

// labelled puts something beside inputs, in line with them rather than with
// their names.
func labelled(control fluidui.Element) fluidui.Element {
	return fluidui.FlexColumn(fluidui.Text(" ").FontSize(13), control).Gap(6).NoShrink()
}

// dockerVMSelect is which of one's Docker VMs a page is of: the first that
// runs, at first.
func dockerVMSelect(s scope, chosen *fluidui.Property[string]) fluidui.Element {
	vms := read(s, 0, ask(s.app, func(ctx context.Context, c *workload.Client) ([]workload.VMManifest, error) { return c.DockerVMs(ctx) }))

	return slot[reading[[]workload.VMManifest]](s, vms.state, func(s scope, r reading[[]workload.VMManifest]) fluidui.Element {
		why := fluidui.NewProperty(r.Failure)

		if len(chosen.Get()) == 0 && len(r.Value) > 0 {
			at := max(0, slices.IndexFunc(r.Value, func(vm workload.VMManifest) bool { return vm.Status.State == "running" }))
			s.post(func() { chosen.Set(r.Value[at].Metadata.UUID) })
		}

		options, placeholder := dockerVMOptions(r)

		return input("Docker VM", "", picked(options, placeholder, chosen), why)
	})
}

// dockerVMOptions are one's Docker VMs to choose among, and what is said
// while none is chosen.
func dockerVMOptions(r reading[[]workload.VMManifest]) (options []fluidui.SelectOption, placeholder string) {
	for _, vm := range r.Value {
		options = append(options, fluidui.SelectOption{Value: vm.Metadata.UUID, Label: vmName(vm) + " (" + vm.Status.State + ")"})
	}

	switch {
	case !r.Ready && len(r.Failure) == 0:
		return options, "Reading your Docker VMs…"
	case len(options) == 0:
		return options, "You have no Docker VM"
	default:
		return options, "Choose one"
	}
}

// imageName is what an image is called.
func imageName(image workload.ImageManifest) string {
	tag := ""
	if len(image.Status.Tags) > 0 {
		tag = image.Status.Tags[0]
	}

	return firstOf(image.Spec.Reference, tag, image.Status.ID)
}

// shortID is as much of a docker id as tells it from another.
func shortID(id string) string {
	return id[:min(len(id), 19)]
}

// inUse marks what a container uses.
func inUse(used bool) []string {
	if used {
		return []string{"in use"}
	}

	return nil
}

// imagesPage are the images of one of one's Docker VMs.
func imagesPage(s scope) fluidui.Element {
	may := s.session.access.Get().abilities.Images
	h := held[workload.ImageManifest]{
		title: "Images", description: "What the containers of a Docker VM are made from.", icon: lucide.Layers,
		none: "No images", trouble: "Its images could not be read",
		load: func(ctx context.Context, c *workload.Client, vm string) ([]workload.ImageManifest, error) {
			return c.Images(ctx, vm)
		},
		table: func(s scope, vm string, reload func()) table[workload.ImageManifest] {
			return table[workload.ImageManifest]{
				key:     func(i workload.ImageManifest) string { return firstOf(i.Metadata.UUID, i.Status.ID) },
				icon:    func(workload.ImageManifest) lucide.Icon { return lucide.Layers },
				title:   imageName,
				heading: "Image",
				detail:  func(i workload.ImageManifest) string { return shortID(i.Status.ID) },
				brief:   func(i workload.ImageManifest) string { return joined(sizeText(i.Status.Size), ago(i.Status.CreatedAt)) },
				marks:   func(i workload.ImageManifest) []string { return inUse(i.Status.InUse) },
				fields: []field[workload.ImageManifest]{
					{title: "Size", width: 90, text: func(i workload.ImageManifest) string { return sizeText(i.Status.Size) }},
					{title: "Created", width: 110, text: func(i workload.ImageManifest) string { return ago(i.Status.CreatedAt) }},
				},
				state: func(i workload.ImageManifest) (string, string) {
					return i.Status.State, why(i.Status.Failure, i.Status.Reason)
				},
				actions: func(i workload.ImageManifest) []action {
					return offered(action{title: "Delete", icon: lucide.Trash, severe: true, do: when(may.Delete, func() {
						s.remove(deletion{kind: "image", name: imageName(i), force: "Delete it though a container uses it", then: reload,
							do: func(ctx context.Context, _, force bool) error {
								return s.estate(func(ctx context.Context, c *workload.Client) error {
									return c.DeleteImage(ctx, vm, firstOf(i.Metadata.UUID, i.Status.ID), force)
								})(ctx)
							},
						})
					})})
				},
			}
		},
	}

	if may.Create {
		h.hint = "Pull one, or run a container."
		h.maker = &maker{
			name: "Image to pull", example: "nginx:latest", verb: "Pull", icon: lucide.CloudDownload, trouble: "The image could not be pulled", field: "reference",
			do: func(ctx context.Context, c *workload.Client, vm, name string) error {
				_, err := c.PullImage(ctx, vm, trimmed(name))

				return err
			},
		}
	}

	return h.page(s)
}

// volumeName is what a volume is called in its Docker VM.
func volumeName(volume workload.VolumeManifest) string {
	return firstOf(volume.Spec.Name, volume.Status.Name, volume.Metadata.Name)
}

// volumesPage are the volumes of one of one's Docker VMs.
func volumesPage(s scope) fluidui.Element {
	may := s.session.access.Get().abilities.Volumes
	driver := func(v workload.VolumeManifest) string { return firstOf(v.Status.Driver, v.Spec.Driver, "local") }
	h := held[workload.VolumeManifest]{
		title: "Volumes", description: "What the containers of a Docker VM keep on its disk.", icon: lucide.Database,
		none: "No volumes", trouble: "Its volumes could not be read",
		load: func(ctx context.Context, c *workload.Client, vm string) ([]workload.VolumeManifest, error) {
			return c.Volumes(ctx, vm)
		},
		table: func(s scope, vm string, reload func()) table[workload.VolumeManifest] {
			return table[workload.VolumeManifest]{
				key:     func(v workload.VolumeManifest) string { return firstOf(v.Metadata.UUID, volumeName(v)) },
				icon:    func(workload.VolumeManifest) lucide.Icon { return lucide.Database },
				title:   volumeName,
				heading: "Name",
				brief:   func(v workload.VolumeManifest) string { return joined(driver(v), ago(v.Status.CreatedAt)) },
				marks:   func(v workload.VolumeManifest) []string { return inUse(v.Status.InUse) },
				fields: []field[workload.VolumeManifest]{
					{title: "Driver", width: 90, text: driver},
					{title: "Created", width: 110, text: func(v workload.VolumeManifest) string { return ago(v.Status.CreatedAt) }},
				},
				state: func(v workload.VolumeManifest) (string, string) {
					return v.Status.State, why(v.Status.Failure, v.Status.Reason)
				},
				actions: func(v workload.VolumeManifest) []action {
					name := volumeName(v)

					return offered(action{title: "Delete", icon: lucide.Trash, severe: true, do: when(may.Delete, func() {
						s.remove(deletion{kind: "volume", name: name, description: "What is in it goes with it.", force: "Delete it though a container uses it", then: reload,
							dependents: ask(s.app, func(ctx context.Context, c *workload.Client) (workload.Removal, error) {
								return c.VolumeDependents(ctx, vm, name)
							}),
							do: func(ctx context.Context, cascade, force bool) error {
								return s.estate(func(ctx context.Context, c *workload.Client) error {
									_, err := c.DeleteVolume(ctx, vm, name, force, cascade)

									return err
								})(ctx)
							},
						})
					})})
				},
			}
		},
	}

	if may.Create {
		h.hint = "Create one for a container to keep what it writes."
		h.maker = &maker{
			name: "Volume to create", example: "data", verb: "Create", icon: lucide.Plus, trouble: "The volume could not be created", field: "name",
			do: func(ctx context.Context, c *workload.Client, vm, name string) error {
				_, err := c.CreateVolume(ctx, vm, workload.CreateVolumeRequest{Name: trimmed(name)})

				return err
			},
		}
	}

	return h.page(s)
}

// predefinedNetworks are the networks docker makes for itself, which are
// not anybody's to remove.
var predefinedNetworks = []string{"bridge", "host", "none"}

// networkName is what a network is called in its Docker VM.
func networkName(network workload.NetworkManifest) string {
	return firstOf(network.Spec.Name, network.Status.Name, network.Metadata.Name)
}

// networkID is what identifies a network in its Docker VM.
func networkID(network workload.NetworkManifest) string {
	return firstOf(network.Metadata.UUID, network.Status.ID, network.Spec.Name)
}

// networksPage are the docker networks of one of one's Docker VMs.
func networksPage(s scope) fluidui.Element {
	may := s.session.access.Get().abilities.Networks
	driver := func(n workload.NetworkManifest) string { return firstOf(n.Status.Driver, n.Spec.Driver, "bridge") }
	internal := func(n workload.NetworkManifest) string {
		if n.Status.Internal || n.Spec.Internal {
			return "internal"
		}

		return ""
	}

	h := held[workload.NetworkManifest]{
		title: "Networks", description: "How the containers of a Docker VM reach one another.", icon: lucide.Network,
		none: "No networks", trouble: "Its networks could not be read",
		load: func(ctx context.Context, c *workload.Client, vm string) ([]workload.NetworkManifest, error) {
			return c.Networks(ctx, vm)
		},
		table: func(s scope, vm string, reload func()) table[workload.NetworkManifest] {
			return table[workload.NetworkManifest]{
				key:     networkID,
				icon:    func(workload.NetworkManifest) lucide.Icon { return lucide.Network },
				title:   networkName,
				heading: "Name",
				detail:  internal,
				brief: func(n workload.NetworkManifest) string {
					return joined(driver(n), internal(n), counted(len(n.Status.Containers), "container"))
				},
				marks: func(n workload.NetworkManifest) []string {
					if slices.Contains(predefinedNetworks, networkName(n)) {
						return []string{"Docker's own"}
					}

					return nil
				},
				fields: []field[workload.NetworkManifest]{
					{title: "Driver", width: 90, text: driver},
					{title: "Containers", width: 90, text: func(n workload.NetworkManifest) string { return strconv.Itoa(len(n.Status.Containers)) }},
					{title: "Created", width: 110, text: func(n workload.NetworkManifest) string { return ago(n.Status.CreatedAt) }},
				},
				state: func(n workload.NetworkManifest) (string, string) {
					return n.Status.State, why(n.Status.Failure, n.Status.Reason)
				},
				actions: func(n workload.NetworkManifest) []action {
					id := networkID(n)
					removable := may.Delete && !slices.Contains(predefinedNetworks, networkName(n))

					return offered(action{title: "Delete", icon: lucide.Trash, severe: true, do: when(removable, func() {
						s.remove(deletion{kind: "network", name: networkName(n), then: reload,
							dependents: ask(s.app, func(ctx context.Context, c *workload.Client) (workload.Removal, error) {
								return c.NetworkDependents(ctx, vm, id)
							}),
							do: func(ctx context.Context, cascade, _ bool) error {
								return s.estate(func(ctx context.Context, c *workload.Client) error {
									_, err := c.DeleteNetwork(ctx, vm, id, cascade)

									return err
								})(ctx)
							},
						})
					})})
				},
			}
		},
	}

	if may.Create {
		isolated := fluidui.NewProperty(false)
		h.hint = "Create one for containers to reach one another on."
		h.maker = &maker{
			name: "Network to create", example: "backend", verb: "Create", icon: lucide.Plus, trouble: "The network could not be created", field: "name",
			extra: []fluidui.Element{labelled(row(8, fluidui.Switch().BindChecked(isolated).AccessibleName("Internal"), body("Internal")).MinHeight(fluidui.Px(32)))},
			do: func(ctx context.Context, c *workload.Client, vm, name string) error {
				_, err := c.CreateNetwork(ctx, vm, workload.CreateNetworkRequest{Name: trimmed(name), Internal: isolated.Get()})

				return err
			},
		}
	}

	return h.page(s)
}
