package app

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	testify "github.com/stretchr/testify/mock"
	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/Tarhche/cli/internal/desktop"
	"github.com/Tarhche/cli/internal/workload/workloadtest"
)

func TestResources(t *testing.T) {
	t.Parallel()

	const (
		mine     = "/api/dashboard/my/pages"
		everyone = "/api/dashboard/pages"
	)

	// titled is a page, in the one language it is in.
	titled := func(title string) workloadtest.Object {
		return workloadtest.Object{"correlation_uuid": "p-1", "corrolated_items": []workloadtest.Object{{
			"language": workloadtest.Object{"code": "en"}, "title": title, "pattern": "/hello", "author": workloadtest.Object{"name": "Ada Example"}, "published_at": workloadtest.Created(),
		}}}
	}

	post := titled("Hello world")

	t.Run("one's own are listed, and everybody's", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, api: workloadtest.New().
			On(http.MethodGet, mine, http.StatusOK, workloadtest.Page(post)).
			On(http.MethodGet, everyone, http.StatusOK, workloadtest.Page(titled("Another page")))})
		w.press("Pages")
		w.see("Hello world")
		w.press("Everybody's")
		w.see("Another page")
		w.gone("Hello world")
	})

	t.Run("one is deleted once that is confirmed", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, api: workloadtest.New().
			On(http.MethodGet, mine, http.StatusOK, workloadtest.Page(post)).
			On(http.MethodGet, mine, http.StatusOK, workloadtest.Page()).
			On(http.MethodDelete, mine+"/p-1/en", http.StatusNoContent, nil)})
		w.press("Pages")
		w.choose("What to do with Hello world", "Delete")
		w.see("Delete Hello world?")
		w.press("Delete", fluidui.AccessibilityButton)
		w.sent(http.MethodDelete, mine+"/p-1/en")
		w.see("No pages")
	})

	t.Run("the pages of a listing are turned", func(t *testing.T) {
		t.Parallel()

		listing := workloadtest.Page(post).With("pagination", workloadtest.Object{"total_pages": 3, "current_page": 1})
		w := open(t, estate{permissions: granted, api: workloadtest.New().On(http.MethodGet, mine, http.StatusOK, listing)})
		w.press("Pages")
		w.see("Hello world")
		w.press("2")
		w.until("its second page", func() bool {
			asked, _ := w.api.Sent(http.MethodGet, mine)

			return asked.Query.Get("page") == "2"
		})
	})

	t.Run("a form is the website's", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, web: "https://tarhche.example", api: workloadtest.New().On(http.MethodGet, mine, http.StatusOK, workloadtest.Page(post))})
		w.press("Pages")
		w.device.On("OpenURL", testify.MatchedBy(func(address string) bool { return address == "https://tarhche.example/dashboard/pages/new" })).Return(nil).Once()
		w.press("New page")
		w.did()
	})
}

func TestAsking(t *testing.T) {
	t.Parallel()

	asked := asking{listing: audienceMine, page: 3, cursors: []string{"a", "b"}, filters: map[string]string{"state": "new"}}

	assert.Equal(t, desktop.ListQuery{Page: 3, Cursor: "b", Filters: map[string]string{"state": "new"}}, asked.query())
	assert.Equal(t, desktop.ListQuery{Page: 1, Filters: map[string]string{"state": "new"}}, asked.anew().query())

	asked.listing = audienceSpam
	assert.Equal(t, desktop.ListQuery{Page: 1, Spam: true}, asked.anew().query(), "spam is not narrowed")
}

