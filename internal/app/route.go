package app

import (
	"maps"
	"slices"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"

	accesspkg "github.com/Tarhche/cli/internal/access"
	"github.com/Tarhche/cli/internal/desktop"
)

// The pages of the app.
const (
	pageOverview     = "overview"
	pageContainers   = "containers"
	pageContainer    = "container"
	pageRunContainer = "run-container"
	pageVMs          = "vms"
	pageVM           = "vm"
	pageCreateVM     = "create-vm"
	pageImages       = "images"
	pageVolumes      = "volumes"
	pageNetworks     = "networks"
	pageStacks       = "stacks"
	pageStack        = "stack"
	pageDeployStack  = "deploy-stack"
	pageSnapshots    = "snapshots"
	pageForwards     = "forwards"
	pageFiles        = "files"
	pageResource     = "resource"
)

// The audiences a resource's listing is shown for.
const (
	audienceMine     = "mine"
	audienceEveryone = "everyone"
	audienceSpam     = "spam"
)

// The resources that have pages of their own, rather than the one every
// resource has.
const (
	resourceSession = "session"
	resourceFile    = "file"
)

// view is where the app is: a page, and what it shows.
type view struct {
	page string

	// vm is the VM the page is of, or is to start with, and id the container
	// of it, the stack or the snapshot.
	vm string
	id string

	// name is the resource a listing is of, audience whose any listing is, and
	// filters what narrows it.
	name     string
	audience string
	filters  map[string]string
}

// is reports whether both are the same place.
func (v view) is(other view) bool {
	return v.page == other.page && v.vm == other.vm && v.id == other.id && v.name == other.name && v.audience == other.audience && maps.Equal(v.filters, other.filters)
}

// under is the page of the navigation a view is under: what shows one is
// under the listing it is in.
func (v view) under() string {
	switch v.page {
	case pageVM, pageCreateVM:
		return pageVMs
	case pageContainer, pageRunContainer:
		return pageContainers
	case pageStack, pageDeployStack:
		return pageStacks
	case pageResource:
		return resourcePlace(v.name)
	default:
		return v.page
	}
}

// resourcePlace is the place of a resource in the navigation.
func resourcePlace(name string) string {
	return pageResource + ":" + name
}

// access is what the session may see and do, as its roles say: what to
// offer, as the estate decides every request.
type access struct {
	may         accesspkg.Access
	definitions []desktop.ResourceDefinition
	abilities   desktop.Abilities
}

// definition is the resource of that name.
func (a access) definition(name string) (desktop.ResourceDefinition, bool) {
	for _, d := range a.definitions {
		if d.Name == name {
			return d, true
		}
	}

	return desktop.ResourceDefinition{}, false
}

// allows reports whether the session may see a view: where the app starts,
// which every one may, a page it may list, one it may read, or a form it may
// send.
func (a access) allows(v view) bool {
	may := a.abilities

	switch v.page {
	case pageOverview:
		return true
	case pageContainers:
		return may.Containers.Any()
	case pageVMs:
		return may.VMs.Any()
	case pageImages, pageVolumes, pageNetworks:
		return may.Held.Any()
	case pageStacks:
		return may.Stacks.Any()
	case pageSnapshots:
		return may.Snapshots.Any()
	case pageForwards:
		return len(forwardKinds(may)) > 0
	case pageFiles:
		return may.Files.Any()
	case pageContainer:
		return may.ReadContainer(v.id).Open()
	case pageRunContainer:
		return may.RunContainer
	case pageVM:
		return may.ReadVM(v.vm).Open()
	case pageCreateVM:
		return may.CreateVM || may.RestoreSnapshots
	case pageStack:
		return may.ReadStack(v.id).Open()
	case pageDeployStack:
		return may.DeployStack
	case pageResource:
		d, known := a.definition(v.name)

		return known && listed(d)
	default:
		return false
	}
}

// listed reports whether the session may list any of a resource.
func listed(d desktop.ResourceDefinition) bool {
	return len(d.Audiences) > 0 || d.Spam
}

// place is somewhere the navigation goes.
type place struct {
	title string
	icon  lucide.Icon
	view  view
}

