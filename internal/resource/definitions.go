package resource

import (
	"net/http"
	"strconv"
	"strings"
)

// flattened is a template of a text on one line, its line breaks spaces,
// cut to so many characters.
func flattened(field string, length int) string {
	return `{{truncate (join (split .` + field + ` "\n") " ") ` + strconv.Itoa(length) + `}}`
}

// columns is a table of one template per column.
func columns(templates ...string) string {
	return strings.Join(templates, "\t")
}

// corrolated is the field of a listed item holding it in each language it is
// in, as the API spells it.
const corrolated = "corrolated_items"

// corrolatedID identifies a row of a thing in one of its languages.
const corrolatedID = `{{.correlation_uuid}}/{{.language.code}}`

// corrolatedKey is the key of a thing in one of its languages: the
// correlation uuid its languages share, and the language's code.
func corrolatedKey() []string {
	return []string{"correlation_uuid", LanguageKey}
}

// one is the route of one of what list lists, in one of its languages.
func one(list string) string {
	return list + "/{correlation_uuid}/{language_code}"
}

// onePage is the path of the web dashboard's page of a row of what it lists
// at list, in the row's language.
func onePage(list string) string {
	return list + `/{{.correlation_uuid}}/{{.language.code}}`
}

// lastDefault is a template writing "true" of a default thing that is in no
// other language, which is not deleted: one that is goes on without the
// language deleted.
const lastDefault = `{{if .is_default}}{{if lt .versions 2}}true{{end}}{{end}}`

// fullName is a column of whom a row names in two fields, a first and a last
// name, either of which it may leave out.
const fullName = `{{with .first_name}}{{.}} {{end}}{{default "" .last_name}}`

// ifMoment is a template writing inner of a row whose field is a moment that
// is set: a message read.
func ifMoment(field, inner string) string {
	return `{{if ago .` + field + `}}` + inner + `{{end}}`
}

// unlessMoment is a template writing inner of a row whose field is no moment
// that is set: a message nobody read.
func unlessMoment(field, inner string) string {
	return `{{if not (ago .` + field + `)}}` + inner + `{{end}}`
}

// oncePassed is a template writing inner of a row whose field is a moment
// that is set and is not ahead: a page published by now.
func oncePassed(field, inner string) string {
	return ifMoment(field, `{{if ne (truncate (ago .`+field+`) 3) "in "}}`+inner+`{{end}}`)
}

// inLanguage is the address of a path of the website, whose own says no
// language, in a language: "/en/about", and "/en" for "/".
func inLanguage(language, path string) string {
	return `/` + language + `{{if ne ` + path + ` "/"}}{{` + path + `}}{{end}}`
}

// withoutWildcards is a template writing inner of a row whose field is a
// pattern only one path matches, which is that path.
func withoutWildcards(field, inner string) string {
	return `{{if eq (len (split .` + field + ` "*")) 1}}{{if eq (len (split .` + field + ` "?")) 1}}` + inner + `{{end}}{{end}}`
}

// edit is a link to the page of the web dashboard a row is changed on,
// offered where reading and changing it are allowed, as the dashboard
// offers it.
func edit(name, path string, audiences ...Audience) Link {
	return Link{Name: name, Kind: LinkEdit, Site: SiteWeb, Path: path, Requires: []Operation{OperationGet, OperationUpdate}, Audiences: audiences}
}

// show is a link to the page of the web dashboard a row is read on,
// offered where reading it is allowed.
func show(name, path string, audiences ...Audience) Link {
	return Link{Name: name, Kind: LinkView, Site: SiteWeb, Path: path, Requires: []Operation{OperationGet}, Audiences: audiences}
}

// public is a link to a public page of the website, which anybody opens.
func public(name string, kind LinkKind, path string, audiences ...Audience) Link {
	return Link{Name: name, Kind: kind, Site: SiteWeb, Path: path, Audiences: audiences}
}

// attending is what it takes to take an exam, or to go on with an attempt at
// one, as a row of the attempt names it.
var attending = &Permit{Permission: "exams.attend", Record: "exam_uuid", Owner: "exam_author_uuid"}

// taking is link, offered to whoever may attend the exam it is of.
func taking(link Link) Link {
	link.Permit = attending

	return link
}

