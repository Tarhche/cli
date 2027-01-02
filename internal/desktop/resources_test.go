package desktop_test

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tarhche/cli/internal/access"
	"github.com/Tarhche/cli/internal/api"
	"github.com/Tarhche/cli/internal/desktop"
	"github.com/Tarhche/cli/internal/resource"
)

// pages are a resource keyed by two fields, with a table of its own and
// both audiences, one's own reading through everybody's routes where it has
// none.
var pages = resource.Definition{
	Name:        "page",
	Plural:      "pages",
	Title:       "Pages",
	Description: "What is written",
	Section:     resource.SectionContent,
	Key:         []string{"correlation_uuid", "language_code"},
	Everyone: resource.Paths{
		List:   "/api/dashboard/pages",
		Get:    "/api/dashboard/pages/{correlation_uuid}/{language_code}",
		Create: "/api/dashboard/pages",
		Update: "/api/dashboard/pages",
		Delete: "/api/dashboard/pages/{correlation_uuid}/{language_code}",

		Revisions: "/api/dashboard/pages/{correlation_uuid}/{language_code}/revisions",
	},
	Mine: resource.Paths{
		List: "/api/dashboard/my/pages",
		Get:  "/api/dashboard/my/pages/{correlation_uuid}/{language_code}",
	},
	Table:   `{{.correlation_uuid}}\t{{.language_code}}\t{{.title}}\t{{.views}}`,
	Headers: map[string]string{"correlation_uuid": "ID", "language_code": "LANGUAGE"},
	App: resource.App{
		New: resource.New{Name: "New page", Path: "/dashboard/pages/new"},
		Links: []resource.Link{
			{Name: "View page", Kind: resource.LinkView, Site: resource.SiteWeb, Path: `{{if .published}}/{{.language_code}}/pages/{{.correlation_uuid}}{{end}}`},
			{Name: "Edit page", Kind: resource.LinkEdit, Site: resource.SiteWeb, Path: `/dashboard/pages/{{.correlation_uuid}}/{{.language_code}}`, Requires: []resource.Operation{resource.OperationGet, resource.OperationUpdate}},
			{Name: "Revisions", Kind: resource.LinkList, Site: resource.SiteWeb, Path: `/dashboard/pages/{{.correlation_uuid}}/{{.language_code}}/revisions`, Requires: []resource.Operation{resource.OperationRevisions}},
			{Name: "Cover", Kind: resource.LinkView, Site: resource.SiteAPI, Path: `/files/{{.cover}}`, Audiences: []resource.Audience{resource.AudienceEveryone}},
		},
	},
}

// messages are a resource keyed by its uuid, with no table of its own, and
// actions of each audience.
var messages = resource.Definition{
	Name:     "message",
	Plural:   "messages",
	Title:    "Messages",
	Section:  resource.SectionAdministration,
	Key:      []string{"uuid"},
	Everyone: resource.Paths{List: "/api/dashboard/contact-us", Update: "/api/dashboard/contact-us/{uuid}"},
	Spam:     "/api/dashboard/contact-us/spam",
	Actions: []resource.Action{
		{Name: "read", Description: "Marks it read", Method: http.MethodPut, Path: "/api/dashboard/contact-us/{uuid}/read", Title: "Mark as read", When: `{{not .read}}`},
		{Name: "archive", Path: "/api/dashboard/contact-us/{uuid}/archive", Title: "Archive", Confirm: "Archive it?", When: `{{not .spam}}`},
		{Name: "resend", Path: "/api/dashboard/my/contact-us/{uuid}/resend", Mine: true, Title: "Send again"},
		{Name: "activity", Method: http.MethodGet, Path: "/api/dashboard/contact-us/activity"},
		{Name: "activity", Method: http.MethodGet, Path: "/api/dashboard/my/contact-us/activity", Mine: true, Title: "Activity"},
		{Name: "shred", Path: "/api/dashboard/contact-us/{uuid}/shred"},
	},
	App: resource.App{Protected: `{{.pinned}}`},
}

// exams are a resource whose rows lead to a listing of another, filtered.
var exams = resource.Definition{
	Name:     "exam",
	Plural:   "exams",
	Title:    "Exams",
	Section:  resource.SectionLearning,
	Key:      []string{"uuid"},
	Everyone: resource.Paths{List: "/api/dashboard/exams"},
	App: resource.App{
		Links: []resource.Link{{Name: "Attempts", Kind: resource.LinkList, Site: resource.SiteApp, Resource: "exam-attempt", Path: `exam_uuid={{.uuid}}`}},
	},
}

// examAttempts are what exams' rows lead to.
var examAttempts = resource.Definition{
	Name:     "exam-attempt",
	Plural:   "exam-attempts",
	Title:    "Exam attempts",
	Section:  resource.SectionLearning,
	Key:      []string{"uuid"},
	Everyone: resource.Paths{List: "/api/dashboard/exam-attempts"},
	Mine:     resource.Paths{List: "/api/dashboard/my/exam-attempts"},
}

