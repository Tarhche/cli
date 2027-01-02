package app

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/Tarhche/cli/internal/desktop"
	"github.com/Tarhche/cli/internal/workload/workloadtest"
)

// overviewPath is where the estate answers what the app starts with.
const overviewPath = "/api/dashboard/overview"

// overviewed is what somebody with a few things of their own is answered.
func overviewed() workloadtest.Object {
	created := workloadtest.Created()

	return workloadtest.Object{
		"profile": profile,
		"roles": []workloadtest.Object{{"correlation_uuid": "r-1", "corrolated_items": []workloadtest.Object{
			{"title": "نویسنده", "language": workloadtest.Object{"code": "fa"}}, {"title": "Writer", "description": "Writes pages.", "language": workloadtest.Object{"code": "en"}},
		}}},
		"subscription": workloadtest.Object{
			"subscription": workloadtest.Object{"name": "Plus", "quotas": workloadtest.Object{
				"vms":     workloadtest.Object{"max": 3, "cpus": 2, "memory": 2 << 30, "disk": 8 << 30, "enforcement": workloadtest.Object{"mode": "hard", "action": "stop", "grace_seconds": 7 * 24 * 60 * 60}},
				"uploads": workloadtest.Object{"max_size": 10 << 20, "max": 20, "enforcement": workloadtest.Object{"mode": "soft"}},
			}},
			"usage": workloadtest.Object{"vms": 2, "snapshots": 1, "files": 5},
			"over":  []any{},
		},
		"pages": workloadtest.Object{"total": 4, "published": 1, "recent": []workloadtest.Object{
			{"correlation_uuid": "p-1", "versions": []workloadtest.Object{{"language_code": "fa", "title": "سلام"}, {"language_code": "en", "title": "Hello there", "published_at": created}}},
			{"correlation_uuid": "p-2", "versions": []workloadtest.Object{{"language_code": "en", "title": ""}}},
		}},
		"bookmarks": workloadtest.Object{"total": 1, "recent": []workloadtest.Object{
			{"object_uuid": "p-9", "title": "Read this later", "language_code": "en", "path": "/later", "created_at": created},
		}},
		"files": workloadtest.Object{"total": 5},
		"vms":   workloadtest.Object{"total": 2, "running": 1},
	}
}

