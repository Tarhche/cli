package app

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	testify "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/fluidui"

	accesspkg "github.com/Tarhche/cli/internal/access"
	"github.com/Tarhche/cli/internal/api"
	"github.com/Tarhche/cli/internal/app/mock"
	"github.com/Tarhche/cli/internal/auth"
	"github.com/Tarhche/cli/internal/command"
	"github.com/Tarhche/cli/internal/command/commandtest"
	"github.com/Tarhche/cli/internal/desktop"
	desktopmock "github.com/Tarhche/cli/internal/desktop/mock"
	"github.com/Tarhche/cli/internal/resource"
	"github.com/Tarhche/cli/internal/workload/workloadtest"
)

const (
	// soon is how long at most a window takes to show what it is waited
	// for.
	soon = 20 * time.Second

	// pace is how often it is looked at meanwhile.
	pace = 2 * time.Millisecond
)

// me is the uuid of who is signed in, whose what the estate's fixtures answer
// is.
const me = "owner-1"

// The sizes windows are opened in: a computer's, and a phone's.
var (
	desktopSize = fluidui.Rect{W: 1200, H: 800}
	phoneSize   = fluidui.Rect{W: 390, H: 780}

	// tallSize shows all of a form at once.
	tallSize = fluidui.Rect{W: 1200, H: 2400}
)

// granted are what somebody who may do everything to what is their own is
// allowed.
var granted = []string{
	"self.workload.vms.index", "self.workload.vms.show", "self.workload.vms.manage", "self.workload.vms.update", "self.workload.vms.delete", "self.workload.vms.logs",
	"self.workload.vms.attach", "self.workload.vms.exec", "self.workload.vms.forward", "workload.vms.create",
	"self.workload.containers.index", "self.workload.containers.show", "self.workload.containers.manage", "self.workload.containers.delete", "self.workload.containers.logs", "workload.containers.create",
	"self.workload.stacks.index", "self.workload.stacks.show", "self.workload.stacks.manage", "self.workload.stacks.delete", "workload.stacks.create",
	"self.workload.snapshots.index", "self.workload.snapshots.show", "self.workload.snapshots.create", "self.workload.snapshots.update", "self.workload.snapshots.restore", "self.workload.snapshots.delete",
	"self.files.index", "self.files.delete", "files.create", "files.index", "files.delete",
	"self.pages.index", "self.pages.delete", "pages.index", "pages.delete", "pages.create",
}

// allowing is what a session may see and do whose roles allow permissions on
// everything.
func allowing(permissions ...string) access {
	may := accesspkg.Access{Subject: me, Statements: statementsOf(permissions...)}

	return access{may: may, abilities: desktop.NewAbilities(may)}
}

// statementsOf are what roles say that allow permissions on everything.
func statementsOf(permissions ...string) []accesspkg.Statement {
	statements := make([]accesspkg.Statement, len(permissions))
	for i, permission := range permissions {
		statements[i] = accesspkg.Statement{Effect: "allow", Action: permission, Resources: []string{"*"}}
	}

	return statements
}

// profile is who is signed in.
var profile = workloadtest.Object{"uuid": me, "name": "Ada Example", "username": "ada", "email": "ada@example.com"}

// viewer is the app in a window nobody sees, which a test looks at and uses
// as somebody would.
type viewer struct {
	*app

	t    *testing.T
	size fluidui.Rect

	// api is the estate, token what the session's requests are signed with,
	// and device the computer.
	api    *workloadtest.API
	token  *token
	device *mock.Host

	// authenticator signs in and out, and the rest reach into workloads and
	// for newer releases.
	authenticator *desktopmock.Authenticator
	terminals     *desktopmock.TerminalOpener
	forwarder     *desktopmock.Forwarder
	copier        *desktopmock.Copier
	upgrader      *desktopmock.Upgrader

	// lock guards mistakes, what the window could not show.
	lock     sync.Mutex
	mistakes []string
}

// mistaken keeps what the window could not show, which fails the test.
func (w *viewer) mistaken(failure *fluidui.ActionError) bool {
	w.lock.Lock()
	defer w.lock.Unlock()

	w.mistakes = append(w.mistakes, failure.Error())

	return true
}

