package app

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"

	"github.com/Tarhche/cli/internal/desktop"
)

const (
	// avatarSize is how large the picture of who is signed in is.
	avatarSize = 56

	// tileWidth is how wide a number is at least, tileWidest at most, and
	// partWidth how wide a part under them is at least.
	tileWidth  = 150
	tileWidest = 420
	partWidth  = 300

	// bodyLength is how much of a comment is shown.
	bodyLength = 140
)

// unreadPart is what is said of a part that could not be read.
const unreadPart = "Couldn't be loaded right now"

// home is where the app starts, and goes back to: every session may see it.
var home = view{page: pageOverview}

// overview is the page the app starts on.
type overview struct {
	s   scope
	may access
	all desktop.Overview

	// again reads it all again.
	again func()
}

// overviewPage is what the app starts with, as the web dashboard does: who
// is signed in, how much they have, how much the site has for whoever looks
// after any of it, their subscription, what they are likely to have come for,
// and the latest of each. What the session may not see is left out.
func overviewPage(s scope) fluidui.Element {
	may := s.session.access.Get()
	all := read(s, 0, func(ctx context.Context) (desktop.Overview, error) { return s.overviews.Read(ctx, may.may) })
	s.ends(s.uploaded.Watch(func(int) { all.reload() }))

	return fillingSlot[reading[desktop.Overview]](s, all.state, func(s scope, r reading[desktop.Overview]) fluidui.Element {
		if !r.Ready && len(r.Failure) == 0 {
			return waiting("")
		}

		o := overview{s: s, may: may, all: r.Value, again: all.reload}

		parts := []fluidui.Element{o.greeting()}
		if r.Ready {
			parts = append(parts, o.numbers()...)
			parts = append(parts, o.plan()...)
		}

		if len(r.Failure) > 0 {
			parts = append(parts, notice("triangle-alert", "Your overview couldn't be loaded right now", sentence(r.Failure), fluidui.ToneWarning))
		}

		return scrolling(append(parts, fluidui.FlexRow(o.parts()...).Wrap().Gap(12).Fluid().NoShrink())...)
	})
}

// greeting is who is signed in: what they are called, the subscription they
// are on, and their roles.
func (o overview) greeting() fluidui.Element {
	user := o.all.Profile
	if user == nil {
		user = o.s.session.status.Get().User
	}

	if user == nil {
		user = &desktop.User{}
	}

	called := firstOf(user.Name, user.Username)
	said := "Welcome back" + prefixed(", ", called)

	var held []fluidui.Element
	if plan := o.all.Plan; plan != nil && plan.Subscription != nil {
		held = append(held, hinted(marked(lucide.Crown, plan.Subscription.Name, fluidui.ToneWarning), "Your subscription"))
	}

	for _, role := range o.all.Roles {
		title, description := role.Said()
		held = append(held, hinted(marked(lucide.KeyRound, title, fluidui.ToneMuted), description))
	}

	named := []fluidui.Element{fluidui.Text(said).FontSize(sizeTitle).Weight(600).Fluid()}
	if len(held) > 0 {
		named = append(named, fluidui.FlexRow(held...).Wrap().Gap(6).Fluid())
	}

	source := ""
	if len(user.Avatar) > 0 {
		source = libraryPicture + user.Avatar
	}

	return row(14,
		fluidui.NewAvatar(fluidui.AvatarProps{Fallback: initials(called), Source: source, Fit: fluidui.ImageCover}).
			Size(avatarSize, avatarSize).NoShrink().AccessibleName(firstOf(called, "You")),
		fluidui.FlexColumn(named...).Gap(6).Grow(1).MinWidth(fluidui.Px(0)),
		iconButton(lucide.RefreshCw, "Read it again", o.again),
	).Fluid().NoShrink()
}

// marked is a word said of somebody, after an icon.
func marked(icon lucide.Icon, text string, tone fluidui.Tone) fluidui.Element {
	said := fluidui.NewBadge(text, fluidui.Secondary).Tone(tone).NoShrink()
	said.Widget.Icons = fluidui.IconSlots{Leading: icon}
	said.Widget.Accessibility = &fluidui.AccessibilityOptions{Role: fluidui.AccessibilityText}

	return said
}