func TestActionsOf(t *testing.T) {
	t.Parallel()

	d := desktop.ResourceDefinition{Actions: []desktop.ResourceAction{
		{Name: "approve", Keyed: true, Allowed: true, Title: "everybody's"},
		{Name: "approve", Keyed: true, Allowed: true, Mine: true, Title: "mine"},
		{Name: "hide", Keyed: true, Title: "not allowed"},
		{Name: "clear", Allowed: true, Title: "of all"},
	}}

	titles := func(actions []desktop.ResourceAction) []string {
		said := make([]string, len(actions))
		for i, a := range actions {
			said[i] = a.Title
		}

		return said
	}

	assert.Equal(t, []string{"everybody's"}, titles(actionsOf(d, true, true)))
	assert.Equal(t, []string{"mine"}, titles(actionsOf(d, false, true)))
	assert.Equal(t, []string{"of all"}, titles(actionsOf(d, true, false)))
	assert.Empty(t, actionsOf(d, false, false), "what is asked of everybody's is not of one's own")
}

func TestFiltersOf(t *testing.T) {
	t.Parallel()

	d := desktop.ResourceDefinition{Filters: []desktop.ResourceFilter{{Name: "state"}, {Name: "user", Audiences: []string{audienceEveryone}}}, Audiences: []string{audienceMine}, Spam: true}

	assert.Len(t, filtersOf(d, audienceEveryone), 2)
	assert.Len(t, filtersOf(d, audienceMine), 1)
	assert.Empty(t, filtersOf(d, audienceSpam))
	assert.Equal(t, []string{audienceMine, audienceSpam}, listingsOf(d))
}

func TestSessions(t *testing.T) {
	t.Parallel()

	const sessionsPath = "/api/dashboard/profile/sessions"

	here := workloadtest.Object{"uuid": "x-1", "current": true, "last_activity": workloadtest.Object{"at": workloadtest.Created()}, "device": workloadtest.Object{"browser": "Firefox", "browser_version": "140.0", "os": "macOS", "type": "desktop"}}
	phone := workloadtest.Object{"uuid": "x-2", "ip": "192.0.2.7", "device": workloadtest.Object{"browser": "Safari", "browser_version": "19.1", "os": "iOS", "type": "mobile"}, "last_activity": workloadtest.Object{"at": workloadtest.Created()}}

	t.Run("another is looked into and terminated", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, size: tallSize, api: workloadtest.New().
			On(http.MethodGet, sessionsPath, http.StatusOK, workloadtest.Page(here, phone)).
			On(http.MethodGet, sessionsPath, http.StatusOK, workloadtest.Page(here)).
			On(http.MethodDelete, sessionsPath+"/x-2", http.StatusNotFound, nil)})
		w.press("Sessions")
		w.see("Firefox 140")
		w.see("192.0.2.7 · Last active 3 hours ago")
		w.press("Details")
		w.press("Terminate session", fluidui.AccessibilityButton)
		w.see("Terminate Safari 19 (iOS · Phone)?")
		w.press("Terminate session", fluidui.AccessibilityButton)
		w.sent(http.MethodDelete, sessionsPath+"/x-2")
		w.see("The session was terminated")
		w.see("Your account is not signed in anywhere else.")
	})

	t.Run("all others are terminated at once", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, size: tallSize, api: workloadtest.New().
			On(http.MethodGet, sessionsPath, http.StatusOK, workloadtest.Page(here, phone)).
			On(http.MethodDelete, sessionsPath+"/others", http.StatusNoContent, nil)})
		w.press("Sessions")
		w.press("Terminate all others")
		w.see("There is 1 other session. Only this device stays signed in.")
		w.press("Terminate all others", fluidui.AccessibilityButton)
		w.sent(http.MethodDelete, sessionsPath+"/others")
		w.see("All other sessions were terminated")
	})
}

func TestSignedIn(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "Unknown device", signedIn{}.title())
	assert.Equal(t, "Chrome 140 (Pixel 9 · Android 16 · Phone)", signedIn{Device: device{Browser: "Chrome", BrowserVersion: "140.0.1", Model: "Pixel 9", OS: "Android", OSVersion: "16", Type: "mobile"}}.title())
	assert.Equal(t, "Active now", signedIn{Current: true}.activity())
}