// unmistaken fails the test for what the window could not show.
func (w *viewer) unmistaken() {
	w.lock.Lock()
	defer w.lock.Unlock()

	assert.Empty(w.t, w.mistakes, "the window could not show something")
}

// token is the access token of a session, which a test renews as the estate
// does.
type token struct {
	lock sync.Mutex
	says string
}

var _ api.TokenSource = &token{}

func (k *token) Token(context.Context) (string, error) {
	k.lock.Lock()
	defer k.lock.Unlock()

	return k.says, nil
}

func (k *token) Renew(ctx context.Context, _ string) (string, error) {
	return k.Token(ctx)
}

// grants renews the session's token, which says its roles allow permissions
// from then on.
func (w *viewer) grants(permissions ...string) {
	w.t.Helper()

	said := tokenGranting(w.t, permissions...)

	w.token.lock.Lock()
	defer w.token.lock.Unlock()

	w.token.says = said
}

// estate is what a window is opened on.
type estate struct {
	api  *workloadtest.API
	size fluidui.Rect

	// permissions are what the session's roles allow, and signedOut says
	// there is none.
	permissions []string
	signedOut   bool

	// statements are what the roles say themselves: what allows the
	// permissions on everything, when nothing else is said.
	statements []accesspkg.Statement

	// web is its website, when it says one.
	web string

	// handheld says it is opened on a phone: nothing can be dragged out of the
	// window.
	handheld bool

	// version is the release the app is, a build of one's own when there is
	// none, and upgrader what it finds a newer one with.
	version  string
	upgrader *desktopmock.Upgrader
}

// open opens the app on an estate.
func open(t *testing.T, e estate) *viewer {
	t.Helper()

	w := closed(t, e)
	ui := fluidui.NewUI()
	ui.MeasureWidget = measured
	ui.OnActionError = w.mistaken

	t.Cleanup(w.unmistaken)
	require.NoError(t, ui.AddTree(w.content()))
	w.start(ui)

	return w
}

// closed is the app on an estate, whose window was not opened: nothing reads
// anything by itself.
func closed(t *testing.T, e estate) *viewer {
	t.Helper()

	if e.api == nil {
		e.api = workloadtest.New()
	}

	if e.size.W == 0 {
		e.size = desktopSize
	}

	if e.upgrader == nil {
		e.upgrader = &desktopmock.Upgrader{}
	}

	e.upgrader.On("Current").Return(cmp.Or(e.version, "dev")).Maybe()
	if e.statements == nil {
		e.statements = statementsOf(e.permissions...)
	}

	e.api.On(http.MethodGet, accesspkg.ProbePath, http.StatusOK, profile)
	e.api.On(http.MethodGet, accesspkg.StatementsPath, http.StatusOK, workloadtest.Object{"items": []any{}, "statements": e.statements})

	w := &viewer{
		t: t, size: e.size, api: e.api, token: &token{}, device: &mock.Host{},
		authenticator: &desktopmock.Authenticator{}, terminals: &desktopmock.TerminalOpener{}, forwarder: &desktopmock.Forwarder{},
		copier: &desktopmock.Copier{}, upgrader: e.upgrader,
	}

	w.device.On("CanDragOut").Return(!e.handheld).Maybe()
	w.device.On("Handheld").Return(e.handheld).Maybe()

	if e.signedOut {
		w.authenticator.On("Status", testify.Anything, testify.Anything).Return(auth.Status{}, auth.ErrNotLoggedIn).Maybe()
	} else {
		w.authenticator.On("Status", testify.Anything, testify.Anything).Return(auth.Status{LoggedIn: true, Method: "password", Subject: me}, nil).Maybe()
	}

	h := commandtest.New(t, e.api)

	if len(e.web) > 0 {
		at, err := h.Config.Context("test")
		require.NoError(t, err)

		at.Web = e.web
		require.NoError(t, h.Config.SetContext(at))
	}

	w.grants(e.permissions...)

	space := desktop.NewWorkspace("test", func(name string) *command.Cli {
		cli := command.NewCli(h.In, h.Out, h.Err, command.WithConfig(h.Config), command.WithTokens(w.token))
		cli.Globals.Context = name

		return cli
	})

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	w.app = newApp(ctx, services{
		sessions:  desktop.NewSession(space, w.authenticator),
		overviews: desktop.NewOverviews(space),
		resources: desktop.NewResources(space, resource.All),
		workloads: desktop.NewWorkloads(space),
		terminals: desktop.NewTerminals(space, w.terminals),
		forwards:  desktop.NewForwards(ctx, space, w.forwarder, func(stopped desktop.ForwardStopped) { w.forwardStopped(stopped) }),
		files:     desktop.NewFiles(space, w.copier),
		library:   desktop.NewLibrary(space),
		updates:   desktop.NewUpdates(w.upgrader, nil, func() {}),
	}, w.device)

	return w
}

