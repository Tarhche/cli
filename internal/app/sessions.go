package app

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"

	"github.com/Tarhche/cli/internal/desktop"
)

const (
	// sessionsPoll is how often the sessions are read again, so that their
	// activity is fresh.
	sessionsPoll = time.Minute

	// signOutOthers is the action that signs every other session out.
	signOutOthers = "rm-others"
)

// device is what a session was signed in with, as the API tells it.
type device struct {
	UserAgent      string `json:"user_agent"`
	Fingerprint    string `json:"fingerprint"`
	Browser        string `json:"browser"`
	BrowserVersion string `json:"browser_version"`
	OS             string `json:"os"`
	OSVersion      string `json:"os_version"`

	// Type is desktop, mobile, tablet or bot, when its user agent says.
	Type     string `json:"type"`
	Model    string `json:"model"`
	Language string `json:"language"`
	Timezone string `json:"timezone"`
	Screen   string `json:"screen"`
}

// signedIn is one of the sessions one is signed in with: each time one
// signed in, approved an application, or opened a shadow session to be seen
// as somebody else.
type signedIn struct {
	UUID string `json:"uuid"`

	// Current says it is the session the app is signed in with.
	Current bool   `json:"current"`
	Device  device `json:"device"`

	// Client is the application it was handed to.
	Client *struct {
		Name string `json:"name"`
	} `json:"client"`

	// Impersonated is who a shadow session is seen as.
	Impersonated *struct {
		UUID     string `json:"uuid"`
		Name     string `json:"name"`
		Username string `json:"username"`
	} `json:"impersonated_user"`

	// IP is where it was signed in from.
	IP           string    `json:"ip"`
	CreatedAt    time.Time `json:"created_at"`
	LastActivity struct {
		At time.Time `json:"at"`
		IP string    `json:"ip"`
	} `json:"last_activity"`
	ExpiresAt time.Time `json:"expires_at"`
}

// deviceTypes are what the kinds of device a user agent can say are called,
// and their icons.
var deviceTypes = map[string]struct {
	name string
	icon lucide.Icon
}{
	"desktop": {name: "Desktop", icon: lucide.Monitor},
	"mobile":  {name: "Phone", icon: lucide.Smartphone},
	"tablet":  {name: "Tablet", icon: lucide.Tablet},
	"bot":     {name: "Bot", icon: lucide.Bot},
}

// icon is the icon of what it is: an application's, a shadow one, or the
// kind of device it runs on.
func (s signedIn) icon() lucide.Icon {
	known, found := deviceTypes[s.Device.Type]

	switch {
	case s.Client != nil:
		return lucide.AppWindow
	case s.Impersonated != nil:
		return lucide.VenetianMask
	case found:
		return known.icon
	default:
		return lucide.MonitorSmartphone
	}
}

// name is what a session is called: the application it was handed to, or
// the browser it was signed in from, by its major version.
func (s signedIn) name() string {
	if s.Client != nil {
		return firstOf(s.Client.Name, "An application")
	}

	if len(s.Device.Browser) == 0 {
		return "Unknown device"
	}

	major, _, _ := strings.Cut(s.Device.BrowserVersion, ".")

	return trimmed(s.Device.Browser + " " + major)
}

// system is the system its device runs, with its version.
func (s signedIn) system() string {
	return trimmed(s.Device.OS + " " + s.Device.OSVersion)
}

// runsOn is the device it runs on: its model, its system, the kind it is.
func (s signedIn) runsOn() string {
	return joined(s.Device.Model, s.system(), deviceTypes[s.Device.Type].name)
}

// title names it so that it is told apart from another of the same browser.
func (s signedIn) title() string {
	if on := s.runsOn(); len(on) > 0 {
		return s.name() + " (" + on + ")"
	}

	return s.name()
}

// seenAs is who a shadow session is seen as, by the name they go by.
func (s signedIn) seenAs() string {
	if s.Impersonated == nil {
		return ""
	}

	return firstOf(s.Impersonated.Name, s.Impersonated.Username, s.Impersonated.UUID)
}

// activity is where it was used from last, and when.
func (s signedIn) activity() string {
	active := "Active now"
	if !s.Current {
		active = prefixed("Last active ", ago(s.LastActivity.At))
	}

	return joined(firstOf(s.LastActivity.IP, s.IP), active)
}

// details are everything known of it.
func (s signedIn) details() []fact {
	client := ""
	if s.Client != nil {
		client = s.Client.Name
	}

	return []fact{
		{name: "Application", value: client},
		{name: "Seen as", value: s.seenAs()},
		{name: "Browser", value: trimmed(s.Device.Browser + " " + s.Device.BrowserVersion)},
		{name: "Operating system", value: s.system()},
		{name: "Model", value: s.Device.Model},
		{name: "Device type", value: deviceTypes[s.Device.Type].name},
		{name: "Signed in", value: momentText(s.CreatedAt)},
		{name: "Signed in from", value: s.IP},
		{name: "Last activity", value: momentText(s.LastActivity.At)},
		{name: "Last activity from", value: firstOf(s.LastActivity.IP, s.IP)},
		{name: "Ends unless used before", value: momentText(s.ExpiresAt)},
		{name: "Language", value: s.Device.Language},
		{name: "Timezone", value: s.Device.Timezone},
		{name: "Screen", value: s.Device.Screen},
		{name: "Device fingerprint", value: s.Device.Fingerprint},
		{name: "User agent", value: s.Device.UserAgent},
	}
}