// hinted is an element saying more of itself to whoever points at it.
func hinted(said fluidui.Element, more string) fluidui.Element {
	if len(more) == 0 {
		return said
	}

	said.Widget.Accessibility.Description = more

	return said.WithTooltip(more)
}

// initials are the first letters of a name's first and last words.
func initials(name string) string {
	words := strings.Fields(name)
	if len(words) == 0 {
		return "?"
	}

	said := firstLetter(words[0])
	if len(words) > 1 {
		said += firstLetter(words[len(words)-1])
	}

	return strings.ToUpper(said)
}

func firstLetter(word string) string {
	for _, letter := range word {
		return string(letter)
	}

	return ""
}

// tile is a number, and where what it counts is listed.
type tile struct {
	part  string
	title string
	icon  lucide.Icon
	tone  fluidui.Tone
	to    view

	// known says it was read: value is how many, made what of under it, and
	// detail what there is to know of them, which waits for somebody when
	// pressing says so.
	known    bool
	value    int
	made     string
	detail   string
	pressing bool
}

// numbers are how much the session's own has, then how much the site has,
// under a title of its own so that it is not taken for theirs.
func (o overview) numbers() []fluidui.Element {
	var parts []fluidui.Element

	if own := o.tiles(o.own()); len(own) > 0 {
		parts = append(parts, fluidui.FlexRow(own...).Wrap().Gap(12).Fluid().NoShrink())
	}

	if site := o.tiles(o.site()); len(site) > 0 {
		parts = append(parts, column(8,
			quiet("SITE").Weight(600),
			fluidui.FlexRow(site...).Wrap().Gap(12).Fluid().NoShrink(),
		).NoShrink())
	}

	return parts
}

// own are the numbers of what is one's own.
func (o overview) own() []tile {
	pages := tile{part: desktop.PartPages, title: "Pages", icon: lucide.NotebookText, tone: fluidui.ToneInfo, to: view{page: pageResource, name: "page", audience: audienceMine}}
	if p := o.all.Pages; p != nil {
		pages.known, pages.value, pages.detail = true, p.Total, numberText(p.Published)+" published"
	}

	bookmarks := tile{part: desktop.PartBookmarks, title: "Bookmarks", icon: lucide.Bookmark, tone: fluidui.ToneWarning, to: view{page: pageResource, name: "bookmark"}}
	if b := o.all.Bookmarks; b != nil {
		bookmarks.known, bookmarks.value, bookmarks.detail = true, b.Total, "Saved to read later"
	}

	quotas := o.quotas()

	files := tile{part: desktop.PartFiles, title: "Files", icon: lucide.File, tone: fluidui.ToneTeal, to: view{page: pageFiles}}
	if f := o.all.Files; f != nil {
		files.known, files.value, files.detail = true, f.Total, "Uploaded by you"

		if quotas.Uploads != nil && quotas.Uploads.Max > 0 {
			files.detail = "Your plan allows " + numberText(quotas.Uploads.Max)
		}
	}

	vms := tile{part: desktop.PartVMs, title: "VMs", icon: lucide.Server, tone: fluidui.TonePurple, to: view{page: pageVMs}}
	if v := o.all.VMs; v != nil {
		vms.known, vms.value, vms.detail = true, v.Total, numberText(v.Running)+" running"

		if quotas.VMs != nil {
			vms.detail = joined(vms.detail, "your plan allows "+numberText(quotas.VMs.Max))
		}
	}

	return []tile{pages, bookmarks, files, vms}
}

