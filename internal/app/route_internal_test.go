package app

import (
	"testing"

	"github.com/stretchr/testify/assert"

	accesspkg "github.com/Tarhche/cli/internal/access"
	"github.com/Tarhche/cli/internal/desktop"
)

func TestViewUnder(t *testing.T) {
	t.Parallel()

	for want, views := range map[string][]view{
		pageVMs:          {{page: pageVMs}, {page: pageVM, vm: "v-1"}, {page: pageCreateVM}},
		pageContainers:   {{page: pageContainers}, {page: pageContainer, vm: "v-1", id: "c-1"}, {page: pageRunContainer}},
		pageStacks:       {{page: pageStacks}, {page: pageStack, id: "s-1"}, {page: pageDeployStack}},
		"resource:page":  {{page: pageResource, name: "page"}, {page: pageResource, name: "page", audience: audienceSpam}},
		pageFiles:        {{page: pageFiles}},
		pageForwards:     {{page: pageForwards}},
		"resource:audit": {{page: pageResource, name: "audit"}},
	} {
		for _, v := range views {
			assert.Equal(t, want, v.under(), "%+v", v)
		}
	}
}

func TestAccessAllows(t *testing.T) {
	t.Parallel()

	t.Run("nobody sees what no permission lets them, but where the app starts", func(t *testing.T) {
		t.Parallel()

		for _, page := range []string{
			pageContainers, pageContainer, pageRunContainer, pageVMs, pageVM, pageCreateVM, pageImages, pageVolumes, pageNetworks,
			pageStacks, pageStack, pageDeployStack, pageSnapshots, pageForwards, pageFiles, pageResource, "elsewhere",
		} {
			assert.False(t, access{}.allows(view{page: page}), page)
		}

		assert.True(t, access{}.allows(home))
	})

	t.Run("each page goes by what it asks, of one's own or of everybody's", func(t *testing.T) {
		t.Parallel()

		for page, either := range map[string][][]string{
			pageContainers:   {{"self.workload.containers.index"}, {"workload.containers.index"}},
			pageContainer:    {{"self.workload.containers.show"}, {"workload.containers.show"}},
			pageRunContainer: {{"workload.containers.create", "self.workload.vms.index"}},
			pageVMs:          {{"self.workload.vms.index"}, {"workload.vms.index"}},
			pageVM:           {{"self.workload.vms.show"}, {"workload.vms.show"}},
			pageCreateVM:     {{"workload.vms.create"}, {"self.workload.snapshots.index", "self.workload.snapshots.restore"}},
			pageImages:       {{"self.workload.containers.index", "self.workload.vms.index"}, {"workload.containers.index", "workload.vms.index"}},
			pageStacks:       {{"self.workload.stacks.index"}, {"workload.stacks.index"}},
			pageStack:        {{"self.workload.stacks.show"}, {"workload.stacks.show"}},
			pageDeployStack:  {{"workload.stacks.create", "self.workload.vms.index"}},
			pageSnapshots:    {{"self.workload.snapshots.index"}, {"workload.snapshots.index"}},
			pageFiles:        {{"self.files.index"}, {"files.index"}},
			pageForwards:     {{"self.workload.vms.index", "self.workload.vms.forward"}, {"self.workload.containers.index", "self.workload.vms.exec"}},
		} {
			for _, permissions := range either {
				assert.True(t, allowing(permissions...).allows(view{page: page, vm: "v-1", id: "x-1"}), "%s by %v", page, permissions)
			}
		}

		assert.False(t, allowing("self.workload.vms.index").allows(view{page: pageForwards}), "ports are forwarded under a permission of their own")
	})

	t.Run("one thing is seen by who may see that one", func(t *testing.T) {
		t.Parallel()

		may := access{abilities: desktop.NewAbilities(accesspkg.Access{Subject: me, Statements: []accesspkg.Statement{
			{Effect: "allow", Action: "workload.vms.show", Resources: []string{"*"}},
			{Effect: "disallow", Action: "workload.vms.show", Resources: []string{"v-2"}},
		}})}

		assert.True(t, may.allows(view{page: pageVM, vm: "v-1"}))
		assert.False(t, may.allows(view{page: pageVM, vm: "v-2"}))
	})

	t.Run("a resource is seen by who may list any of it", func(t *testing.T) {
		t.Parallel()

		may := access{definitions: []desktop.ResourceDefinition{{Name: "page", Audiences: []string{audienceMine}}, {Name: "comment", Spam: true}, {Name: "user"}}}

		assert.True(t, may.allows(view{page: pageResource, name: "page"}))
		assert.True(t, may.allows(view{page: pageResource, name: "comment"}))
		assert.False(t, may.allows(view{page: pageResource, name: "user"}))
		assert.False(t, may.allows(view{page: pageResource, name: "unknown"}))
	})
}

func TestAccessSections(t *testing.T) {
	t.Parallel()

	may := access{
		abilities: allowing("self.workload.vms.index", "self.files.index").abilities,
		definitions: []desktop.ResourceDefinition{
			{Name: "page", Title: "Pages", Section: "Content", Audiences: []string{audienceMine}},
			{Name: "exam", Title: "Exams", Section: "Learning", Audiences: []string{audienceMine}},
			{Name: "file", Title: "Files", Section: "Content", Audiences: []string{audienceMine}},
			{Name: "user", Title: "Users", Section: "People"},
			{Name: "novelty", Title: "Novelties", Audiences: []string{audienceMine}},
		},
	}

	titles := map[string][]string{}
	order := []string{}

	for _, s := range may.sections() {
		order = append(order, s.title)
		for _, p := range s.places {
			titles[s.title] = append(titles[s.title], p.title)
		}
	}

	assert.Equal(t, []string{"", "Workloads", "Content", "Learning", "Other"}, order)
	assert.Equal(t, map[string][]string{"": {"Dashboard"}, "Workloads": {"VMs"}, "Content": {"Pages", "Files"}, "Learning": {"Exams"}, "Other": {"Novelties"}}, titles)

	assert.Len(t, access{}.sections(), 1, "a session that may see nothing is shown where the app starts")
}

func TestTrail(t *testing.T) {
	t.Parallel()

	vms := view{page: pageVMs}
	vm := view{page: pageVM, vm: "v-1"}
	form := view{page: pageCreateVM}

	t.Run("back goes where one came from, and home from there", func(t *testing.T) {
		t.Parallel()

		gone := newTrail()
		gone.open(vms)
		gone.open(vm)
		gone.open(vm)
		assert.Equal(t, vm, gone.at.Get())

		gone.back()
		assert.Equal(t, vms, gone.at.Get(), "the same place twice is one step")

		gone.clear()
		gone.open(vm)
		gone.back()
		assert.Equal(t, home, gone.at.Get())
	})

	t.Run("what is replaced is not gone back to", func(t *testing.T) {
		t.Parallel()

		gone := newTrail()
		gone.open(vms)
		gone.open(form)
		gone.replace(vm)
		assert.Equal(t, vm, gone.at.Get())

		gone.back()
		assert.Equal(t, vms, gone.at.Get())
	})

	t.Run("filters tell places apart", func(t *testing.T) {
		t.Parallel()

		assert.True(t, view{page: pageResource, filters: map[string]string{"a": "1"}}.is(view{page: pageResource, filters: map[string]string{"a": "1"}}))
		assert.False(t, view{page: pageResource, filters: map[string]string{"a": "1"}}.is(view{page: pageResource}))
	})
}
