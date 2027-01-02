package app

import (
	"testing"

	"github.com/stretchr/testify/assert"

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

	yes := desktop.KindAbilities{List: true, Show: true, Create: true}

	t.Run("nobody sees what no permission lets them", func(t *testing.T) {
		t.Parallel()

		for _, page := range []string{
			pageContainers, pageContainer, pageRunContainer, pageVMs, pageVM, pageCreateVM, pageImages, pageVolumes, pageNetworks,
			pageStacks, pageStack, pageDeployStack, pageSnapshots, pageForwards, pageFiles, pageResource, "elsewhere",
		} {
			assert.False(t, access{}.allows(view{page: page}), page)
		}
	})

	t.Run("each page goes by what it asks", func(t *testing.T) {
		t.Parallel()

		may := access{abilities: desktop.Abilities{VMs: yes, Containers: yes, Images: yes, Networks: yes, Volumes: yes, Stacks: yes, Snapshots: yes, Files: desktop.FileAbilities{Mine: true}}}

		for _, page := range []string{
			pageContainers, pageContainer, pageRunContainer, pageVMs, pageVM, pageCreateVM, pageImages, pageVolumes, pageNetworks,
			pageStacks, pageStack, pageDeployStack, pageSnapshots, pageFiles,
		} {
			assert.True(t, may.allows(view{page: page}), page)
		}

		assert.False(t, may.allows(view{page: pageForwards}), "ports are forwarded under a permission of their own")
	})

	t.Run("a VM may be made of a snapshot by who may create none", func(t *testing.T) {
		t.Parallel()

		assert.True(t, access{abilities: desktop.Abilities{Snapshots: desktop.KindAbilities{List: true, Restore: true}}}.allows(view{page: pageCreateVM}))
	})

	t.Run("ports are forwarded into a VM or a container", func(t *testing.T) {
		t.Parallel()

		assert.True(t, access{abilities: desktop.Abilities{VMs: desktop.KindAbilities{List: true, Forward: true}}}.allows(view{page: pageForwards}))
		assert.True(t, access{abilities: desktop.Abilities{Containers: desktop.KindAbilities{List: true, Exec: true}}}.allows(view{page: pageForwards}))
		assert.False(t, access{abilities: desktop.Abilities{VMs: desktop.KindAbilities{Forward: true}}}.allows(view{page: pageForwards}))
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
		abilities: desktop.Abilities{VMs: desktop.KindAbilities{List: true}, Files: desktop.FileAbilities{Mine: true}},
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

	assert.Equal(t, []string{"Workloads", "Content", "Learning", "Other"}, order)
	assert.Equal(t, map[string][]string{"Workloads": {"VMs"}, "Content": {"Pages", "Files"}, "Learning": {"Exams"}, "Other": {"Novelties"}}, titles)

	home, known := may.home()
	assert.True(t, known)
	assert.Equal(t, view{page: pageVMs}, home)

	_, known = access{}.home()
	assert.False(t, known, "a session that may see nothing has no home")
}

func TestTrail(t *testing.T) {
	t.Parallel()

	home := view{page: pageVMs}
	vm := view{page: pageVM, vm: "v-1"}
	form := view{page: pageCreateVM}

	t.Run("back goes where one came from, and home from there", func(t *testing.T) {
		t.Parallel()

		gone := newTrail()
		gone.open(home)
		gone.open(vm)
		gone.open(vm)
		assert.Equal(t, vm, gone.at.Get())

		gone.back(home)
		assert.Equal(t, home, gone.at.Get(), "the same place twice is one step")

		gone.clear()
		gone.open(vm)
		gone.back(home)
		assert.Equal(t, home, gone.at.Get())
	})

	t.Run("what is replaced is not gone back to", func(t *testing.T) {
		t.Parallel()

		gone := newTrail()
		gone.open(home)
		gone.open(form)
		gone.replace(vm)
		assert.Equal(t, vm, gone.at.Get())

		gone.back(view{page: pageFiles})
		assert.Equal(t, home, gone.at.Get())
	})

	t.Run("filters tell places apart", func(t *testing.T) {
		t.Parallel()

		assert.True(t, view{page: pageResource, filters: map[string]string{"a": "1"}}.is(view{page: pageResource, filters: map[string]string{"a": "1"}}))
		assert.False(t, view{page: pageResource, filters: map[string]string{"a": "1"}}.is(view{page: pageResource}))
	})
}