// site are the numbers of what the whole site has.
func (o overview) site() []tile {
	everyones := func(name string) view { return view{page: pageResource, name: name, audience: audienceEveryone} }

	pages := tile{part: desktop.PartAllPages, title: "Unpublished", icon: lucide.FileX, tone: fluidui.ToneMuted, to: everyones("page")}
	if p := o.all.AllPages; p != nil {
		pages.known, pages.value, pages.detail = true, p.Unpublished(), "of "+counted(p.Total, "page")
	}

	users := tile{part: desktop.PartUsers, title: "Users", icon: lucide.Users, tone: fluidui.ToneInfo, to: everyones("user")}
	if u := o.all.Users; u != nil {
		users.known, users.value, users.detail = true, u.Total, "Accounts on the site"
	}

	elements := tile{part: desktop.PartElements, title: "Elements", icon: lucide.Blocks, tone: fluidui.TonePink, to: everyones("element")}
	if e := o.all.Elements; e != nil {
		elements.known, elements.value, elements.detail = true, e.Total, "On the site's pages"
	}

	comments := tile{part: desktop.PartComments, title: "Comments", icon: lucide.MessageSquare, tone: fluidui.TonePurple, to: everyones("comment")}
	if c := o.all.Comments; c != nil {
		comments.known, comments.value, comments.made, comments.detail = true, c.Total, spamText(c.NotSpam, c.Spam), "All approved"

		if c.Pending > 0 {
			comments.detail, comments.pressing = numberText(c.Pending)+" awaiting approval", true
		}
	}

	messages := tile{part: desktop.PartMessages, title: "Contact messages", icon: lucide.Mail, tone: fluidui.ToneDestructive, to: everyones("contact")}
	if m := o.all.Messages; m != nil {
		messages.known, messages.value, messages.made = true, m.Total, spamText(m.NotSpam, m.Spam)
		messages.detail, messages.pressing = numberText(m.Unread)+" unread", m.Unread > 0
	}

	return []tile{pages, users, elements, comments, messages}
}

// spamText is how many of something were not taken for spam, and how many
// were.
func spamText(notSpam, spam int) string {
	return numberText(notSpam) + " not spam, " + numberText(spam) + " spam"
}

// quotas are what one's subscription limits: nothing when one is on none.
func (o overview) quotas() desktop.Quotas {
	if o.all.Plan == nil || o.all.Plan.Subscription == nil {
		return desktop.Quotas{}
	}

	return o.all.Plan.Subscription.Quotas
}

// tiles are those of the numbers the session may see, each leading to what
// it counts as far as the session may list it.
func (o overview) tiles(all []tile) []fluidui.Element {
	var shown []fluidui.Element

	for _, t := range all {
		if !t.known && !o.all.Lacks(t.part) {
			continue
		}

		var open func()
		if o.may.allows(t.to) {
			open = func() { o.s.open(t.to) }
		}

		shown = append(shown, t.element(open))
	}

	return shown
}

func (t tile) element(open func()) fluidui.Element {
	value, detail := "—", quiet(unreadPart)

	if t.known {
		value, detail = numberText(t.value), quiet(t.detail)
	}

	if t.pressing {
		detail = detail.Weight(600).Tone(fluidui.ToneWarning)
	}

	parts := []fluidui.Element{
		fluidui.FlexRow(
			fluidui.Text(strings.ToUpper(t.title)).FontSize(11).Weight(700).Muted().Grow(1).MinWidth(fluidui.Px(0)),
			tinted(t.icon, t.tone),
		).Gap(8).Fluid(),
		fluidui.Text(value).FontSize(30).Weight(700).Fluid(),
	}

	if len(t.made) > 0 {
		parts = append(parts, quiet(t.made).Fluid())
	}

	return pressable(
		fluidui.FlexColumn(append(parts, detail.Fluid())...).Gap(4).Padding(14).Radius(12).
			Background(fluidui.Solid(fluidui.ColorCard)).Border(1, fluidui.Solid(fluidui.ColorBorder)),
		"Go to "+t.title, 12, open,
	).Basis(fluidui.Px(tileWidth)).Grow(1).MinWidth(fluidui.Px(tileWidth)).MaxWidth(fluidui.Px(tileWidest))
}

// tinted is an icon on a ground of its tone's colour.
func tinted(icon lucide.Icon, tone fluidui.Tone) fluidui.Element {
	return fluidui.NewCustom(func(r *fluidui.Renderer, bounds fluidui.Rect) {
		ink, ground := r.Theme.MutedForeground, r.Theme.Muted

		if tone != fluidui.ToneMuted {
			ink, ground = r.Theme.Primary, r.Theme.Primary
			ground.A = 38
		}

		r.Fill(bounds, 9, ground)
		_ = r.DrawIcon(fluidui.Rect{X: bounds.X + 8, Y: bounds.Y + 8, W: bounds.W - 16, H: bounds.H - 16}, icon, fluidui.IconOptions{Color: ink, StrokeWidth: 1.75})
	}).Tone(tone).Size(34, 34).NoShrink()
}