// spamActions mark what is at path as spam, or as not spam, each offered of
// what is not that yet. The estate's spam detector learns from both.
func spamActions(things, path string) []Action {
	return []Action{
		{
			Name: "spam", Description: "Mark one or more " + things + " as spam", Method: http.MethodPut, Path: path + "/spam",
			Title: "Mark as spam", When: `{{if .` + SpamField + `}}{{else}}true{{end}}`,
		},
		{
			Name: "not-spam", Description: "Mark one or more " + things + " as not spam", Method: http.MethodPut, Path: path + "/not-spam",
			Title: "Not spam", When: `{{if .` + SpamField + `}}true{{end}}`,
		},
	}
}

// content are what is published: pages and what hangs off them.
var content = []Definition{
	{
		Name:        "page",
		Plural:      "pages",
		Title:       "Pages",
		Description: "Pages of the website, each shown at the paths its pattern matches, in the languages it is written in: one per language, keyed by the correlation uuid its languages share and its language code.",
		Section:     SectionContent,
		Key:         corrolatedKey(),
		Everyone: Paths{
			List:      "/api/dashboard/pages",
			Get:       one("/api/dashboard/pages"),
			Create:    "/api/dashboard/pages",
			Update:    "/api/dashboard/pages",
			Delete:    one("/api/dashboard/pages"),
			Revisions: one("/api/dashboard/pages") + "/revisions",
		},
		Mine: Paths{
			List:      "/api/dashboard/my/pages",
			Get:       one("/api/dashboard/my/pages"),
			Update:    "/api/dashboard/my/pages",
			Delete:    one("/api/dashboard/my/pages"),
			Revisions: one("/api/dashboard/my/pages") + "/revisions",
		},
		Versions: corrolated,
		Moments:  []string{"published_at"},
		Table:    columns(`{{.correlation_uuid}}`, `{{.language.code}}`, flattened("title", 50), `{{.pattern}}`, `{{.author.name}}`, `{{ago .published_at}}`),
		Headers:  map[string]string{"code": "LANGUAGE", "pattern": "PATH", "name": "AUTHOR", "published_at": "PUBLISHED"},
		ID:       corrolatedID,
		App: App{
			Table: columns(flattened("title", 60), `{{.pattern}}`, `{{.language.code}}`, `{{.author.name}}`, `{{default "Draft" (ago .published_at)}}`),
			New:   New{Name: "New page", Path: "/dashboard/pages/new"},
			Links: []Link{
				edit("Edit page", onePage("/dashboard/pages")),
				{Name: "Revisions", Kind: LinkList, Site: SiteWeb, Path: onePage("/dashboard/pages") + "/revisions", Requires: []Operation{OperationRevisions}},
				public("Open the page", LinkPublic, oncePassed("published_at", withoutWildcards("pattern", inLanguage(`{{.language.code}}`, ".pattern")))),
			},
		},
	},
	{
		Name:        "comment",
		Plural:      "comments",
		Title:       "Comments",
		Description: "Comments on pages, shown once they are approved.",
		Section:     SectionContent,
		Key:         []string{"uuid"},
		Everyone: Paths{
			List:   "/api/dashboard/comments",
			Get:    "/api/dashboard/comments/{uuid}",
			Create: "/api/dashboard/comments",
			Update: "/api/dashboard/comments",
			Delete: "/api/dashboard/comments/{uuid}",
		},
		Mine: Paths{
			List:   "/api/dashboard/my/comments",
			Get:    "/api/dashboard/my/comments/{uuid}",
			Update: "/api/dashboard/my/comments",
			Delete: "/api/dashboard/my/comments/{uuid}",
		},
		Spam:     "/api/dashboard/comments/spam",
		Actions:  spamActions("comments", "/api/dashboard/comments/{uuid}"),
		Defaults: map[string]any{"object_type": "page"},
		Table:    columns(`{{.uuid}}`, flattened("body", 40), `{{with .author}}{{.name}}{{end}}`, `{{.object_uuid}}`, `{{.language_code}}`, `{{ago .approved_at}}`, `{{ago .created_at}}`),
		Headers:  map[string]string{"object_uuid": "PAGE", "language_code": "LANGUAGE", "approved_at": "APPROVED", "created_at": "CREATED"},
		App: App{
			Table: columns(flattened("body", 60), `{{with .author}}{{.name}}{{end}}`, `{{default "Not approved" (ago .approved_at)}}`, `{{ago .created_at}}`),
			Links: []Link{
				edit("Edit comment", `/dashboard/comments/{{.uuid}}`, AudienceEveryone),
			},
		},
	},
	{
		Name:        "file",
		Plural:      "files",
		Title:       "Files",
		Description: "Files uploaded to be linked to, no larger than the uploader's subscription allows.",
		Section:     SectionContent,
		Key:         []string{"uuid"},
		Everyone: Paths{
			List:   "/api/dashboard/files",
			Delete: "/api/dashboard/files/{uuid}",
		},
		Mine: Paths{
			List:   "/api/dashboard/my/files",
			Delete: "/api/dashboard/my/files/{uuid}",
		},
		Table:   columns(`{{.uuid}}`, `{{.name}}`, `{{bytes .size}}`, `{{.mimetype}}`, `{{.owner_uuid}}`),
		Headers: map[string]string{"mimetype": "TYPE", "owner_uuid": "OWNER"},
		App: App{
			Table: columns(`{{.name}}`, `{{bytes .size}}`, `{{.mimetype}}`),
			Links: []Link{{Name: "View file", Kind: LinkView, Site: SiteAPI, Path: `/files/{{.uuid}}`}},
		},
	},
	{
		Name:        "element",
		Plural:      "elements",
		Title:       "Elements",
		Description: "What pages are built of beside their text: lists of pages, exams, menus and the rest, each made once in every language it is put on a page in.",
		Section:     SectionContent,
		Key:         corrolatedKey(),
		Everyone: Paths{
			List:   "/api/dashboard/elements",
			Get:    one("/api/dashboard/elements"),
			Create: "/api/dashboard/elements",
			Update: "/api/dashboard/elements",
			Delete: one("/api/dashboard/elements"),
		},
		Versions: corrolated,
		Filters: []Filter{
			{Name: LanguageKey, Description: "only the elements in a language"},
			{Name: "shared", Description: "only the elements made to be put on any page, not the pieces of one", Values: []string{"true"}},
		},
		Table:   columns(`{{.correlation_uuid}}`, `{{.language.code}}`, flattened("name", 40), `{{.body_type}}`, `{{ago .updated_at}}`),
		Headers: map[string]string{"code": "LANGUAGE", "body_type": "TYPE", "updated_at": "UPDATED"},
		ID:      corrolatedID,
		App: App{
			Table: columns(flattened("name", 60), `{{.body_type}}`, `{{.language.code}}`, `{{ago .updated_at}}`),
			New:   New{Name: "New element", Path: "/dashboard/elements/new"},
			Links: []Link{edit("Edit element", onePage("/dashboard/elements"))},
		},
	},
	{
		Name:        "contact",
		Plural:      "contact-us",
		Title:       "Contact messages",
		Description: "Messages sent through the contact form.",
		Section:     SectionContent,
		Key:         []string{"uuid"},
		Everyone: Paths{
			List:   "/api/dashboard/contact-us",
			Get:    "/api/dashboard/contact-us/{uuid}",
			Delete: "/api/dashboard/contact-us/{uuid}",
		},
		Spam: "/api/dashboard/contact-us/spam",
		Actions: append([]Action{
			{
				Name: "read", Description: "Mark one or more messages read", Method: http.MethodPut, Path: "/api/dashboard/contact-us/{uuid}/read", Body: map[string]any{"read": true},
				Title: "Mark as read", When: unlessMoment("read_at", "true"),
			},
			{
				Name: "unread", Description: "Mark one or more messages unread", Method: http.MethodPut, Path: "/api/dashboard/contact-us/{uuid}/read", Body: map[string]any{"read": false},
				Title: "Mark as unread", When: ifMoment("read_at", "true"),
			},
		}, spamActions("messages", "/api/dashboard/contact-us/{uuid}")...),
		Table:   columns(`{{.uuid}}`, flattened("subject", 40), `{{default "" .email}}`, `{{default "" .phone}}`, `{{ago .read_at}}`, `{{ago .created_at}}`),
		Headers: map[string]string{"read_at": "READ", "created_at": "RECEIVED"},
		App: App{
			Table: columns(flattened("subject", 50), `{{default "" .email}}`, `{{default "" .phone}}`, `{{ago .created_at}}`, `{{default "Unread" (ago .read_at)}}`),
			Links: []Link{show("View message", `/dashboard/contact-us/{{.uuid}}`)},
		},
	},
}

