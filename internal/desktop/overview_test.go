package desktop_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tarhche/cli/internal/access"
	"github.com/Tarhche/cli/internal/desktop"
)

// overviewed is what the API answers somebody who may see all there is.
const overviewed = `{
	"profile": {"uuid": "u-1", "name": "Ada Example", "username": "ada", "avatar": "f-1"},
	"roles": [
		{"correlation_uuid": "r-1", "corrolated_items": [{"title": "مدیر", "language": {"code": "fa"}}, {"title": "Administrator", "description": "May do all there is.", "language": {"code": "en"}}]},
		{"correlation_uuid": "r-2", "corrolated_items": [{"title": "نویسنده", "description": "می\u200cنویسد", "language": {"code": "fa"}}]},
		{"correlation_uuid": "r-3", "corrolated_items": []}
	],
	"subscription": {
		"subscription": {"name": "Plus", "quotas": {
			"vms": {"max": 3, "cpus": 2, "memory": 2147483648, "disk": 21474836480, "enforcement": {"mode": "hard", "action": "stop", "grace_seconds": 604800}},
			"snapshots": null,
			"uploads": {"max": 20, "max_size": 1024, "enforcement": {"mode": "soft", "action": "", "grace_seconds": 0}}
		}},
		"usage": {"vms": 2, "snapshots": 1, "files": 5},
		"over": [{"kind": "vm", "uuid": "v-1", "name": "shop", "reason": "count", "action": "stop", "due_at": "2027-01-09T12:00:00Z", "enforced_at": null}]
	},
	"pages": {"total": 4, "published": 1, "recent": [
		{"correlation_uuid": "p-1", "versions": [{"language_code": "fa", "title": "سلام", "published_at": "0001-01-01T00:00:00Z"}, {"language_code": "en", "title": "Hello", "published_at": "2026-12-01T10:00:00Z"}]},
		{"correlation_uuid": "p-2", "versions": [{"language_code": "fa", "title": "خداحافظ", "published_at": null}]},
		{"correlation_uuid": "p-3", "versions": []}
	]},
	"bookmarks": {"total": 3, "recent": [
		{"object_type": "page", "object_uuid": "p-1", "language_code": "fa", "title": "سلام", "path": "/مقاله/سلام دنیا", "created_at": "2027-01-01T10:00:00Z"},
		{"object_type": "page", "object_uuid": "p-4", "language_code": "en", "title": "Home", "path": "/", "created_at": "2027-01-01T10:00:00Z"},
		{"object_type": "page", "object_uuid": "p-5", "language_code": "en", "title": "Gone", "created_at": "2027-01-01T10:00:00Z"}
	]},
	"files": {"total": 5},
	"vms": {"total": 2, "running": 1},
	"all_pages": {"total": 10, "published": 7},
	"users": {"total": 12},
	"elements": {"total": 9},
	"comments": {"total": 8, "spam": 3, "not_spam": 5, "pending": 2, "recent": [
		{"uuid": "c-1", "body": "Well said.", "author": {"uuid": "u-2", "name": "Grace Example"}, "approved_at": "2027-01-01T10:00:00Z", "created_at": "2027-01-01T09:00:00Z"},
		{"uuid": "c-2", "body": "Thank you.", "approved_at": "0001-01-01T00:00:00Z", "created_at": "2027-01-01T09:00:00Z"}
	]},
	"contact_messages": {"total": 6, "spam": 1, "not_spam": 5, "unread": 1, "recent": [
		{"uuid": "m-1", "subject": "A question", "email": "alan@example.com", "created_at": "2027-01-01T09:00:00Z"},
		{"uuid": "m-2", "subject": "", "phone": "+1 555 0100", "read_at": "2027-01-01T10:00:00Z", "created_at": "2027-01-01T09:00:00Z"}
	]},
	"unavailable": ["snapshots"]
}`