// pressable is a container that is pressed anywhere on it, which does what
// name says: as it is when there is nothing to do.
func pressable(container fluidui.Element, name string, radius float64, press func()) fluidui.Element {
	if press == nil {
		return container
	}

	over := fluidui.NewButton("", fluidui.ButtonProps{Variant: fluidui.Ghost, OnClick: press}).AccessibleName(name).
		Absolute(fluidui.Px(0), fluidui.Px(0), fluidui.Px(0), fluidui.Px(0))

	over.Widget.PaintControl = func(r *fluidui.Renderer, w *fluidui.Widget, state fluidui.ControlState) bool {
		if state.Hovered || state.Pressed {
			hover := r.Theme.Foreground
			hover.A = 12
			r.Fill(w.Bounds, radius, hover)
		}

		if state.Focused {
			r.Border(w.Bounds, radius, 2, r.Theme.Ring)
		}

		return true
	}

	return container.WithChildren(over)
}

// limit is something a subscription limits: how much it allows, how much of
// that is held, and what becomes of what is over it, each nothing where it
// says nothing.
type limit struct {
	title   string
	allowed string
	held    string
	over    string
}

// limits are what one's subscription limits.
func (o overview) limits() []limit {
	quotas, usage := o.quotas(), o.all.Plan.Usage

	vms := limit{title: "VMs"}
	if q := quotas.VMs; q != nil {
		vms.allowed = joined(counted(q.Max, "VM"), counted(q.CPUs, "vCPU"), sizeText(q.Memory), sizeText(q.Disk))
		vms.held, vms.over = heldText(usage.VMs, q.Max), enforcedText(q.Enforcement, "Stopped")
	}

	snapshots := limit{title: "Snapshots"}
	if q := quotas.Snapshots; q != nil {
		snapshots.allowed = counted(q.Max, "snapshot")
		snapshots.held, snapshots.over = heldText(usage.Snapshots, q.Max), enforcedText(q.Enforcement, "Can't be restored")
	}

	uploads := limit{title: "File uploads"}
	if q := quotas.Uploads; q != nil {
		uploads.allowed, uploads.over = "Up to "+sizeText(q.Largest), enforcedText(q.Enforcement, "Stopped")

		if q.Max > 0 {
			uploads.allowed = joined(uploads.allowed, counted(q.Max, "file"))
			uploads.held = heldText(usage.Files, q.Max)
		}
	}

	return []limit{vms, snapshots, uploads}
}

// heldText is how much of what is allowed is held.
func heldText(held, allowed int) string {
	return "You use " + numberText(held) + " of " + numberText(allowed)
}

// enforcedText is what becomes of what is over a quota, stopped being what
// stopping it is.
func enforcedText(e desktop.Enforcement, stopped string) string {
	if e.Mode != desktop.EnforcementHard {
		return "What is over its limits: Kept."
	}

	done := "Deleted"
	if e.Action == desktop.ExcessStopped {
		done = stopped
	}

	return "What is over its limits: " + done + " after " + graceText(e.Grace) + "."
}

// graceText is a grace of seconds: in days when it is so many, in hours
// otherwise.
func graceText(seconds int64) string {
	const day = 24 * 60 * 60

	if seconds > 0 && seconds%day == 0 {
		return counted(int(seconds/day), "day")
	}

	return counted(int(seconds/(60*60)), "hour")
}

// excessText is what becomes of something over one's subscription, and when.
func excessText(e desktop.Excess) string {
	enforced := e.EnforcedAt.Year() > 1

	switch {
	case e.Action == desktop.ExcessDeleted && enforced:
		return "Deleted: over your plan"
	case e.Action == desktop.ExcessDeleted:
		return "Over your plan: deleted on " + momentText(e.DueAt)
	case e.Action != desktop.ExcessStopped:
		return "Over your plan: kept"
	case e.Kind == desktop.ExcessSnapshot && enforced:
		return "Can't be restored: over your plan"
	case e.Kind == desktop.ExcessSnapshot:
		return "Over your plan: can't be restored from " + momentText(e.DueAt)
	case enforced:
		return "Stopped: over your plan"
	default:
		return "Over your plan: stops on " + momentText(e.DueAt)
	}
}