// learning are exams, what they ask, and the licenses passing them issues.
var learning = []Definition{
	{
		Name:        "question",
		Plural:      "questions",
		Title:       "Questions",
		Description: "Questions exams draw from: a choice of one or more options, a text, or code an examiner runs.",
		Section:     SectionLearning,
		Key:         corrolatedKey(),
		Everyone: Paths{
			List:   "/api/dashboard/questions",
			Get:    one("/api/dashboard/questions"),
			Create: "/api/dashboard/questions",
			Update: "/api/dashboard/questions",
			Delete: one("/api/dashboard/questions"),
		},
		Mine: Paths{
			List:   "/api/dashboard/my/questions",
			Get:    one("/api/dashboard/my/questions"),
			Update: "/api/dashboard/my/questions",
			Delete: one("/api/dashboard/my/questions"),
		},
		Versions: corrolated,
		Filters: []Filter{
			{Name: LanguageKey, Description: "only the questions in a language"},
			{Name: "kind", Description: "only the questions of a kind", Values: []string{"single_choice", "multiple_choice", "text", "code"}},
		},
		Table:   columns(`{{.correlation_uuid}}`, `{{.kind}}`, `{{.language.code}}`, `{{default "" .difficulty}}`, flattened("prompt", 50)),
		Headers: map[string]string{"code": "LANGUAGE"},
		ID:      corrolatedID,
		App: App{
			Table: columns(flattened("prompt", 60), `{{.kind}}`, `{{default "" .difficulty}}`, `{{.language.code}}`),
			New:   New{Name: "New question", Path: "/dashboard/questions/new"},
			Links: []Link{edit("Edit", onePage("/dashboard/questions"))},
		},
	},
	{
		Name:        "exam",
		Plural:      "exams",
		Title:       "Exams",
		Description: "Exams of stages, each drawing its questions at random, passed at a score and issuing a license from a template.",
		Section:     SectionLearning,
		Key:         corrolatedKey(),
		Everyone: Paths{
			List:   "/api/dashboard/exams",
			Get:    one("/api/dashboard/exams"),
			Create: "/api/dashboard/exams",
			Update: "/api/dashboard/exams",
			Delete: one("/api/dashboard/exams"),
		},
		Mine: Paths{
			List:   "/api/dashboard/my/exams",
			Get:    one("/api/dashboard/my/exams"),
			Update: "/api/dashboard/my/exams",
			Delete: one("/api/dashboard/my/exams"),
		},
		Versions: corrolated,
		Filters: []Filter{
			{Name: LanguageKey, Description: "only the exams in a language"},
		},
		Table:   columns(`{{.correlation_uuid}}`, `{{.language.code}}`, flattened("title", 40), `{{.stages}}`, `{{.passing_score}}%`, `{{.attempts.total}}`, `{{.attempts.in_progress}}`, `{{.attempts.passed}}`),
		Headers: map[string]string{"code": "LANGUAGE", "passing_score": "PASSING SCORE", "total": "ATTEMPTS"},
		ID:      corrolatedID,
		App: App{
			Table: columns(flattened("title", 50), `{{.language.code}}`, `{{.stages}}`, `{{.passing_score}}%`, `{{.attempts.total}}`, `{{.attempts.passed}}`),
			New:   New{Name: "New exam", Path: "/dashboard/exams/new"},
			Links: []Link{
				edit("Edit", onePage("/dashboard/exams")),
				{Name: "Attempts", Kind: LinkList, Site: SiteApp, Resource: "exam-attempt", Path: `exam_uuid={{.correlation_uuid}}&language_code={{.language.code}}`},
			},
		},
	},
	{
		Name:        "attendable-exam",
		Plural:      "attendable-exams",
		Title:       "Attendable exams",
		Description: "The exams one may attempt, or is attempting, as one's roles allow attending them.",
		Section:     SectionLearning,
		Key:         corrolatedKey(),
		Mine: Paths{
			List: "/api/dashboard/attendable-exams",
			Get:  "/api/exams/{correlation_uuid}",
		},
		Filters: []Filter{
			{Name: LanguageKey, Description: "only the exams in a language"},
		},
		Table:   columns(`{{.correlation_uuid}}`, `{{.language_code}}`, flattened("title", 40), `{{.questions}}`, `{{.passing_score}}%`, `{{default "unlimited" .attempts_left}}`, `{{default "" .in_progress_uuid}}`),
		Headers: map[string]string{"language_code": "LANGUAGE", "passing_score": "PASSING SCORE", "in_progress_uuid": "IN PROGRESS"},
		App: App{
			Permit: attending,
			Table:  columns(flattened("title", 50), `{{.language_code}}`, `{{.questions}}`, `{{.passing_score}}%`, `{{default "unlimited" .attempts_left}}`, `{{if .in_progress_uuid}}yes{{end}}`),
			Links: []Link{
				public("Continue your attempt", LinkPublic, `{{with .in_progress_uuid}}/{{$.language_code}}/exams/attempts/{{.}}{{end}}`),
				public("Start the exam", LinkPublic, `{{with .in_progress_uuid}}{{else}}/{{.language_code}}/exams/{{.correlation_uuid}}{{end}}`),
			},
		},
	},
	{
		Name:        "exam-attempt",
		Plural:      "exam-attempts",
		Title:       "Exam attempts",
		Description: "Attempts made at exams, as they were asked and answered, graded once every answer is evaluated.",
		Section:     SectionLearning,
		Key:         []string{"uuid"},
		Everyone: Paths{
			List: "/api/dashboard/exam-attempts",
			Get:  "/api/dashboard/exam-attempts/{uuid}",
		},
		Mine: Paths{
			List: "/api/dashboard/my/exam-attempts",
			Get:  "/api/dashboard/my/exam-attempts/{uuid}",
		},
		Actions: []Action{
			{
				Name: "finish", Description: "Finish one or more of one's attempts before they are all answered or their time is up", Method: http.MethodPost, Path: "/api/exam-attempts/{uuid}/finish", Mine: true,
				Title:   "Finish attempt",
				Confirm: "Finish this attempt? The questions you haven't answered stay unanswered, and the attempt is graded on what you did answer. You can't go back to it.",
				When:    `{{eq .status "in_progress"}}`,
				Permit:  attending,
			},
		},
		Filters: []Filter{
			{Name: "exam_uuid", Description: "only the attempts at an exam, by its correlation uuid"},
			{Name: LanguageKey, Description: "only the attempts at exams in a language"},
			{Name: "user_uuid", Description: "only the attempts somebody made", Audiences: []Audience{AudienceEveryone}},
		},
		Table:   columns(`{{.uuid}}`, flattened("exam_title", 30), fullName, `{{.status}}`, `{{default "" .score}}`, `{{.passing_score}}`, `{{ago .started_at}}`, `{{ago .finished_at}}`),
		Headers: map[string]string{"exam_title": "EXAM", "first_name": "NAME", "passing_score": "PASSING SCORE", "started_at": "STARTED", "finished_at": "FINISHED"},
		App: App{
			Table: columns(flattened("exam_title", 40), fullName, `{{.status}}`, `{{default "" .score}}`, `{{ago .started_at}}`, `{{ago .finished_at}}`),
			Links: []Link{
				show("View", `/dashboard/exam-attempts/{{.uuid}}`, AudienceEveryone),
				taking(public("Resume", LinkPublic, `{{if eq .status "in_progress"}}/{{.language_code}}/exams/attempts/{{.uuid}}{{end}}`, AudienceMine)),
				show("View", `{{if ne .status "in_progress"}}/dashboard/exam-attempts/{{.uuid}}{{end}}`, AudienceMine),
				public("View your license", LinkPublic, `{{with .license_uuid}}/license/{{.}}{{end}}`, AudienceMine),
			},
		},
	},
	{
		Name:        "license-template",
		Plural:      "license-templates",
		Title:       "License templates",
		Description: "What the licenses an exam issues say, and for how long they are valid.",
		Section:     SectionLearning,
		Key:         []string{"uuid"},
		Everyone: Paths{
			List:   "/api/dashboard/license-templates",
			Get:    "/api/dashboard/license-templates/{uuid}",
			Create: "/api/dashboard/license-templates",
			Update: "/api/dashboard/license-templates",
			Delete: "/api/dashboard/license-templates/{uuid}",
		},
		Mine: Paths{
			List:   "/api/dashboard/my/license-templates",
			Get:    "/api/dashboard/my/license-templates/{uuid}",
			Update: "/api/dashboard/my/license-templates",
			Delete: "/api/dashboard/my/license-templates/{uuid}",
		},
		Table:   columns(`{{.uuid}}`, flattened("title", 40), `{{.validity_seconds}}`, `{{ago .updated_at}}`),
		Headers: map[string]string{"updated_at": "UPDATED"},
		App: App{
			Table: columns(flattened("title", 50), `{{default "Forever" (duration .validity_seconds)}}`, `{{ago .updated_at}}`),
			New:   New{Name: "New license template", Path: "/dashboard/license-templates/new"},
			Links: []Link{edit("Edit", `/dashboard/license-templates/{{.uuid}}`)},
		},
	},
	{
		Name:        "license",
		Plural:      "licenses",
		Title:       "Licenses",
		Description: "Licenses issued for passing exams, or by hand, readable by anybody given their link.",
		Section:     SectionLearning,
		Key:         []string{"uuid"},
		Everyone: Paths{
			List:   "/api/dashboard/licenses",
			Get:    "/api/dashboard/licenses/{uuid}",
			Create: "/api/dashboard/licenses",
			Delete: "/api/dashboard/licenses/{uuid}",
		},
		Mine: Paths{
			List: "/api/dashboard/my/licenses",
			Get:  "/api/licenses/{uuid}",
		},
		Filters: []Filter{
			{Name: "user_uuid", Description: "only the licenses somebody holds", Audiences: []Audience{AudienceEveryone}},
			{Name: "exam_uuid", Description: "only the licenses an exam issued, by its correlation uuid", Audiences: []Audience{AudienceEveryone}},
		},
		Table:   columns(`{{.uuid}}`, flattened("title", 40), `{{.topic}}`, fullName, `{{ago .issued_at}}`, `{{ago .expires_at}}`, `{{.expired}}`),
		Headers: map[string]string{"first_name": "HOLDER", "issued_at": "ISSUED", "expires_at": "EXPIRES"},
		App: App{
			Table: columns(fullName, `{{.topic}}`, flattened("title", 40), `{{ago .issued_at}}`, `{{default "Never" (ago .expires_at)}}`),
			New:   New{Name: "Issue a license", Path: "/dashboard/licenses/new"},
			Links: []Link{
				show("View", `/dashboard/licenses/{{.uuid}}`, AudienceEveryone),
				public("View license", LinkPublic, `/license/{{.uuid}}`, AudienceMine),
			},
		},
	},
}