func TestOverview(t *testing.T) {
	t.Parallel()

	const web = "https://web.example"

	on := func(answer workloadtest.Object) *workloadtest.API {
		return workloadtest.New().On(http.MethodGet, overviewPath, http.StatusOK, answer)
	}

	t.Run("the app starts with who one is and what one has", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, size: tallSize, web: web, api: on(overviewed())})
		w.see("Welcome back, Ada Example")

		for _, said := range []string{
			"Writer", "Writes pages.", "Plus",
			"PAGES", "1 published", "FILES", "Your plan allows 20", "1 running · your plan allows 3", "Saved to read later",
			"Your subscription", "3 VMs · 2 vCPUs · 2 GiB · 8 GiB", "You use 2 of 3", "What is over its limits: Stopped after 7 days.",
			"Unlimited", "Up to 10 MiB · 20 files", "What is over its limits: Kept.",
			"Quick actions", "Your latest pages", "Hello there", "Published", "Untitled", "Draft", "Your latest bookmarks", "3 hours ago",
		} {
			assert.Contains(t, w.says(), said)
		}

		for _, unseen := range []string{"SITE", "Latest comments", "Latest contact messages", "نویسنده"} {
			assert.NotContains(t, w.says(), unseen)
		}
	})

	t.Run("a number leads to what it counts, and back", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, size: tallSize, api: on(overviewed()).
			On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page(workloadtest.VM("v-1", "shop", true, "running")))})
		w.press("Go to VMs")
		w.see("shop")
		w.press("Dashboard")
		w.see("Welcome back, Ada Example")
		assert.NotContains(t, w.says(), "Go to Bookmarks", "which the session may not list")
	})

	t.Run("what needs the website's forms opens there", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: append([]string{"pages.show", "pages.update"}, granted...), size: tallSize, web: web, api: on(overviewed())})

		for press, address := range map[string]string{
			"Write a page":         web + "/dashboard/pages/new",
			"Edit your profile":    web + "/dashboard/profile",
			"Change your password": web + "/dashboard/profile/password",
			"Open Hello there":     web + "/dashboard/pages/p-1/en",
			"Open Read this later": web + "/en/later",
		} {
			w.device.On("OpenURL", address).Return(nil).Once()
			w.press(press, fluidui.AccessibilityButton)
			w.did()
		}
	})

	t.Run("what the app does itself is done in it", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, size: tallSize, api: on(overviewed())})
		w.see("Create a VM")
		assert.NotContains(t, w.says(), "Write a page", "the context names no website")
		w.press("Create a VM")
		w.see("An OCI image to boot.")
		w.press("Back")
		w.press("Upload a file")
		w.reads("Files")
	})

	t.Run("whoever looks after the site is told how it is", func(t *testing.T) {
		t.Parallel()

		created := workloadtest.Created()
		answer := overviewed()
		answer["all_pages"] = workloadtest.Object{"total": 10, "published": 7}
		answer["users"] = workloadtest.Object{"total": 12}
		answer["elements"] = workloadtest.Object{"total": 9}
		answer["comments"] = workloadtest.Object{"total": 8, "spam": 3, "not_spam": 5, "pending": 2, "recent": []workloadtest.Object{
			{"uuid": "c-1", "body": "Well\nsaid.", "author": workloadtest.Object{"uuid": "u-2", "name": "Grace Example"}, "created_at": created},
			{"uuid": "c-2", "body": "Thank you", "approved_at": created, "created_at": created},
		}}
		answer["contact_messages"] = workloadtest.Object{"total": 6, "spam": 1, "not_spam": 5, "unread": 1, "recent": []workloadtest.Object{
			{"uuid": "m-1", "subject": "A question", "email": "alan@example.com", "created_at": created},
			{"uuid": "m-2", "subject": "", "phone": "+1 555 0100", "read_at": created, "created_at": created},
		}}

		w := open(t, estate{permissions: []string{"comments.index", "comments.show", "comments.update", "contactus.index", "contactus.show", "users.index"}, size: tallSize, web: web, api: on(answer)})
		w.see("SITE")

		for _, said := range []string{
			"UNPUBLISHED", "of 10 pages", "Accounts on the site", "On the site's pages", "5 not spam, 3 spam", "2 awaiting approval", "5 not spam, 1 spam", "1 unread",
			"Well said.", "Grace Example", "Pending", "Thank you", "A deleted account", "Approved",
			"A question", "alan@example.com", "Unread", "(no subject)", "+1 555 0100",
			"Go to Users", "Go to Comments", "See all: Latest comments",
		} {
			assert.Contains(t, w.says(), said)
		}

		assert.NotContains(t, w.says(), "Go to Elements")

		w.device.On("OpenURL", web+"/dashboard/comments/c-1").Return(nil).Once()
		w.press("Open Well said.")
		w.did()
		w.device.On("OpenURL", web+"/dashboard/contact-us/m-1").Return(nil).Once()
		w.press("Open A question")
		w.did()
	})

	t.Run("a part that could not be read says so, and one there is nothing of", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, size: tallSize, web: web, api: on(workloadtest.Object{
			"profile": profile, "roles": []any{}, "unavailable": []string{"subscription", "vms", "bookmarks"},
			"pages": workloadtest.Object{"total": 0, "published": 0, "recent": []any{}},
		})})
		w.see(unreadPart)
		w.see("—")
		w.see("No pages yet")
		w.see("Write one")
		assert.NotContains(t, w.says(), "FILES")
	})

	t.Run("what is over one's plan is said", func(t *testing.T) {
		t.Parallel()

		answer := overviewed()
		answer["subscription"] = workloadtest.Object{"subscription": workloadtest.Object{"name": "Plus", "quotas": workloadtest.Object{}}, "usage": workloadtest.Object{}, "over": []workloadtest.Object{
			{"kind": "vm", "uuid": "v-1", "name": "shop", "reason": "count", "action": "stop", "enforced_at": workloadtest.Created()},
			{"kind": "file", "uuid": "f-1", "name": "film.mp4", "reason": "size", "action": "keep"},
		}}

		w := open(t, estate{permissions: granted, size: tallSize, api: on(answer)})
		w.see("Some of what you have is over your plan")
		w.see("VM shop")
		w.see("There are more of these than the plan allows. Stopped: over your plan")
		w.see("File film.mp4")
		w.see("It is bigger than the plan allows. Over your plan: kept")
	})

	t.Run("what can be done is offered though it could not be read, and it is read again", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, size: phoneSize, api: workloadtest.New().
			On(http.MethodGet, overviewPath, http.StatusInternalServerError, nil).
			On(http.MethodGet, overviewPath, http.StatusOK, overviewed())})
		w.see("Your overview couldn't be loaded right now")
		w.see("Deploy a stack")
		w.press("Read it again")
		w.see("1 published")
		w.gone("Your overview couldn't be loaded right now")
	})
}