// excessKinds are what the kinds of things over a subscription are called.
var excessKinds = map[string]string{desktop.ExcessVM: "VM", desktop.ExcessSnapshot: "Snapshot", desktop.ExcessFile: "File"}

// plan is one's subscription: what it allows, how much of that is used, and
// what is over it. Nothing for who is on none.
func (o overview) plan() []fluidui.Element {
	if o.all.Lacks(desktop.PartSubscription) {
		return []fluidui.Element{card("Your subscription", quiet(unreadPart))}
	}

	if o.all.Plan == nil || o.all.Plan.Subscription == nil {
		return nil
	}

	var limits []fluidui.Element

	for _, l := range o.limits() {
		said := []fluidui.Element{quiet(l.title), body(firstOf(l.allowed, "Unlimited")).Weight(500).Fluid()}

		if len(l.held) > 0 {
			said = append(said, body(l.held).FontSize(13).Fluid())
		}

		if len(l.over) > 0 {
			said = append(said, quiet(l.over).Fluid())
		}

		limits = append(limits, fluidui.FlexColumn(said...).Gap(3).Basis(fluidui.Px(220)).Grow(1).MinWidth(fluidui.Px(0)))
	}

	parts := []fluidui.Element{
		row(8, heading("Your subscription"), tag(o.all.Plan.Subscription.Name, fluidui.ToneWarning)).Wrap().Fluid(),
		fluidui.FlexRow(limits...).Wrap().GapXY(14, 24).Fluid(),
	}

	if len(o.all.Plan.Over) > 0 {
		parts = append(parts, o.excess())
	}

	return []fluidui.Element{card("", parts...)}
}

// excess are the things over one's subscription: what each is, why it is,
// and what becomes of it.
func (o overview) excess() fluidui.Element {
	rows := []fluidui.Element{row(8,
		warned(fluidui.ToneWarning),
		body("Some of what you have is over your plan").Weight(600).Tone(fluidui.ToneWarning).Grow(1).MinWidth(fluidui.Px(0)),
	).Fluid()}

	for _, e := range o.all.Plan.Over {
		why := "There are more of these than the plan allows."
		if e.Reason == desktop.ExcessSize {
			why = "It is bigger than the plan allows."
		}

		rows = append(rows, column(1,
			body(joined(firstOf(excessKinds[e.Kind], e.Kind)+" "+e.Name)).FontSize(13).Weight(500).Fluid(),
			quiet(why+" "+excessText(e)).Fluid(),
		))
	}

	return column(8, rows...)
}

// parts are what they are likely to have come for, then the latest of what
// the session may see.
func (o overview) parts() []fluidui.Element {
	parts := []fluidui.Element{o.quickly()}

	if p := o.all.Pages; p != nil || o.all.Lacks(desktop.PartPages) {
		parts = append(parts, o.pages(p))
	}

	if b := o.all.Bookmarks; b != nil || o.all.Lacks(desktop.PartBookmarks) {
		parts = append(parts, o.bookmarks(b))
	}

	if c := o.all.Comments; c != nil || o.all.Lacks(desktop.PartComments) {
		parts = append(parts, o.comments(c))
	}

	if m := o.all.Messages; m != nil || o.all.Lacks(desktop.PartMessages) {
		parts = append(parts, o.messages(m))
	}

	return slices.DeleteFunc(parts, func(part fluidui.Element) bool { return part.Widget == nil })
}

// part is a part under the numbers: what it is of, and where all of it is,
// as far as the session may list it.
func (o overview) part(title string, icon lucide.Icon, all view, parts ...fluidui.Element) fluidui.Element {
	head := []fluidui.Element{glyph(icon, 18), heading(title).Truncate().Grow(1).MinWidth(fluidui.Px(0))}
	if len(all.page) > 0 && o.may.allows(all) {
		head = append(head, fluidui.Button("See all").Variant(fluidui.Ghost).Height(fluidui.Px(28)).NoShrink().
			AccessibleName("See all: "+title).OnClick(func() { o.s.open(all) }))
	}

	return card("", append([]fluidui.Element{row(8, head...).Fluid().MinHeight(fluidui.Px(28))}, parts...)...).
		Basis(fluidui.Px(partWidth)).Grow(1)
}

