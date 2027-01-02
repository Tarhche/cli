package desktop

import (
	"cmp"
	"context"
	"path"
	"slices"
	"time"

	"github.com/Tarhche/cli/internal/access"
	"github.com/Tarhche/cli/internal/resource"
)

// overviewPath is where the API answers all of the dashboard's first page at
// once.
const overviewPath = "/api/dashboard/overview"

// language is the one the app is in, which what is in many is shown in when
// it is in it.
const language = "en"

// The parts of an overview, as it names those that could not be read.
const (
	PartSubscription = "subscription"
	PartPages        = "pages"
	PartBookmarks    = "bookmarks"
	PartFiles        = "files"
	PartVMs          = "vms"
	PartAllPages     = "all_pages"
	PartUsers        = "users"
	PartElements     = "elements"
	PartComments     = "comments"
	PartMessages     = "contact_messages"
)

// Overview is what the app starts with, as the web dashboard does: who is
// signed in, what they have, and what the whole site has for whoever looks
// after any of it. A part they may not see is nil, and so is one that could
// not be read, which is named in Unavailable.
type Overview struct {
	Profile *User          `json:"profile"`
	Roles   []OverviewRole `json:"roles"`
	Plan    *Plan          `json:"subscription"`

	Pages     *PagesOverview     `json:"pages"`
	Bookmarks *BookmarksOverview `json:"bookmarks"`
	Files     *Count             `json:"files"`
	VMs       *VMsOverview       `json:"vms"`

	AllPages *PagesOverview    `json:"all_pages"`
	Users    *Count            `json:"users"`
	Elements *Count            `json:"elements"`
	Comments *CommentsOverview `json:"comments"`
	Messages *MessagesOverview `json:"contact_messages"`

	Unavailable []string `json:"unavailable"`
}

// Lacks reports whether a part the session may see could not be read.
func (o Overview) Lacks(part string) bool {
	return slices.Contains(o.Unavailable, part)
}

// OverviewRole is a role they hold, in each language it is in.
type OverviewRole struct {
	UUID string `json:"correlation_uuid"`

	In []struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		Language    struct {
			Code string `json:"code"`
		} `json:"language"`
	} `json:"corrolated_items"`
}

// Said is what the role is called, and what it is for, in the app's language
// when it is in it: its uuid when it is in none.
func (r OverviewRole) Said() (title, description string) {
	if len(r.In) == 0 {
		return r.UUID, ""
	}

	shown := r.In[0]

	for _, in := range r.In {
		if in.Language.Code == language {
			shown = in
		}
	}

	return cmp.Or(shown.Title, r.UUID), shown.Description
}

// Count is how many of something there are.
type Count struct {
	Total int `json:"total"`
}

// PagesOverview are pages: how many, how many of them are published, and the
// latest.
type PagesOverview struct {
	Total     int          `json:"total"`
	Published int          `json:"published"`
	Recent    []RecentPage `json:"recent"`
}

// Unpublished is how many are published in no language yet.
func (p PagesOverview) Unpublished() int {
	return max(0, p.Total-p.Published)
}

// RecentPage is a page, in every language it is written in.
type RecentPage struct {
	UUID     string        `json:"correlation_uuid"`
	Versions []PageVersion `json:"versions"`

	// URL is where it is changed on the web dashboard: nowhere for a session
	// that may not, or a context with no website.
	URL string `json:"-"`
}

// PageVersion is a page in one language, and when it is published, which a
// draft is not.
type PageVersion struct {
	Language    string    `json:"language_code"`
	Title       string    `json:"title"`
	PublishedAt time.Time `json:"published_at"`
}

// Shown is the page in the app's language, or else the first it is written
// in: none when it is written in none.
func (p RecentPage) Shown() (PageVersion, bool) {
	if len(p.Versions) == 0 {
		return PageVersion{}, false
	}

	at := slices.IndexFunc(p.Versions, func(v PageVersion) bool { return v.Language == language })

	return p.Versions[max(0, at)], true
}

// Where a page stands.
const (
	PagePublished = "Published"
	PageScheduled = "Scheduled"
	PageDraft     = "Draft"
)

// Stands is where a page stands at now: published once it is in any
// language, scheduled while it is to be in one, and a draft otherwise.
func (p RecentPage) Stands(now time.Time) string {
	stands := PageDraft

	for _, v := range p.Versions {
		switch {
		case !isSet(v.PublishedAt):
		case !v.PublishedAt.After(now):
			return PagePublished
		default:
			stands = PageScheduled
		}
	}

	return stands
}

// BookmarksOverview are the pages one bookmarked: how many, and the latest.
type BookmarksOverview struct {
	Total  int              `json:"total"`
	Recent []RecentBookmark `json:"recent"`
}

// RecentBookmark is a page one bookmarked.
type RecentBookmark struct {
	UUID      string    `json:"object_uuid"`
	Title     string    `json:"title"`
	Language  string    `json:"language_code"`
	Path      string    `json:"path"`
	CreatedAt time.Time `json:"created_at"`

	// URL is where it is on the website: nowhere once it is not shown any
	// more, or for a context with no website.
	URL string `json:"-"`
}

// VMsOverview are one's VMs: how many, and how many of them run.
type VMsOverview struct {
	Total   int `json:"total"`
	Running int `json:"running"`
}