// administration are who may do what, and what everybody did.
var administration = []Definition{
	{
		Name:        "user",
		Plural:      "users",
		Title:       "Users",
		Description: "The accounts that sign in, with the roles and the subscription they are given.",
		Section:     SectionAdministration,
		Key:         []string{"uuid"},
		Everyone: Paths{
			List:   "/api/dashboard/users",
			Get:    "/api/dashboard/users/{uuid}",
			Create: "/api/dashboard/users",
			Update: "/api/dashboard/users",
			Delete: "/api/dashboard/users/{uuid}",
		},
		Actions: []Action{
			{Name: "signout", Description: "Sign one or more users out of every session but the one asking", Method: http.MethodDelete, Path: "/api/dashboard/users/{uuid}/sessions"},
		},
		Table: columns(`{{.uuid}}`, `{{default "" .username}}`, `{{default "" .name}}`, `{{default "" .email}}`),
		App: App{
			Table: columns(`{{default "" .name}}`, `{{default "" .username}}`, `{{default "" .email}}`),
			New:   New{Name: "New user", Path: "/dashboard/users/new"},
			Links: []Link{edit("Edit user", `/dashboard/users/{{.uuid}}`)},
		},
	},
	{
		Name:        "role",
		Plural:      "roles",
		Title:       "Roles",
		Description: "What their holders may do: statements allowing or disallowing actions on resources, a disallow outweighing every allow.",
		Section:     SectionAdministration,
		Key:         corrolatedKey(),
		Everyone: Paths{
			List:   "/api/dashboard/roles",
			Get:    one("/api/dashboard/roles"),
			Create: "/api/dashboard/roles",
			Update: "/api/dashboard/roles",
			Delete: one("/api/dashboard/roles"),
		},
		Mine: Paths{
			List: "/api/dashboard/profile/roles",
		},
		Versions: corrolated,
		Table:    columns(`{{.correlation_uuid}}`, `{{.language.code}}`, flattened("title", 50), `{{if .is_default}}yes{{end}}`),
		Headers:  map[string]string{"code": "LANGUAGE", "is_default": "DEFAULT"},
		ID:       corrolatedID,
		App: App{
			Audiences: []Audience{AudienceEveryone},
			Table:     columns(flattened("title", 60), `{{.language.code}}`, `{{if .is_default}}yes{{end}}`),
			New:       New{Name: "New role", Path: "/dashboard/roles/new"},
			Links:     []Link{edit("Edit role", onePage("/dashboard/roles"))},
			Protected: lastDefault,
		},
	},
	{
		Name:        "subscription",
		Plural:      "subscriptions",
		Title:       "Subscriptions",
		Description: "What their holders may have, in VMs, snapshots and uploads, and the roles they hold while on one.",
		Section:     SectionAdministration,
		Key:         corrolatedKey(),
		Everyone: Paths{
			List:   "/api/dashboard/subscriptions",
			Get:    one("/api/dashboard/subscriptions"),
			Create: "/api/dashboard/subscriptions",
			Update: "/api/dashboard/subscriptions",
			Delete: one("/api/dashboard/subscriptions"),
		},
		Versions: corrolated,
		Table: columns(
			`{{.correlation_uuid}}`,
			`{{.language.code}}`,
			flattened("name", 40),
			`{{with .quotas.vms}}{{.max}}{{else}}unlimited{{end}}`,
			`{{with .quotas.snapshots}}{{.max}}{{else}}unlimited{{end}}`,
			`{{with .quotas.uploads}}{{bytes .max_size}}{{else}}unlimited{{end}}`,
			`{{if .is_default}}yes{{end}}`,
		),
		Headers: map[string]string{"code": "LANGUAGE", "uploads": "UPLOAD SIZE", "is_default": "DEFAULT"},
		ID:      corrolatedID,
		App: App{
			Table: columns(
				flattened("name", 60),
				`{{.language.code}}`,
				`{{with .quotas.vms}}{{.max}}{{else}}unlimited{{end}}`,
				`{{with .quotas.snapshots}}{{.max}}{{else}}unlimited{{end}}`,
				`{{with .quotas.uploads}}{{bytes .max_size}}{{else}}unlimited{{end}}`,
				`{{if .is_default}}yes{{end}}`,
			),
			New:       New{Name: "New subscription", Path: "/dashboard/subscriptions/new"},
			Links:     []Link{edit("Edit subscription", onePage("/dashboard/subscriptions"))},
			Protected: lastDefault,
		},
	},
	{
		Name:        "language",
		Plural:      "languages",
		Title:       "Languages",
		Description: "The languages content is written in, one of them the default.",
		Section:     SectionAdministration,
		Key:         []string{"code"},
		Everyone: Paths{
			List:   "/api/dashboard/languages",
			Get:    "/api/dashboard/languages/{code}",
			Create: "/api/dashboard/languages",
			Update: "/api/dashboard/languages",
			Delete: "/api/dashboard/languages/{code}",
		},
		Table:   columns(`{{.code}}`, `{{.name}}`, `{{if .is_default}}yes{{end}}`),
		Headers: map[string]string{"is_default": "DEFAULT"},
		App: App{
			New:       New{Name: "New language", Path: "/dashboard/languages/new"},
			Links:     []Link{edit("Edit language", `/dashboard/languages/{{.code}}`)},
			Protected: `{{.is_default}}`,
		},
	},
	{
		Name:        "permission",
		Plural:      "permissions",
		Title:       "Permissions",
		Description: "Every action a role's statements may allow or disallow.",
		Section:     SectionAdministration,
		Key:         []string{"value"},
		Everyone: Paths{
			List: "/api/dashboard/permissions",
		},
		Table:   columns(`{{.value}}`, `{{.name}}`),
		Headers: map[string]string{"value": "PERMISSION", "name": "DESCRIPTION"},
		App:     App{Hidden: true},
	},
	{
		Name:        "audit-log",
		Plural:      "audit-logs",
		Title:       "Audit logs",
		Description: "Every action taken through the API: who took it, on what, from where, and what it was answered.",
		Section:     SectionAdministration,
		Key:         []string{"uuid"},
		Everyone: Paths{
			List: "/api/dashboard/audit-logs",
		},
		Mine: Paths{
			List: "/api/dashboard/my/audit-logs",
		},
		Actions: []Action{
			{Name: "activity", Description: "Count the actions taken a step at a time", Method: http.MethodGet, Path: "/api/dashboard/audit-logs/activity"},
			{Name: "activity", Description: "Count the actions taken a step at a time", Method: http.MethodGet, Path: "/api/dashboard/my/audit-logs/activity", Mine: true},
		},
		Filters: []Filter{
			{Name: "kind", Description: "only the actions of a kind", Values: []string{"read", "create", "update", "delete"}},
			{Name: "ip", Description: "only what was done from an address"},
			{Name: "from", Description: "only what was done at this moment or later", Moment: true},
			{Name: "to", Description: "only what was done at this moment or earlier", Moment: true},
			{Name: "user_uuid", Description: "only what somebody did", Audiences: []Audience{AudienceEveryone}},
		},
		Cursor:  "before",
		Table:   columns(`{{ago .occurred_at}}`, `{{.kind}}`, `{{.action}}`, `{{default "" .entity.id}}`, `{{.status}}`, `{{with .user}}{{default .uuid .username}}{{end}}`, `{{default "" .ip}}`),
		Headers: map[string]string{"occurred_at": "WHEN", "id": "ENTITY", "user": "USER"},
		App: App{
			Table: columns(`{{ago .occurred_at}}`, `{{.kind}}`, `{{.action}}`, `{{.status}}`, `{{with .user}}{{default (default "" .username) .name}}{{end}}`, `{{default "" .ip}}`),
		},
	},
}