// measured is how large a widget is where no font is loaded: every letter is
// half as wide as it is tall, and what is pressed has room around it.
func measured(w *fluidui.Widget) (width, height float64) {
	size := cmp.Or(w.Size, 14)
	width, height = float64(len([]rune(w.Text)))*size/2, size*1.5

	if w.Kind != fluidui.TextKind {
		width, height = width+32, max(height, 32)
	}

	return width, height
}

// tokenGranting is an access token, signed by nobody, whose roles allow
// permissions.
func tokenGranting(t *testing.T, permissions ...string) string {
	t.Helper()

	claims, err := json.Marshal(map[string]any{"sub": me, "permissions": permissions})
	require.NoError(t, err)

	return "e30." + base64.RawURLEncoding.EncodeToString(claims) + ".unsigned"
}

// turn is one frame of the window.
func (w *viewer) turn() {
	w.t.Helper()

	w.ui.Flush()
	require.NoError(w.t, w.ui.Layout(w.size))
	w.ui.Update(pace)
}

// until waits for the window to come to something.
func (w *viewer) until(what string, is func() bool) {
	w.t.Helper()

	for deadline := time.Now().Add(soon); ; time.Sleep(pace) {
		w.turn()

		if is() {
			return
		}

		if time.Now().After(deadline) {
			require.FailNow(w.t, "it never came to it", "%s; the window says:\n%s\nasked: %s", what, strings.Join(w.says(), "\n"), strings.Join(w.api.Routes(), "\n"))
		}
	}
}

// sight is something the window shows: what it says, or is called, as a
// screen reader reads it.
type sight struct {
	says     string
	more     string
	role     fluidui.AccessibilityRole
	bounds   fluidui.Rect
	disabled bool
	on       bool
}

// shown are what the window shows, in the order it is drawn.
func (w *viewer) shown() []sight {
	w.t.Helper()

	var seen []sight

	for _, node := range w.ui.AccessibilityTree() {
		if len(node.Name) == 0 || node.Offscreen || node.VisibleBounds.W <= 0 || node.VisibleBounds.H <= 0 {
			continue
		}

		seen = append(seen, sight{
			says: node.Name, more: node.Description, role: node.Role, bounds: node.Bounds, disabled: node.Disabled,
			on: node.Selected == fluidui.AccessibilityTrue || node.Checked == fluidui.AccessibilityTrue,
		})
	}

	return seen
}

// says are the words the window shows, what it says more of each, and what
// it told.
func (w *viewer) says() []string {
	w.t.Helper()

	var said []string

	for _, one := range w.shown() {
		said = append(said, one.says)
		if len(one.more) > 0 {
			said = append(said, one.more)
		}
	}

	for _, told := range w.ui.AccessibilityAnnouncements(0) {
		said = append(said, told.Text)
	}

	return said
}

// mentions reports whether anything the window shows says text among other
// words.
func (w *viewer) mentions(text string) bool {
	w.t.Helper()

	return slices.ContainsFunc(w.says(), func(said string) bool { return strings.Contains(said, text) })
}

// reads waits for the window to say something among other words.
func (w *viewer) reads(text string) {
	w.t.Helper()

	w.until("reading "+text, func() bool { return w.mentions(text) })
}