// quickly is what they are likely to have come for: nothing when there is
// nothing of it they may do here.
func (o overview) quickly() fluidui.Element {
	s, may, forms := o.s, o.may.abilities, o.s.overviews.Forms(o.may.may)
	surf := func(address string) func() {
		return when(len(address) > 0, func() { s.browse(address) })
	}

	var buttons []fluidui.Element

	for _, a := range offered(
		action{title: "Write a page", icon: lucide.FilePlus, do: surf(forms.NewPage)},
		action{title: "Upload a file", icon: lucide.Upload, do: when(may.Files.Upload && may.Files.Any(), func() { s.open(view{page: pageFiles}) })},
		action{title: "Create a VM", icon: lucide.Server, do: when(may.CreateVM, func() { s.open(view{page: pageCreateVM}) })},
		action{title: "Deploy a stack", icon: lucide.Boxes, do: when(may.DeployStack, func() { s.open(view{page: pageDeployStack}) })},
		action{title: "Edit your profile", icon: lucide.UserPen, do: surf(forms.Profile)},
		action{title: "Change your password", icon: lucide.KeyRound, do: surf(forms.Password)},
	) {
		buttons = append(buttons, button(a.title, a.icon, fluidui.Outline, a.do))
	}

	if len(buttons) == 0 {
		return fluidui.Element{}
	}

	return o.part("Quick actions", lucide.Zap, view{}, fluidui.FlexRow(buttons...).Wrap().Gap(8).Fluid())
}

// latest is one of the latest of something.
type latest struct {
	title string

	// whole shows all of its title, on as many lines as it takes, bold makes
	// it stand out, and gone says it is there no more.
	whole bool
	bold  bool
	gone  bool

	under []fluidui.Element
	mark  fluidui.Element

	// url is the page of the website it is opened on, if it is anywhere.
	url string
}

// listed are the latest of something, each leading to its page.
func (o overview) listed(all []latest) fluidui.Element {
	rows := make([]fluidui.Element, len(all))

	for i, one := range all {
		weight := 500
		if one.bold {
			weight = 700
		}

		title := asWritten(body(one.title)).Weight(weight).Fluid()
		if one.whole {
			title = title.TextAlign(fluidui.TextAlignStart)
		} else {
			title = title.Truncate()
		}

		if one.gone {
			title = title.Muted()
		}

		said := []fluidui.Element{title}
		if len(one.under) > 0 {
			said = append(said, fluidui.FlexRow(one.under...).Wrap().GapXY(4, 6).Align(fluidui.AlignCenter).Fluid())
		}

		cells := []fluidui.Element{fluidui.FlexColumn(said...).Gap(4).Grow(1).MinWidth(fluidui.Px(0))}
		if one.mark.Widget != nil {
			cells = append(cells, one.mark)
		}

		rows[i] = pressable(row(10, cells...).Fluid().Padding(6, 8).Radius(8), "Open "+one.title, 8, when(len(one.url) > 0, func() { o.s.browse(one.url) }))
	}

	return fluidui.FlexColumn(rows...).Gap(2).Margin(0, -8)
}

// none says there is none of something yet.
func none(title, more string, actions ...fluidui.Element) fluidui.Element {
	said := []fluidui.Element{body(title).Weight(500)}
	if len(more) > 0 {
		said = append(said, quiet(more).TextAlign(fluidui.TextAlignCenter))
	}

	return column(6, append(said, actions...)...).Align(fluidui.AlignCenter).Padding(14, 0)
}