// account are what is about the one signed in.
var account = []Definition{
	{
		Name:        "bookmark",
		Plural:      "bookmarks",
		Title:       "Bookmarks",
		Description: "The pages one bookmarked, each in a language.",
		Section:     SectionAccount,
		Key:         []string{"object_uuid", "language_code"},
		Mine: Paths{
			List:   "/api/dashboard/my/bookmarks",
			Delete: "/api/dashboard/my/bookmarks",
		},
		Defaults: map[string]any{"object_type": "page"},
		Table:    columns(`{{.object_uuid}}`, `{{.language_code}}`, flattened("title", 50), `{{ago .created_at}}`),
		Headers:  map[string]string{"object_uuid": "PAGE", "language_code": "LANGUAGE", "created_at": "CREATED"},
		App: App{
			Table: columns(flattened("title", 60), `{{.language_code}}`, `{{ago .created_at}}`),
			Links: []Link{public("View bookmark", LinkView, `{{if .path}}`+inLanguage(`{{.language_code}}`, ".path")+`{{end}}`)},
		},
	},
	{
		Name:        "session",
		Plural:      "sessions",
		Title:       "Sessions",
		Description: "Where one is signed in: every token is issued in a session, and a token whose session is gone is refused at once.",
		Section:     SectionAccount,
		Key:         []string{"uuid"},
		Mine: Paths{
			List:   "/api/dashboard/profile/sessions",
			Delete: "/api/dashboard/profile/sessions/{uuid}",
		},
		Actions: []Action{
			{
				Name: "rm-others", Description: "Sign out of every session but this one", Method: http.MethodDelete, Path: "/api/dashboard/profile/sessions/others", Mine: true,
				Title: "Terminate all other sessions", Confirm: "Terminate every other session? Only this device stays signed in.",
			},
		},
		Table: columns(
			`{{.uuid}}`,
			`{{if .current}}yes{{end}}`,
			`{{with .client}}{{default .id .name}}{{end}}`,
			`{{default "" .device.browser}}`,
			`{{default "" .device.os}}`,
			`{{with .impersonated_user}}{{default .uuid .username}}{{end}}`,
			`{{default "" .ip}}`,
			`{{ago .last_activity.at}}`,
			`{{ago .created_at}}`,
		),
		Headers: map[string]string{"impersonated_user": "AS", "at": "LAST ACTIVE", "created_at": "CREATED"},
		App: App{
			Table: columns(
				`{{if .current}}yes{{end}}`,
				`{{with .client}}{{default .id .name}}{{end}}`,
				`{{default "" .device.browser}}`,
				`{{default "" .device.os}}`,
				`{{with .impersonated_user}}{{default (default "" .username) .name}}{{end}}`,
				`{{default "" .ip}}`,
				`{{ago .last_activity.at}}`,
				`{{ago .created_at}}`,
			),
		},
	},
}