// see waits for the window to say something.
func (w *viewer) see(text string) {
	w.t.Helper()

	w.until("seeing "+text, func() bool { return slices.Contains(w.says(), text) })
}

// gone waits for the window to say something no more.
func (w *viewer) gone(text string) {
	w.t.Helper()

	w.until("no longer seeing "+text, func() bool { return !slices.Contains(w.says(), text) })
}

// find waits for the last thing shown that says name, and is of role when
// one is given.
func (w *viewer) find(name string, role ...fluidui.AccessibilityRole) sight {
	w.t.Helper()

	var found sight

	// What is still being laid out is somewhere else a moment later.
	w.until("finding "+name, func() bool {
		was := found
		found = sight{}

		for _, one := range w.shown() {
			if one.says == name && (len(role) == 0 || one.role == role[0]) {
				found = one
			}
		}

		return len(found.says) > 0 && found == was
	})

	return found
}

// middle is the middle of something shown.
func (s sight) middle() (x, y float64) {
	return s.bounds.X + s.bounds.W/2, s.bounds.Y + s.bounds.H/2
}

// press presses the last thing shown that is called name.
func (w *viewer) press(name string, role ...fluidui.AccessibilityRole) {
	w.t.Helper()

	x, y := w.find(name, role...).middle()
	w.ui.PointerMove(x, y)
	w.ui.PointerDown(x, y)
	w.ui.PointerUp(x, y)
	w.turn()
}

// quietly is a test that is only asked whether it would fail.
type quietly struct{}

func (quietly) Logf(string, ...any)   {}
func (quietly) Errorf(string, ...any) {}
func (quietly) FailNow()              {}

// did waits for the computer to be asked everything the test expects.
func (w *viewer) did() {
	w.t.Helper()

	w.until("asking the computer", func() bool { return w.device.AssertExpectations(quietly{}) })
}

// drag holds the last thing shown that is called name and moves by x and y.
func (w *viewer) drag(name string, x, y float64) {
	w.t.Helper()

	fromX, fromY := w.find(name).middle()
	w.ui.PointerMove(fromX, fromY)
	w.ui.PointerDown(fromX, fromY)

	for step := range 5 {
		part := float64(step+1) / 5
		w.ui.PointerMove(fromX+x*part, fromY+y*part)
	}

	w.turn()
}

// write writes text in the field called name, in place of what it says.
func (w *viewer) write(name, text string) {
	w.t.Helper()

	x, y := w.find(name).middle()
	w.ui.PointerDown(x, y)
	w.ui.PointerUp(x, y)
	require.NoError(w.t, w.ui.KeyDownWithModifiers(fluidui.KeyA, fluidui.Modifiers{Control: true}))
	w.ui.TextInput(text)
	w.turn()
}

// choose opens the menu called name and presses what it offers. What a menu
// offers may still be on its way: it is opened until it is there.
func (w *viewer) choose(name, offered string) {
	w.t.Helper()

	w.until(name+" offering "+offered, func() bool {
		items := 0

		for _, one := range w.shown() {
			if one.role != fluidui.AccessibilityMenuItem {
				continue
			}

			if items++; one.says == offered {
				return true
			}
		}

		if items == 0 {
			w.press(name)
		}

		return false
	})
	w.press(offered, fluidui.AccessibilityMenuItem)
}

// offers are what the menu called name offers.
func (w *viewer) offers(name string) []string {
	w.t.Helper()

	w.press(name)

	var offered []string

	w.until("the menu "+name, func() bool {
		offered = nil

		for _, one := range w.shown() {
			if one.role == fluidui.AccessibilityMenuItem {
				offered = append(offered, one.says)
			}
		}

		return len(offered) > 0
	})

	return offered
}

// sent waits for the estate to be asked something, and is what it was asked
// with.
func (w *viewer) sent(method, path string) workloadtest.Request {
	w.t.Helper()

	var request workloadtest.Request

	w.until("asking "+method+" "+path, func() bool {
		var asked bool
		request, asked = w.api.Sent(method, path)

		return asked
	})

	return request
}