// definitionOf is the dashboard's own resource of that name.
func definitionOf(t *testing.T, name string) resource.Definition {
	t.Helper()

	definitions := resource.All()
	at := slices.IndexFunc(definitions, func(d resource.Definition) bool { return d.Name == name })
	require.GreaterOrEqual(t, at, 0, name)

	return definitions[at]
}

// hidden is a resource the app has no page of.
var hidden = resource.Definition{
	Name:     "permission",
	Plural:   "permissions",
	Key:      []string{"value"},
	Everyone: resource.Paths{List: "/api/dashboard/permissions"},
	App:      resource.App{Hidden: true},
}

// bookmarks are one's own alone, deleted with their key in the body.
var bookmarks = resource.Definition{
	Name:    "bookmark",
	Plural:  "bookmarks",
	Title:   "Bookmarks",
	Section: resource.SectionAccount,
	Key:     []string{"object_uuid", "language_code"},
	Mine:    resource.Paths{List: "/api/dashboard/my/bookmarks", Delete: "/api/dashboard/my/bookmarks"},
}

func TestResources(t *testing.T) {
	t.Parallel()

	newResources := func(t *testing.T, api http.Handler, definitions ...resource.Definition) *desktop.Resources {
		t.Helper()

		w, _ := newWorkspace(t, api)

		return desktop.NewResources(w, func() []resource.Definition { return definitions })
	}

	answer := `{"items":[{"correlation_uuid":"c-1","language_code":"en","title":"Hello","views":31536000},{"correlation_uuid":"c-2","language_code":"fa"}],"pagination":{"total_pages":3,"current_page":2}}`

	t.Run("the definitions are every resource the session may list, as its pages are built", func(t *testing.T) {
		t.Parallel()

		w, _ := newWorkspace(t, nil)

		definitions, err := desktop.NewResources(withWebsite(t, w, "https://web.example/"), func() []resource.Definition { return []resource.Definition{pages, messages, hidden, bookmarks} }).Definitions(allowed(
			"pages.index", "pages.show", "pages.create", "pages.update", "pages.delete", "page.revisions.index", "self.pages.index", "self.pages.show",
			"contactus.index", "contactus.markAsRead", "permissions.index",
			"self.bookmarks.index", "self.bookmarks.delete",
		))

		require.NoError(t, err)
		assert.Equal(t, []desktop.ResourceDefinition{
			{
				Name:        "page",
				Plural:      "pages",
				Title:       "Pages",
				Description: "What is written",
				Section:     resource.SectionContent,
				Key:         []string{"correlation_uuid", "language_code"},
				Audiences:   []string{"mine", "everyone"},
				Mine:        desktop.Routes{List: true, Get: true, Create: true, Update: true, Delete: true, Revisions: true},
				Everyone:    desktop.Routes{List: true, Get: true, Create: true, Update: true, Delete: true, Revisions: true},
				Actions:     []desktop.ResourceAction{},
				Filters:     []desktop.ResourceFilter{},
				Columns:     []string{"Id", "Language", "Title", "Views"},
				New:         desktop.ResourceNew{Name: "New page", URL: "https://web.example/dashboard/pages/new"},
				Links: []desktop.ResourceLink{
					{Name: "View page", Kind: "view", Audiences: []string{"mine", "everyone"}},
					{Name: "Edit page", Kind: "edit", Audiences: []string{"mine", "everyone"}},
					{Name: "Revisions", Kind: "list", Audiences: []string{"mine", "everyone"}},
					{Name: "Cover", Kind: "view", Audiences: []string{"everyone"}},
				},
			},
			{
				Name:      "message",
				Plural:    "messages",
				Title:     "Messages",
				Section:   resource.SectionAdministration,
				Key:       []string{"uuid"},
				Audiences: []string{"everyone"},
				Mine:      desktop.Routes{List: true, Update: true},
				Everyone:  desktop.Routes{List: true, Update: true},
				Actions: []desktop.ResourceAction{
					{Name: "read", Description: "Marks it read", Title: "Mark as read", Keyed: true, Allowed: true},
					{Name: "archive", Title: "Archive", Confirm: "Archive it?", Keyed: true, Allowed: true},
					{Name: "resend", Title: "Send again", Mine: true, Keyed: true, Allowed: true},
					{Name: "activity", Title: "Activity", Mine: true, Allowed: true},
				},
				Filters: []desktop.ResourceFilter{},
				Columns: []string{"Uuid"},
				Links:   []desktop.ResourceLink{},
			},
			{
				Name:      "bookmark",
				Plural:    "bookmarks",
				Title:     "Bookmarks",
				Section:   resource.SectionAccount,
				Key:       []string{"object_uuid", "language_code"},
				Audiences: []string{"mine"},
				Mine:      desktop.Routes{List: true, Delete: true},
				Actions:   []desktop.ResourceAction{},
				Filters:   []desktop.ResourceFilter{},
				Columns:   []string{"Object uuid", "Language code"},
				Links:     []desktop.ResourceLink{},
			},
		}, definitions)
	})

	t.Run("a link is offered where the session may open its page, and the context reaches it", func(t *testing.T) {
		t.Parallel()

		definitions, err := newResources(t, nil, pages).Definitions(allowed("self.pages.index", "pages.index", "pages.show"))

		require.NoError(t, err)
		require.Len(t, definitions, 1)
		assert.Equal(t, desktop.ResourceNew{}, definitions[0].New, "nothing is made where the session may not, nor without a website")
		assert.Equal(t, []desktop.ResourceLink{
			{Name: "View page", Kind: "view", Audiences: []string{}},
			{Name: "Edit page", Kind: "edit", Audiences: []string{}},
			{Name: "Revisions", Kind: "list", Audiences: []string{}},
			{Name: "Cover", Kind: "view", Audiences: []string{"everyone"}},
		}, definitions[0].Links)
	})

	t.Run("a link to another page of the app is offered where its listing of everybody's is", func(t *testing.T) {
		t.Parallel()

		offered := func(t *testing.T, permissions ...string) []string {
			t.Helper()

			definitions, err := newResources(t, nil, exams, examAttempts).Definitions(allowed(permissions...))
			require.NoError(t, err)

			return definitions[0].Links[0].Audiences
		}

		assert.Equal(t, []string{"everyone"}, offered(t, "exams.index", "exam.attempts.index"))
		assert.Equal(t, []string{}, offered(t, "exams.index", "self.exam.attempts.index"))
		assert.Equal(t, []string{}, offered(t, "exams.index"))
	})

	t.Run("what the session's permissions do not allow is not offered", func(t *testing.T) {
		t.Parallel()

		definitions, err := newResources(t, nil, pages, messages, bookmarks).Definitions(allowed("self.pages.index", "pages.show"))

		require.NoError(t, err)
		require.Len(t, definitions, 1, "a resource none of whose listings is allowed is not offered")
		assert.Equal(t, "page", definitions[0].Name)
		assert.Equal(t, []string{"mine"}, definitions[0].Audiences)
		assert.Equal(t, desktop.Routes{List: true}, definitions[0].Mine)
		assert.Equal(t, desktop.Routes{Get: true}, definitions[0].Everyone)
	})

	t.Run("what was taken for spam is offered to who may list it, whether or not they may list the rest", func(t *testing.T) {
		t.Parallel()

		offered := func(t *testing.T, permissions ...string) []desktop.ResourceDefinition {
			t.Helper()

			definitions, err := newResources(t, nil, messages).Definitions(allowed(permissions...))
			require.NoError(t, err)

			return definitions
		}

		both := offered(t, "contactus.index", "contactus.indexSpam")
		require.Len(t, both, 1)
		assert.True(t, both[0].Spam)
		assert.Equal(t, []string{"everyone"}, both[0].Audiences)

		alone := offered(t, "contactus.indexSpam")
		require.Len(t, alone, 1)
		assert.True(t, alone[0].Spam)
		assert.Empty(t, alone[0].Audiences)

		without := offered(t, "contactus.index")
		require.Len(t, without, 1)
		assert.False(t, without[0].Spam)
	})

	t.Run("no definitions are none", func(t *testing.T) {
		t.Parallel()

		definitions, err := newResources(t, nil).Definitions(allowed("*"))

		require.NoError(t, err)
		assert.Equal(t, []desktop.ResourceDefinition{}, definitions)
	})

	t.Run("a context whose configuration cannot be read offers nothing", func(t *testing.T) {
		t.Parallel()

		resources := desktop.NewResources(brokenWorkspace(t), func() []resource.Definition { return []resource.Definition{pages} })

		_, err := resources.Definitions(allowed("*"))

		assert.Error(t, err)
	})

	t.Run("a listing is laid out as its table, its numbers as they were written", func(t *testing.T) {
		t.Parallel()

		recorded := newRecorder(http.StatusOK, answer)
		resources := newResources(t, recorded, pages)

		listing, err := resources.List(context.Background(), allowed("*"), "pages", true, desktop.ListQuery{Page: 2, Filters: map[string]string{"language_code": "en", "kind": ""}})

		require.NoError(t, err)
		assert.Equal(t, request{Method: http.MethodGet, Path: "/api/dashboard/pages", Query: "language_code=en&page=2", Token: "Bearer test-token"}, recorded.last(t))
		assert.Equal(t, []string{"Id", "Language", "Title", "Views"}, listing.Columns)
		assert.Equal(t, uint(3), listing.TotalPages)
		assert.Equal(t, uint(2), listing.CurrentPage)
		require.Len(t, listing.Rows, 2)
		assert.Equal(t, []string{"c-1", "en"}, listing.Rows[0].Key)
		assert.Equal(t, []string{"c-1", "en", "Hello", "31536000"}, listing.Rows[0].Cells)
		assert.JSONEq(t, `{"correlation_uuid":"c-1","language_code":"en","title":"Hello","views":31536000}`, string(listing.Rows[0].Item))
		assert.Equal(t, []string{"c-2", "fa", "", ""}, listing.Rows[1].Cells)
	})

	t.Run("one's own are listed through one's own routes", func(t *testing.T) {
		t.Parallel()

		recorded := newRecorder(http.StatusOK, `{"items":[],"pagination":{"total_pages":0,"current_page":1}}`)
		resources := newResources(t, recorded, pages)

		listing, err := resources.List(context.Background(), allowed("*"), "page", false, desktop.ListQuery{})

		require.NoError(t, err)
		assert.Equal(t, "/api/dashboard/my/pages", recorded.last(t).Path)
		assert.Empty(t, recorded.last(t).Query)
		assert.Equal(t, []desktop.Row{}, listing.Rows)
	})

	t.Run("a row that says no key has none", func(t *testing.T) {
		t.Parallel()

		resources := newResources(t, newRecorder(http.StatusOK, `{"items":[{"uuid":"m-1","body":"hi"},{"body":"no key"},{"uuid":""}]}`), messages)

		listing, err := resources.List(context.Background(), allowed("*"), "messages", true, desktop.ListQuery{Page: 1})

		require.NoError(t, err)
		assert.Equal(t, []string{"Uuid"}, listing.Columns)
		assert.Equal(t, []string{"m-1"}, listing.Rows[0].Key)
		assert.Equal(t, []string{"m-1"}, listing.Rows[0].Cells)
		assert.Equal(t, []string{}, listing.Rows[1].Key)
		assert.Equal(t, []string{}, listing.Rows[2].Key)
	})

	t.Run("a table that cannot be read or written is an error", func(t *testing.T) {
		t.Parallel()

		unparsable := messages
		unparsable.Table = `{{.uuid`

		unwritable := messages
		unwritable.Name = "unwritable"
		unwritable.Table = `{{.missing | upper}}`

		resources := newResources(t, newRecorder(http.StatusOK, `{"items":[{"uuid":"m-1"}]}`), unparsable, unwritable)

		_, parseErr := resources.List(context.Background(), allowed("*"), "messages", true, desktop.ListQuery{})
		_, writeErr := resources.List(context.Background(), allowed("*"), "unwritable", true, desktop.ListQuery{})

		assert.Error(t, parseErr)
		assert.Error(t, writeErr)
	})

	t.Run("what the API refuses is an error", func(t *testing.T) {
		t.Parallel()

		resources := newResources(t, newRecorder(http.StatusForbidden, `{"code":"forbidden"}`), pages)

		_, listErr := resources.List(context.Background(), allowed("*"), "pages", true, desktop.ListQuery{})
		deleteErr := resources.Delete(context.Background(), "pages", true, []string{"c-1", "en"})

		assert.True(t, api.IsForbidden(listErr))
		assert.True(t, api.IsForbidden(deleteErr))
	})

	t.Run("a row's links lead where its definition says, on the context's sites", func(t *testing.T) {
		t.Parallel()

		recorded := newRecorder(http.StatusOK, `{"items":[{"correlation_uuid":"c-1","language_code":"en","published":true,"cover":"f-1"},{"correlation_uuid":"c 2","language_code":"fa"}]}`)
		w, h := newWorkspace(t, recorded)
		resources := desktop.NewResources(withWebsite(t, w, "https://web.example/"), func() []resource.Definition { return []resource.Definition{pages} })

		everybodys, everybodysErr := resources.List(context.Background(), allowed("*"), "pages", true, desktop.ListQuery{})
		mine, mineErr := resources.List(context.Background(), allowed("*"), "pages", false, desktop.ListQuery{})

		require.NoError(t, everybodysErr)
		require.NoError(t, mineErr)
		assert.Equal(t, map[string]string{
			"View page": "https://web.example/en/pages/c-1",
			"Edit page": "https://web.example/dashboard/pages/c-1/en",
			"Revisions": "https://web.example/dashboard/pages/c-1/en/revisions",
			"Cover":     h.Server.URL + "/files/f-1",
		}, everybodys.Rows[0].Links)
		assert.Equal(t, map[string]string{
			"Edit page": "https://web.example/dashboard/pages/c%202/fa",
			"Revisions": "https://web.example/dashboard/pages/c%202/fa/revisions",
			"Cover":     h.Server.URL + "/files/",
		}, everybodys.Rows[1].Links, "a link a row writes nothing of is not offered for it")
		assert.NotContains(t, mine.Rows[0].Links, "Cover", "a link of everybody's is not one of one's own")
	})

	t.Run("a page at a path of any letters is linked to as an address is written", func(t *testing.T) {
		t.Parallel()

		w, _ := newWorkspace(t, newRecorder(http.StatusOK, `{"items":[{"correlation_uuid":"درباره","language_code":"fa","published":true}]}`))
		resources := desktop.NewResources(withWebsite(t, w, "https://web.example"), func() []resource.Definition { return []resource.Definition{pages} })

		listing, err := resources.List(context.Background(), allowed("*"), "pages", true, desktop.ListQuery{})

		require.NoError(t, err)
		assert.Equal(t, "https://web.example/fa/pages/%D8%AF%D8%B1%D8%A8%D8%A7%D8%B1%D9%87", listing.Rows[0].Links["View page"])
	})

	t.Run("what was taken for spam is listed at its own route, and said to be spam", func(t *testing.T) {
		t.Parallel()

		recorded := newRecorder(http.StatusOK, `{"items":[{"uuid":"m-1","read":false}],"pagination":{"total_pages":1,"current_page":1}}`)
		resources := newResources(t, recorded, messages, pages)

		listing, err := resources.List(context.Background(), allowed("*"), "messages", false, desktop.ListQuery{Page: 1, Spam: true})

		require.NoError(t, err)
		assert.Equal(t, "/api/dashboard/contact-us/spam", recorded.last(t).Path)
		require.Len(t, listing.Rows, 1)
		assert.Equal(t, []string{"read"}, listing.Rows[0].Actions)
		assert.JSONEq(t, `{"uuid":"m-1","read":false,"spam":true}`, string(listing.Rows[0].Item))

		_, err = resources.List(context.Background(), allowed("*"), "pages", true, desktop.ListQuery{Spam: true})

		assert.EqualError(t, err, "Pages cannot be listed here")
	})

	t.Run("a context with no website leads nowhere on it", func(t *testing.T) {
		t.Parallel()

		resources := newResources(t, newRecorder(http.StatusOK, `{"items":[{"correlation_uuid":"c-1","language_code":"en","published":true,"cover":"f-1"}]}`), pages)

		listing, err := resources.List(context.Background(), allowed("*"), "pages", true, desktop.ListQuery{})

		require.NoError(t, err)
		assert.Equal(t, []string{"Cover"}, slices.Collect(maps.Keys(listing.Rows[0].Links)))
	})

	t.Run("a row is offered what the session's roles allow of that one alone", func(t *testing.T) {
		t.Parallel()

		w, _ := newWorkspace(t, newRecorder(http.StatusOK, answer))
		resources := desktop.NewResources(withWebsite(t, w, "https://web.example"), func() []resource.Definition { return []resource.Definition{pages} })
		may := access.Access{Statements: []access.Statement{
			{Effect: "allow", Action: "*", Resources: []string{"*"}},
			{Effect: "disallow", Action: "pages.update", Resources: []string{"c-1"}},
			{Effect: "disallow", Action: "pages.delete", Resources: []string{"c-1"}},
			{Effect: "disallow", Action: "page.revisions.index", Resources: []string{"c-2"}},
		}}

		listing, err := resources.List(context.Background(), may, "pages", true, desktop.ListQuery{})

		require.NoError(t, err)
		require.Len(t, listing.Rows, 2)
		assert.ElementsMatch(t, []string{"Cover", "Revisions"}, slices.Collect(maps.Keys(listing.Rows[0].Links)))
		assert.ElementsMatch(t, []string{"Cover", "Edit page"}, slices.Collect(maps.Keys(listing.Rows[1].Links)))
		assert.False(t, listing.Rows[0].Deletable)
		assert.True(t, listing.Rows[1].Deletable)
	})

	t.Run("an action is offered of the rows the session's roles allow it of", func(t *testing.T) {
		t.Parallel()

		resources := newResources(t, newRecorder(http.StatusOK, `{"items":[{"uuid":"m-1"},{"uuid":"m-2"}]}`), messages)
		may := access.Access{Statements: []access.Statement{{Effect: "allow", Action: "contactus.markAsRead", Resources: []string{"m-2"}}}}

		listing, err := resources.List(context.Background(), may, "messages", true, desktop.ListQuery{})

		require.NoError(t, err)
		require.Len(t, listing.Rows, 2)
		assert.NotContains(t, listing.Rows[0].Actions, "read")
		assert.Contains(t, listing.Rows[1].Actions, "read")
	})

	t.Run("a row that is not deleted says so", func(t *testing.T) {
		t.Parallel()

		kept := pages
		kept.App.Protected = `{{.pinned}}`
		resources := newResources(t, newRecorder(http.StatusOK, `{"items":[{"correlation_uuid":"c-1","language_code":"en","pinned":true},{"correlation_uuid":"c-2","language_code":"en"}]}`), kept)

		listing, err := resources.List(context.Background(), allowed("*"), "pages", true, desktop.ListQuery{})

		require.NoError(t, err)
		require.Len(t, listing.Rows, 2)
		assert.False(t, listing.Rows[0].Deletable)
		assert.True(t, listing.Rows[1].Deletable)
	})

	t.Run("what is deleted by a field of its body is offered by that", func(t *testing.T) {
		t.Parallel()

		resources := newResources(t, newRecorder(http.StatusOK, `{"items":[{"object_uuid":"o-1","language_code":"en"},{"object_uuid":"o-2","language_code":"en"}]}`), bookmarks)
		may := access.Access{Statements: []access.Statement{{Effect: "allow", Action: "self.bookmarks.delete", Resources: []string{"o-1"}}}}

		listing, err := resources.List(context.Background(), may, "bookmarks", false, desktop.ListQuery{})

		require.NoError(t, err)
		require.Len(t, listing.Rows, 2)
		assert.True(t, listing.Rows[0].Deletable)
		assert.False(t, listing.Rows[1].Deletable)
	})

	t.Run("a row is offered the actions that hold for it, and says whether it is deleted", func(t *testing.T) {
		t.Parallel()

		resources := newResources(t, newRecorder(http.StatusOK, `{"items":[{"uuid":"m-1","read":false},{"uuid":"m-2","read":true,"pinned":true}]}`), messages, pages)

		listing, err := resources.List(context.Background(), allowed("*"), "messages", true, desktop.ListQuery{})
		keyless, keylessErr := resources.List(context.Background(), allowed("*"), "pages", true, desktop.ListQuery{})

		require.NoError(t, err)
		require.NoError(t, keylessErr)
		assert.Equal(t, []string{"read", "archive"}, listing.Rows[0].Actions)
		assert.Equal(t, []string{"archive"}, listing.Rows[1].Actions)
		assert.False(t, listing.Rows[0].Deletable, "messages are not deleted")
		assert.False(t, listing.Rows[1].Deletable)
		assert.False(t, keyless.Rows[0].Deletable, "what says no key cannot be named")
	})

	t.Run("what only everybody's route deletes is deleted in everybody's listing", func(t *testing.T) {
		t.Parallel()

		licenses := resource.Definition{
			Name: "license", Plural: "licenses", Title: "Licenses", Key: []string{"uuid"},
			Mine:     resource.Paths{List: "/api/dashboard/my/licenses"},
			Everyone: resource.Paths{List: "/api/dashboard/licenses", Delete: "/api/dashboard/licenses/{uuid}"},
		}
		resources := newResources(t, newRecorder(http.StatusOK, `{"items":[{"uuid":"l-1"}]}`), licenses)

		mine, mineErr := resources.List(context.Background(), allowed("*"), "licenses", false, desktop.ListQuery{})
		everybodys, everybodysErr := resources.List(context.Background(), allowed("*"), "licenses", true, desktop.ListQuery{})

		require.NoError(t, mineErr)
		require.NoError(t, everybodysErr)
		assert.False(t, mine.Rows[0].Deletable)
		assert.True(t, everybodys.Rows[0].Deletable)
	})

	t.Run("an exam is gone on with by whoever may attend it, as anybody's or as what they wrote", func(t *testing.T) {
		t.Parallel()

		attempts := definitionOf(t, "exam-attempt")
		attendable := definitionOf(t, "attendable-exam")
		answer := `{"items":[
			{"uuid":"a-1","exam_uuid":"x-1","exam_title":"Go","exam_author_uuid":"u-1","language_code":"en","status":"in_progress"},
			{"uuid":"a-2","exam_uuid":"x-2","exam_title":"Go","exam_author_uuid":"u-2","language_code":"en","status":"in_progress"},
			{"uuid":"a-3","exam_uuid":"x-1","exam_title":"Go","exam_author_uuid":"u-1","language_code":"en","status":"passed"}
		]}`

		offered := func(everyone bool, actions ...string) (resumed, finished []string) {
			w, _ := newWorkspace(t, newRecorder(http.StatusOK, answer))
			resources := desktop.NewResources(withWebsite(t, w, "https://web.example"), func() []resource.Definition { return []resource.Definition{attempts, attendable} })
			listing, err := resources.List(context.Background(), allowed(actions...), "exam-attempts", everyone, desktop.ListQuery{})
			require.NoError(t, err)

			for _, row := range listing.Rows {
				if len(row.Links["Resume"]) > 0 {
					resumed = append(resumed, row.Key[0])
				}

				if slices.Contains(row.Actions, "finish") {
					finished = append(finished, row.Key[0])
				}
			}

			return resumed, finished
		}

		for _, one := range []struct {
			actions []string
			may     []string
		}{
			{actions: []string{"exams.attend"}, may: []string{"a-1", "a-2"}},
			{actions: []string{"self.exams.attend"}, may: []string{"a-1"}},
			{actions: []string{"self.exam.attempts.index"}},
		} {
			resumed, finished := offered(false, one.actions...)
			assert.Equal(t, one.may, resumed, one.actions)
			assert.Equal(t, one.may, finished, one.actions)
		}

		resumed, finished := offered(true, "*")
		assert.Empty(t, resumed, "nobody goes on with somebody else's")
		assert.Empty(t, finished)
	})

	t.Run("the exams to attend are for whoever may attend any", func(t *testing.T) {
		t.Parallel()

		resources := newResources(t, nil, definitionOf(t, "attendable-exam"))

		for action, offered := range map[string]int{"exams.attend": 1, "self.exams.attend": 1, "exams.index": 0} {
			definitions, err := resources.Definitions(allowed(action))

			require.NoError(t, err)
			assert.Len(t, definitions, offered, action)
		}
	})

	t.Run("a column none of a page's rows says anything in is left out", func(t *testing.T) {
		t.Parallel()

		resources := newResources(t, newRecorder(http.StatusOK, `{"items":[{"correlation_uuid":"c-1","language_code":"en"},{"correlation_uuid":"c-2","language_code":"fa","title":"Hi"}]}`), pages)

		listing, err := resources.List(context.Background(), allowed("*"), "pages", true, desktop.ListQuery{})

		require.NoError(t, err)
		assert.Equal(t, []string{"Id", "Language", "Title"}, listing.Columns)
		assert.Equal(t, []string{"c-1", "en", ""}, listing.Rows[0].Cells)
		assert.Equal(t, []string{"c-2", "fa", "Hi"}, listing.Rows[1].Cells)
	})

	t.Run("a link or an action that cannot be read or written is an error", func(t *testing.T) {
		t.Parallel()

		broken := func(name string, change func(d *resource.Definition)) resource.Definition {
			d := messages
			d.Name, d.Plural = name, name
			d.App.Links = []resource.Link{{Name: "x", Site: resource.SiteWeb, Path: "/x"}}
			change(&d)

			return d
		}

		resources := newResources(t, newRecorder(http.StatusOK, `{"items":[{"uuid":"m-1"}]}`),
			broken("link", func(d *resource.Definition) { d.App.Links[0].Path = "{{.x" }),
			broken("when", func(d *resource.Definition) {
				d.Actions = []resource.Action{{Name: "read", Title: "Read", Path: "/api/{uuid}", When: "{{.x"}}
			}),
			broken("protected", func(d *resource.Definition) { d.App.Protected = "{{.x" }),
			broken("unwritable-link", func(d *resource.Definition) { d.App.Links[0].Path = "{{.missing | upper}}" }),
			broken("unwritable-when", func(d *resource.Definition) {
				d.Actions = []resource.Action{{Name: "read", Title: "Read", Path: "/api/{uuid}", When: "{{.missing | upper}}"}}
			}),
			broken("unwritable-protected", func(d *resource.Definition) { d.App.Protected = "{{.missing | upper}}" }),
		)

		for _, name := range []string{"link", "when", "protected", "unwritable-link", "unwritable-when", "unwritable-protected"} {
			_, err := resources.List(context.Background(), allowed("*"), name, true, desktop.ListQuery{})

			assert.Error(t, err, name)
		}
	})

	t.Run("a resource is deleted by its key, in its path or its body", func(t *testing.T) {
		t.Parallel()

		recorded := newRecorder(http.StatusNoContent, ``)
		resources := newResources(t, recorded, pages, bookmarks)

		pageErr := resources.Delete(context.Background(), "pages", true, []string{"c-1", "fa"})
		page := recorded.last(t)

		bookmarkErr := resources.Delete(context.Background(), "bookmarks", false, []string{"c-1", "fa"})
		bookmark := recorded.last(t)

		require.NoError(t, pageErr)
		require.NoError(t, bookmarkErr)
		assert.Equal(t, request{Method: http.MethodDelete, Path: "/api/dashboard/pages/c-1/fa", Token: "Bearer test-token"}, page)
		assert.Equal(t, http.MethodDelete, bookmark.Method)
		assert.Equal(t, "/api/dashboard/my/bookmarks", bookmark.Path)
		assert.JSONEq(t, `{"object_uuid":"c-1","language_code":"fa"}`, bookmark.Body)
	})

	t.Run("what a resource does not serve is refused before it is sent", func(t *testing.T) {
		t.Parallel()

		recorded := newRecorder(http.StatusOK, `{}`)
		resources := newResources(t, recorded, messages, bookmarks)

		_, listErr := resources.List(context.Background(), allowed("*"), "bookmarks", true, desktop.ListQuery{})
		deleteErr := resources.Delete(context.Background(), "messages", true, []string{"m-1"})

		assert.EqualError(t, listErr, "Bookmarks cannot be listed here")
		assert.EqualError(t, deleteErr, "Messages cannot be deleted here")
		assert.Zero(t, recorded.count())
	})

	t.Run("a resource is asked an action of one thing, by its key", func(t *testing.T) {
		t.Parallel()

		recorded := newRecorder(http.StatusOK, `{"read":true}`)
		resources := newResources(t, recorded, messages)

		read, readErr := resources.Action(context.Background(), "messages", "read", true, []string{"m-1"})
		readRequest := recorded.last(t)

		_, archiveErr := resources.Action(context.Background(), "message", "archive", true, []string{"m-1"})
		archiveRequest := recorded.last(t)

		require.NoError(t, readErr)
		require.NoError(t, archiveErr)
		assert.JSONEq(t, `{"read":true}`, string(read))
		assert.Equal(t, http.MethodPut, readRequest.Method)
		assert.Equal(t, "/api/dashboard/contact-us/m-1/read", readRequest.Path)
		assert.Empty(t, readRequest.Body)
		assert.Equal(t, http.MethodPost, archiveRequest.Method)
		assert.Equal(t, "/api/dashboard/contact-us/m-1/archive", archiveRequest.Path)

		_, err := resources.Action(context.Background(), "messages", "resend", true, []string{"m-1"})
		assert.EqualError(t, err, "Messages cannot be asked to resend", "which is asked of one's own alone")
	})

	t.Run("an action of the resource is asked of the audience asked", func(t *testing.T) {
		t.Parallel()

		recorded := newRecorder(http.StatusOK, `{"points":[]}`)
		resources := newResources(t, recorded, messages)

		everybody, everybodyErr := resources.Action(context.Background(), "messages", "activity", true, nil)
		everybodyPath := recorded.last(t).Path

		_, mineErr := resources.Action(context.Background(), "messages", "activity", false, nil)
		mine := recorded.last(t)

		require.NoError(t, everybodyErr)
		require.NoError(t, mineErr)
		assert.JSONEq(t, `{"points":[]}`, string(everybody))
		assert.Equal(t, "/api/dashboard/contact-us/activity", everybodyPath)
		assert.Equal(t, http.MethodGet, mine.Method)
		assert.Equal(t, "/api/dashboard/my/contact-us/activity", mine.Path)
	})

	t.Run("an action of one thing needs its key", func(t *testing.T) {
		t.Parallel()

		resources := newResources(t, nil, messages)

		_, err := resources.Action(context.Background(), "messages", "read", true, nil)

		assert.EqualError(t, err, "say which message to read")
	})

	t.Run("an action a resource does not have is refused", func(t *testing.T) {
		t.Parallel()

		resources := newResources(t, nil, messages)

		_, err := resources.Action(context.Background(), "messages", "burn", true, []string{"m-1"})

		assert.EqualError(t, err, "Messages cannot be asked to burn")
	})

	t.Run("a resource that is not described is refused", func(t *testing.T) {
		t.Parallel()

		resources := newResources(t, nil, pages)

		_, listErr := resources.List(context.Background(), allowed("*"), "spells", true, desktop.ListQuery{})
		deleteErr := resources.Delete(context.Background(), "spells", true, nil)
		_, actionErr := resources.Action(context.Background(), "spells", "cast", true, nil)

		for _, err := range []error{listErr, deleteErr, actionErr} {
			assert.EqualError(t, err, `there is no resource called "spells"`)
		}
	})

	t.Run("a context whose configuration cannot be read is not asked", func(t *testing.T) {
		t.Parallel()

		resources := desktop.NewResources(brokenWorkspace(t), func() []resource.Definition { return []resource.Definition{pages} })

		_, listErr := resources.List(context.Background(), allowed("*"), "pages", true, desktop.ListQuery{})
		deleteErr := resources.Delete(context.Background(), "pages", true, []string{"c-1", "en"})

		assert.Error(t, listErr)
		assert.Error(t, deleteErr)
	})

	t.Run("an empty answer is none", func(t *testing.T) {
		t.Parallel()

		resources := newResources(t, newRecorder(http.StatusOK, "  \n"), messages)

		got, err := resources.Action(context.Background(), "messages", "read", true, []string{"m-1"})

		require.NoError(t, err)
		assert.Nil(t, got)
		assert.Equal(t, "null", jsonOf(t, got))
	})
}