// CommentsOverview are the site's comments: how many, how many were taken
// for spam, how many of the others wait to be approved, and the latest.
type CommentsOverview struct {
	Total   int             `json:"total"`
	Spam    int             `json:"spam"`
	NotSpam int             `json:"not_spam"`
	Pending int             `json:"pending"`
	Recent  []RecentComment `json:"recent"`
}

// RecentComment is a comment, of nobody once its author's account is gone.
type RecentComment struct {
	UUID       string    `json:"uuid"`
	Body       string    `json:"body"`
	Author     *User     `json:"author"`
	ApprovedAt time.Time `json:"approved_at"`
	CreatedAt  time.Time `json:"created_at"`

	// URL is where it is read and changed on the web dashboard: nowhere for a
	// session that may not, or a context with no website.
	URL string `json:"-"`
}

// Approved reports whether it was approved.
func (c RecentComment) Approved() bool {
	return isSet(c.ApprovedAt)
}

// MessagesOverview are the messages sent through the contact form: how many,
// how many were taken for spam, how many of the others nobody read, and the
// latest.
type MessagesOverview struct {
	Total   int             `json:"total"`
	Spam    int             `json:"spam"`
	NotSpam int             `json:"not_spam"`
	Unread  int             `json:"unread"`
	Recent  []RecentMessage `json:"recent"`
}

// RecentMessage is a message sent through the contact form.
type RecentMessage struct {
	UUID      string    `json:"uuid"`
	Subject   string    `json:"subject"`
	Email     string    `json:"email"`
	Phone     string    `json:"phone"`
	ReadAt    time.Time `json:"read_at"`
	CreatedAt time.Time `json:"created_at"`

	// URL is where it is read on the web dashboard: nowhere for a session that
	// may not, or a context with no website.
	URL string `json:"-"`
}

// Unread reports whether nobody has read it.
func (m RecentMessage) Unread() bool {
	return !isSet(m.ReadAt)
}

// Forms are the pages of the web dashboard the app's first page leads to,
// each nowhere for a session that may not send it, or a context with no
// website.
type Forms struct {
	NewPage  string
	Profile  string
	Password string
}

// Overviews is how the app reads what it starts with.
type Overviews struct {
	workspace *Workspace
}

// NewOverviews is the overview service of workspace.
func NewOverviews(workspace *Workspace) *Overviews {
	return &Overviews{workspace: workspace}
}

// Read reads the overview, each thing of it leading to where a session that
// may do what may says opens it, as the web dashboard's first page does.
func (o *Overviews) Read(ctx context.Context, may access.Access) (Overview, error) {
	c, err := o.workspace.Context()
	if err != nil {
		return Overview{}, err
	}

	client, err := o.workspace.Client(ctx)
	if err != nil {
		return Overview{}, err
	}

	var read Overview
	if err := client.Get(ctx, overviewPath, nil, &read); err != nil {
		return Overview{}, err
	}

	on := sitesOf(c)

	if read.Pages != nil {
		for i, page := range read.Pages.Recent {
			shown, written := page.Shown()
			if written && (may.On("pages.show", page.UUID) && may.On("pages.update", page.UUID) || may.On("self.pages.show", page.UUID) && may.On("self.pages.update", page.UUID)) {
				read.Pages.Recent[i].URL = on.page("dashboard", "pages", page.UUID, shown.Language)
			}
		}
	}

	if read.Bookmarks != nil {
		for i, bookmark := range read.Bookmarks.Recent {
			if len(bookmark.Path) > 0 {
				read.Bookmarks.Recent[i].URL = on.page(bookmark.Language, bookmark.Path)
			}
		}
	}

	if read.Comments != nil {
		for i, comment := range read.Comments.Recent {
			if may.On("comments.show", comment.UUID) && may.On("comments.update", comment.UUID) {
				read.Comments.Recent[i].URL = on.page("dashboard", "comments", comment.UUID)
			}
		}
	}

	if read.Messages != nil {
		for i, message := range read.Messages.Recent {
			if may.On("contactus.show", message.UUID) {
				read.Messages.Recent[i].URL = on.page("dashboard", "contact-us", message.UUID)
			}
		}
	}

	return read, nil
}

// Forms are where a session that may do what may says writes a page, and
// changes who they are and their password: nowhere when the context cannot
// be read either, as it then says no website.
func (o *Overviews) Forms(may access.Access) Forms {
	c, err := o.workspace.Context()
	if err != nil {
		return Forms{}
	}

	on := sitesOf(c)
	forms := Forms{Profile: on.page("dashboard", "profile"), Password: on.page("dashboard", "profile", "password")}

	if may.On("pages.create", "") {
		forms.NewPage = on.page("dashboard", "pages", "new")
	}

	return forms
}

// page is where the page of the website at a path of parts is: nowhere when
// the context names no website.
func (s sites) page(parts ...string) string {
	if !s.reaches(resource.SiteWeb) {
		return ""
	}

	return s.address(resource.SiteWeb, path.Join("/", path.Join(parts...)))
}

// isSet reports whether a moment was said: the estate writes one that was
// not as the first of all.
func isSet(at time.Time) bool {
	return at.Year() > 1
}