// signedInWith are the sessions one is signed in with.
func (a *app) signedInWith(ctx context.Context) ([]signedIn, error) {
	listing, err := a.resources.List(ctx, a.session.access.Get().may, resourceSession, false, desktop.ListQuery{Page: 1})
	if err != nil {
		return nil, err
	}

	all := make([]signedIn, len(listing.Rows))
	for i, row := range listing.Rows {
		if err := json.Unmarshal(row.Item, &all[i]); err != nil {
			return nil, err
		}
	}

	return all, nil
}

// signOut signs one of one's sessions out. One that is not there any more
// was signed out already, which is what was asked for.
func (a *app) signOut(uuid string) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		err := a.resources.Delete(ctx, resourceSession, false, []string{uuid})
		if err != nil && desktop.FailureOf(err).Status == http.StatusNotFound {
			return nil
		}

		return err
	}
}

// sessionsPage are one's sessions, as the web's profile lists them: this
// device first, then every other one, each opened to see what it was signed
// in with and where it was used from, and terminated from there; or every
// other one at once.
func sessionsPage(s scope) fluidui.Element {
	sessions := read(s, sessionsPoll, s.signedInWith)
	opened := fluidui.NewProperty(map[string]bool{})

	return fluidui.NewFlex(filling(),
		header("Sessions", "The devices and applications signed in to your account. Open one to see what it was signed in with and where it was used from, and terminate any you do not recognize."),
		sessions.shown(s, "Your sessions could not be read", func(s scope, all fluidui.Ref[[]signedIn]) fluidui.Element {
			// A question about one stays as they are read again.
			return fillingSlot(s, all, func(_ scope, all []signedIn) fluidui.Element {
				var here, others []fluidui.Element

				for _, one := range all {
					shown := sessionCard(s, one, opened, sessions.reload)
					if one.Current {
						here = append(here, shown)
					} else {
						others = append(others, shown)
					}
				}

				var parts []fluidui.Element
				if len(here) > 0 {
					parts = append(parts, heading("This device"))
					parts = append(parts, here...)
				}

				rest := []fluidui.Element{heading("Other sessions").Grow(1)}
				if len(others) > 0 {
					rest = append(rest, button("Terminate all others", lucide.LogOut, fluidui.Outline, func() { terminateOthers(s, len(others), sessions.reload) }).Tone(fluidui.ToneDestructive))
				}

				parts = append(parts, row(8, rest...).Fluid().NoShrink())

				if len(others) == 0 {
					others = append(others, quiet("Your account is not signed in anywhere else."))
				}

				return scrolling(append(parts, others...)...)
			})
		}),
	)
}

// sessionCard is a session, opened to see what it was signed in with and
// where it was used from.
func sessionCard(s scope, one signedIn, opened *fluidui.Property[map[string]bool], then func()) fluidui.Element {
	open := fluidui.Computed(opened, func(opened map[string]bool) bool { return opened[one.UUID] })
	label := fluidui.Computed(open, func(open bool) string {
		if open {
			return "Hide"
		}

		return "Details"
	})

	named := []fluidui.Element{body(one.name()).Weight(600).Truncate().MinWidth(fluidui.Px(0))}
	if one.Current {
		named = append(named, tag("This device", fluidui.ToneSuccess))
	}

	if as := one.seenAs(); len(as) > 0 {
		named = append(named, tag("Seen as "+as, fluidui.ToneWarning))
	}

	said := []fluidui.Element{row(8, named...).Fluid()}
	if on := one.runsOn(); len(on) > 0 {
		said = append(said, quiet(on).Truncate().Fluid())
	}

	said = append(said, quiet(one.activity()).Truncate().Fluid())

	more := []fluidui.Element{facts(one.details()...)}
	if !one.Current {
		more = append(more, foot(button("Terminate session", lucide.LogOut, fluidui.Destructive, func() {
			s.ask(question{
				title: "Terminate " + one.title() + "?", text: "Whatever is signed in with it is signed out at its next request.",
				yes: "Terminate session", severe: true, do: s.signOut(one.UUID),
				then: func() {
					s.told("The session was terminated")
					then()
				},
			})
		})))
	}

	return card("",
		row(12,
			fluidui.FlexRow(glyph(one.icon(), 20)).Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).
				Size(40, 40).NoShrink().Radius(20).Background(fluidui.Solid(fluidui.ColorMuted)),
			fluidui.FlexColumn(said...).Gap(2).Grow(1).MinWidth(fluidui.Px(0)),
			fluidui.Button("Details").Variant(fluidui.Ghost).BindText(label).OnClick(func() {
				opened.Update(func(was map[string]bool) map[string]bool {
					opened := maps.Clone(was)
					opened[one.UUID] = !was[one.UUID]

					return opened
				})
			}),
		).Fluid(),
		column(14, more...).BindVisible(open),
	)
}

// terminateOthers asks whether to sign every other session out, and does.
func terminateOthers(s scope, count int, then func()) {
	s.ask(question{
		title: "Terminate all other sessions?", text: "There " + are(count) + " " + counted(count, "other session") + ". Only this device stays signed in.",
		yes: "Terminate all others", severe: true,
		do: func(ctx context.Context) error {
			_, err := s.resources.Action(ctx, resourceSession, signOutOthers, false, nil)

			return err
		},
		then: func() {
			s.told("All other sessions were terminated")
			then()
		},
	})
}