// pages are the pages they wrote last.
func (o overview) pages(p *desktop.PagesOverview) fluidui.Element {
	const title = "Your latest pages"

	all := view{page: pageResource, name: "page", audience: audienceMine}

	if p == nil {
		return o.part(title, lucide.NotebookText, all, quiet(unreadPart))
	}

	if len(p.Recent) == 0 {
		var write []fluidui.Element
		if address := o.s.overviews.Forms(o.may.may).NewPage; len(address) > 0 {
			write = append(write, button("Write one", lucide.FilePlus, fluidui.Outline, func() { o.s.browse(address) }))
		}

		return o.part(title, lucide.NotebookText, all, none("No pages yet", "The pages you write show up here.", write...))
	}

	tones := map[string]fluidui.Tone{desktop.PagePublished: fluidui.ToneSuccess, desktop.PageScheduled: fluidui.ToneInfo, desktop.PageDraft: fluidui.ToneMuted}
	rows := []latest{}

	for _, page := range p.Recent {
		shown, written := page.Shown()
		if !written {
			continue
		}

		one := latest{title: firstOf(oneLine(shown.Title), "Untitled"), url: page.URL}
		for _, version := range page.Versions {
			one.under = append(one.under, tag(version.Language, fluidui.ToneMuted))
		}

		stands := page.Stands(time.Now())
		one.mark = tag(stands, tones[stands])
		rows = append(rows, one)
	}

	return o.part(title, lucide.NotebookText, all, o.listed(rows))
}

// bookmarks are what they bookmarked last.
func (o overview) bookmarks(b *desktop.BookmarksOverview) fluidui.Element {
	const title = "Your latest bookmarks"

	all := view{page: pageResource, name: "bookmark"}

	switch {
	case b == nil:
		return o.part(title, lucide.Bookmark, all, quiet(unreadPart))
	case len(b.Recent) == 0:
		return o.part(title, lucide.Bookmark, all, none("No bookmarks yet", "The pages you bookmark show up here."))
	}

	rows := make([]latest, len(b.Recent))
	for i, bookmark := range b.Recent {
		rows[i] = latest{title: firstOf(oneLine(bookmark.Title), "Untitled"), mark: quiet(ago(bookmark.CreatedAt)).NoShrink(), gone: len(bookmark.Path) == 0, url: bookmark.URL}
	}

	return o.part(title, lucide.Bookmark, all, o.listed(rows))
}

// comments are the comments left on the site last.
func (o overview) comments(c *desktop.CommentsOverview) fluidui.Element {
	const title = "Latest comments"

	all := view{page: pageResource, name: "comment", audience: audienceEveryone}

	switch {
	case c == nil:
		return o.part(title, lucide.MessageSquare, all, quiet(unreadPart))
	case len(c.Recent) == 0:
		return o.part(title, lucide.MessageSquare, all, none("No comments yet", ""))
	}

	rows := make([]latest, len(c.Recent))
	for i, comment := range c.Recent {
		author := "A deleted account"
		if comment.Author != nil {
			author = firstOf(comment.Author.Name, comment.Author.Username, author)
		}

		approval := tag("Pending", fluidui.ToneWarning)
		if comment.Approved() {
			approval = tag("Approved", fluidui.ToneSuccess)
		}

		rows[i] = latest{title: shortened(oneLine(comment.Body), bodyLength), whole: true, under: []fluidui.Element{quiet(author), approval, quiet(ago(comment.CreatedAt))}, url: comment.URL}
	}

	return o.part(title, lucide.MessageSquare, all, o.listed(rows))
}

// messages are the messages sent through the contact form last, those
// nobody has read marked.
func (o overview) messages(m *desktop.MessagesOverview) fluidui.Element {
	const title = "Latest contact messages"

	all := view{page: pageResource, name: "contact", audience: audienceEveryone}

	switch {
	case m == nil:
		return o.part(title, lucide.Mail, all, quiet(unreadPart))
	case len(m.Recent) == 0:
		return o.part(title, lucide.Mail, all, none("No messages yet", ""))
	}

	rows := make([]latest, len(m.Recent))
	for i, message := range m.Recent {
		one := latest{title: firstOf(oneLine(message.Subject), "(no subject)"), bold: message.Unread(), url: message.URL}

		if from := firstOf(message.Email, message.Phone); len(from) > 0 {
			one.under = append(one.under, quiet(from))
		}

		one.under = append(one.under, quiet(ago(message.CreatedAt)))

		if message.Unread() {
			one.mark = tag("Unread", fluidui.ToneDestructive)
		}

		rows[i] = one
	}

	return o.part(title, lucide.Mail, all, o.listed(rows))
}

// oneLine is text on one line.
func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// shortened is as much of text as length letters, saying when there is more.
func shortened(text string, length int) string {
	letters := []rune(text)
	if len(letters) <= length {
		return text
	}

	return strings.TrimSpace(string(letters[:length])) + "…"
}