func TestOverviews(t *testing.T) {
	t.Parallel()

	const web = "https://web.example"

	// reading is the overview as a session that may do what may says reads it,
	// whose context names a website.
	reading := func(t *testing.T, may access.Access) desktop.Overview {
		t.Helper()

		api := newRecorder(http.StatusOK, overviewed)
		w, _ := newWorkspace(t, api)
		read, err := desktop.NewOverviews(withWebsite(t, w, web)).Read(t.Context(), may)

		require.NoError(t, err)
		assert.Equal(t, "/api/dashboard/overview", api.last(t).Path)
		assert.Len(t, api.asked, 1)

		return read
	}

	t.Run("all of it is read at once", func(t *testing.T) {
		t.Parallel()

		read := reading(t, allowed("*"))

		assert.Equal(t, &desktop.User{UUID: "u-1", Name: "Ada Example", Username: "ada", Avatar: "f-1"}, read.Profile)
		assert.Equal(t, &desktop.Count{Total: 5}, read.Files)
		assert.Equal(t, &desktop.VMsOverview{Total: 2, Running: 1}, read.VMs)
		assert.Equal(t, &desktop.Count{Total: 12}, read.Users)
		assert.Equal(t, &desktop.Count{Total: 9}, read.Elements)
		assert.Equal(t, 3, read.AllPages.Unpublished())

		assert.Equal(t, &desktop.VMQuota{Max: 3, CPUs: 2, Memory: 2 << 30, Disk: 20 << 30, Enforcement: desktop.Enforcement{Mode: desktop.EnforcementHard, Action: desktop.ExcessStopped, Grace: 604800}}, read.Plan.Subscription.Quotas.VMs)
		assert.Nil(t, read.Plan.Subscription.Quotas.Snapshots)
		assert.Equal(t, desktop.Usage{VMs: 2, Snapshots: 1, Files: 5}, read.Plan.Usage)
		assert.Equal(t, []desktop.Excess{{Kind: desktop.ExcessVM, UUID: "v-1", Name: "shop", Reason: desktop.ExcessCount, Action: desktop.ExcessStopped, DueAt: time.Date(2027, 1, 9, 12, 0, 0, 0, time.UTC)}}, read.Plan.Over)

		assert.Equal(t, []bool{true, false}, []bool{read.Comments.Recent[0].Approved(), read.Comments.Recent[1].Approved()})
		assert.Equal(t, []bool{true, false}, []bool{read.Messages.Recent[0].Unread(), read.Messages.Recent[1].Unread()})
		assert.True(t, read.Lacks("snapshots"))
		assert.False(t, read.Lacks(desktop.PartFiles))
	})

	t.Run("a role is called what it is in the app's language, or else in the first it is in", func(t *testing.T) {
		t.Parallel()

		var said [][2]string
		for _, role := range reading(t, allowed()).Roles {
			title, description := role.Said()
			said = append(said, [2]string{title, description})
		}

		assert.Equal(t, [][2]string{{"Administrator", "May do all there is."}, {"نویسنده", "می\u200cنویسد"}, {"r-3", ""}}, said)
	})

	t.Run("each leads to where whoever may opens it on the website", func(t *testing.T) {
		t.Parallel()

		read := reading(t, allowed("*"))

		assert.Equal(t, []string{web + "/dashboard/pages/p-1/en", web + "/dashboard/pages/p-2/fa", ""}, []string{read.Pages.Recent[0].URL, read.Pages.Recent[1].URL, read.Pages.Recent[2].URL})
		assert.Equal(t, []string{web + "/fa/%D9%85%D9%82%D8%A7%D9%84%D9%87/%D8%B3%D9%84%D8%A7%D9%85%20%D8%AF%D9%86%DB%8C%D8%A7", web + "/en", ""}, []string{read.Bookmarks.Recent[0].URL, read.Bookmarks.Recent[1].URL, read.Bookmarks.Recent[2].URL})
		assert.Equal(t, web+"/dashboard/comments/c-1", read.Comments.Recent[0].URL)
		assert.Equal(t, web+"/dashboard/contact-us/m-1", read.Messages.Recent[0].URL)
	})

	t.Run("and nowhere for anybody else, decided for each of them", func(t *testing.T) {
		t.Parallel()

		read := reading(t, access.Access{Statements: []access.Statement{
			{Effect: "allow", Action: "self.pages.show", Resources: []string{"*"}},
			{Effect: "allow", Action: "self.pages.update", Resources: []string{"p-2"}},
			{Effect: "allow", Action: "comments.show", Resources: []string{"*"}},
			{Effect: "allow", Action: "comments.update", Resources: []string{"*"}},
			{Effect: "disallow", Action: "comments.update", Resources: []string{"c-1"}},
			{Effect: "allow", Action: "contactus.show", Resources: []string{"m-2"}},
		}})

		assert.Equal(t, []string{"", web + "/dashboard/pages/p-2/fa"}, []string{read.Pages.Recent[0].URL, read.Pages.Recent[1].URL})
		assert.Equal(t, []string{"", web + "/dashboard/comments/c-2"}, []string{read.Comments.Recent[0].URL, read.Comments.Recent[1].URL})
		assert.Equal(t, []string{"", web + "/dashboard/contact-us/m-2"}, []string{read.Messages.Recent[0].URL, read.Messages.Recent[1].URL})
	})

	t.Run("nor for a context that names no website", func(t *testing.T) {
		t.Parallel()

		w, _ := newWorkspace(t, newRecorder(http.StatusOK, overviewed))
		overviews := desktop.NewOverviews(w)
		read, err := overviews.Read(t.Context(), allowed("*"))

		require.NoError(t, err)
		assert.Empty(t, read.Pages.Recent[0].URL)
		assert.Empty(t, read.Bookmarks.Recent[0].URL)
		assert.Empty(t, read.Comments.Recent[0].URL)
		assert.Empty(t, read.Messages.Recent[0].URL)
		assert.Equal(t, desktop.Forms{}, overviews.Forms(allowed("*")))
	})

	t.Run("what one may not see is not there", func(t *testing.T) {
		t.Parallel()

		w, _ := newWorkspace(t, newRecorder(http.StatusOK, `{"profile": {"uuid": "u-1"}, "roles": [], "subscription": null}`))
		read, err := desktop.NewOverviews(w).Read(t.Context(), allowed())

		require.NoError(t, err)
		assert.Equal(t, desktop.Overview{Profile: &desktop.User{UUID: "u-1"}, Roles: []desktop.OverviewRole{}}, read)
	})

	t.Run("the website's forms are for whoever may send them", func(t *testing.T) {
		t.Parallel()

		w, _ := newWorkspace(t, nil)
		overviews := desktop.NewOverviews(withWebsite(t, w, web+"/"))

		assert.Equal(t, desktop.Forms{NewPage: web + "/dashboard/pages/new", Profile: web + "/dashboard/profile", Password: web + "/dashboard/profile/password"}, overviews.Forms(allowed("pages.create")))
		assert.Equal(t, desktop.Forms{Profile: web + "/dashboard/profile", Password: web + "/dashboard/profile/password"}, overviews.Forms(allowed("pages.update")))
	})

	t.Run("why it could not be read is told", func(t *testing.T) {
		t.Parallel()

		w, _ := newWorkspace(t, newRecorder(http.StatusInternalServerError, ""))
		_, err := desktop.NewOverviews(w).Read(t.Context(), allowed())
		assert.Error(t, err)

		broken := desktop.NewOverviews(brokenWorkspace(t))
		_, err = broken.Read(t.Context(), allowed())
		assert.Error(t, err)
		assert.Equal(t, desktop.Forms{}, broken.Forms(allowed("*")))
	})
}

func TestRecentPage(t *testing.T) {
	t.Parallel()

	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	before, after := now.Add(-time.Hour), now.Add(time.Hour)

	in := func(moments ...time.Time) desktop.RecentPage {
		page := desktop.RecentPage{}
		for _, at := range moments {
			page.Versions = append(page.Versions, desktop.PageVersion{PublishedAt: at})
		}

		return page
	}

	assert.Equal(t, desktop.PagePublished, in(time.Time{}, after, before).Stands(now))
	assert.Equal(t, desktop.PagePublished, in(now).Stands(now))
	assert.Equal(t, desktop.PageScheduled, in(time.Time{}, after).Stands(now))
	assert.Equal(t, desktop.PageDraft, in(time.Time{}).Stands(now))
	assert.Equal(t, desktop.PageDraft, in().Stands(now))

	_, written := in().Shown()
	assert.False(t, written)
}