// section is a part of the navigation, under a title when it has one.
type section struct {
	title  string
	places []place
}

// workloadPlaces are the pages of the workload, in the order they are
// offered.
var workloadPlaces = []place{
	{title: "Containers", icon: lucide.Box, view: view{page: pageContainers}},
	{title: "VMs", icon: lucide.Server, view: view{page: pageVMs}},
	{title: "Images", icon: lucide.Layers, view: view{page: pageImages}},
	{title: "Volumes", icon: lucide.Database, view: view{page: pageVolumes}},
	{title: "Networks", icon: lucide.Network, view: view{page: pageNetworks}},
	{title: "Stacks", icon: lucide.Boxes, view: view{page: pageStacks}},
	{title: "Snapshots", icon: lucide.Camera, view: view{page: pageSnapshots}},
	{title: "Port forwards", icon: lucide.Cable, view: view{page: pageForwards}},
}

// resourceIcons are the icons of the resources, by name.
var resourceIcons = map[string]lucide.Icon{
	"page":             lucide.FileText,
	"element":          lucide.Blocks,
	"comment":          lucide.MessageSquare,
	"file":             lucide.Folder,
	"bookmark":         lucide.Bookmark,
	"user":             lucide.Users,
	"role":             lucide.ShieldCheck,
	"subscription":     lucide.CreditCard,
	"session":          lucide.MonitorSmartphone,
	"language":         lucide.Languages,
	"permission":       lucide.KeyRound,
	"audit-log":        lucide.ScrollText,
	"contact":          lucide.Mail,
	"question":         lucide.CircleQuestionMark,
	"exam":             lucide.ClipboardList,
	"attendable-exam":  lucide.ClipboardPen,
	"exam-attempt":     lucide.ClipboardCheck,
	"license-template": lucide.LayoutTemplate,
	"license":          lucide.Award,
}

// sections are the parts of the navigation the session may see: where the
// app starts, the workload's, then one of each section the resources name,
// in the order they are first named.
func (a access) sections() []section {
	sections := []section{{places: []place{{title: "Dashboard", icon: lucide.LayoutDashboard, view: home}}}}

	offer := func(title string, p place) {
		if !a.allows(p.view) {
			return
		}

		at := slices.IndexFunc(sections, func(s section) bool { return s.title == title })
		if at < 0 {
			sections = append(sections, section{title: title})
			at = len(sections) - 1
		}

		sections[at].places = append(sections[at].places, p)
	}

	for _, p := range workloadPlaces {
		offer("Workloads", p)
	}

	for _, d := range a.definitions {
		icon, known := resourceIcons[d.Name]
		if !known {
			icon = lucide.FileText
		}

		to := view{page: pageResource, name: d.Name}
		if d.Name == resourceFile {
			to = view{page: pageFiles}
		}

		title := d.Section
		if len(title) == 0 {
			title = "Other"
		}

		offer(title, place{title: d.Title, icon: icon, view: to})
	}

	return sections
}

// trail are the views gone through, the one shown last.
type trail struct {
	gone []view
	at   *fluidui.Property[view]
}

func newTrail() *trail {
	return &trail{at: fluidui.NewProperty(view{})}
}

// open goes to a view, unless it is the one shown.
func (h *trail) open(v view) {
	if len(h.gone) > 0 && h.gone[len(h.gone)-1].is(v) {
		return
	}

	h.gone = append(h.gone, v)
	h.at.Set(v)
}

// back goes to the view before, or home when there is none.
func (h *trail) back() {
	if len(h.gone) > 1 {
		h.gone = h.gone[:len(h.gone)-1]
	} else {
		h.gone = []view{home}
	}

	h.at.Set(h.gone[len(h.gone)-1])
}

// replace goes to a view in place of the one shown, which there is nothing
// to go back to.
func (h *trail) replace(v view) {
	if len(h.gone) > 0 {
		h.gone = h.gone[:len(h.gone)-1]
	}

	h.open(v)
	h.at.Set(v)
}

// clear forgets where the app was.
func (h *trail) clear() {
	h.gone = nil
	h.at.Set(view{})
}