func TestExcessText(t *testing.T) {
	t.Parallel()

	due := time.Date(2027, 1, 9, 12, 0, 0, 0, time.Local)

	for said, e := range map[string]desktop.Excess{
		"Over your plan: kept":                                        {Kind: desktop.ExcessVM, Action: desktop.ExcessKept},
		"Over your plan: stops on 9 Jan 2027, 12:00:00":               {Kind: desktop.ExcessVM, Action: desktop.ExcessStopped, DueAt: due},
		"Stopped: over your plan":                                     {Kind: desktop.ExcessVM, Action: desktop.ExcessStopped, EnforcedAt: due},
		"Over your plan: can't be restored from 9 Jan 2027, 12:00:00": {Kind: desktop.ExcessSnapshot, Action: desktop.ExcessStopped, DueAt: due},
		"Can't be restored: over your plan":                           {Kind: desktop.ExcessSnapshot, Action: desktop.ExcessStopped, EnforcedAt: due},
		"Over your plan: deleted on 9 Jan 2027, 12:00:00":             {Kind: desktop.ExcessFile, Action: desktop.ExcessDeleted, DueAt: due},
		"Deleted: over your plan":                                     {Kind: desktop.ExcessFile, Action: desktop.ExcessDeleted, EnforcedAt: due},
	} {
		assert.Equal(t, said, excessText(e))
	}
}

func TestOverviewTexts(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "AE", initials("Ada von Example"))
	assert.Equal(t, "A", initials("ada"))
	assert.Equal(t, "م", initials("مهدی"))
	assert.Equal(t, "?", initials(" "))
	assert.Equal(t, "36 hours", graceText(36*60*60))
	assert.Equal(t, "1 day", graceText(24*60*60))
	assert.Equal(t, "ab…", shortened("ab cd", 3))
	assert.Equal(t, "ab cd", shortened("ab cd", 5))
	assert.Equal(t, "ab cd", oneLine(" ab\n\tcd "))
}

func TestAsWritten(t *testing.T) {
	t.Parallel()

	for text, right := range map[string]bool{
		"سلام!": true, "«سلام» world": true, "۱۲ کتاب": true, "שלום": true,
		"Hello سلام": false, "12 books": false, "!…": false, "": false,
	} {
		shown := asWritten(body(text)).Widget

		if right {
			assert.Equal(t, fluidui.RightToLeft, shown.Direction, text)
		} else {
			assert.Empty(t, shown.Direction, text)
		}
	}
}
