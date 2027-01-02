package desktop

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Tarhche/cli/internal/upgrade"
)

var (
	// ErrUpgrading is what upgrading fails with while another upgrade is
	// under way.
	ErrUpgrading = errors.New("tarhche is being upgraded already")

	// ErrNothingInstalled is what restarting fails with before an upgrade
	// installed a version to restart into.
	ErrNothingInstalled = errors.New("no newer version of tarhche was installed to restart into")
)

// released is the version of a release.
var released = regexp.MustCompile(`^\d+\.\d+\.\d+`)

// Upgrader is what the app looks for newer releases of tarhche with, and
// installs one with in place of itself: an *upgrade.Upgrader.
type Upgrader interface {
	// Current is the version running: a release's, or dev for a build of
	// one's own.
	Current() string

	// Check reads the latest release and whether it is newer than the
	// version running.
	Check(ctx context.Context) (upgrade.Check, error)

	// Release reads the release of version.
	Release(ctx context.Context, version string) (upgrade.Release, error)

	// Target is what installing a release replaces: the running binary, or
	// the macOS app bundle it runs from, and nothing where the system installs
	// it; upgrade.ErrUnsupported in a build that cannot upgrade itself.
	Target() (string, error)

	// Install puts what release holds for this platform in place of Target,
	// or hands it to the system, telling progress how much of its download
	// arrived.
	Install(ctx context.Context, release upgrade.Release, progress upgrade.Progress) (upgrade.Installation, error)
}

// Release is a release of tarhche, as the app shows it.
type Release struct {
	// Version is the version it released, without the tag's v: 0.2.0.
	Version string

	// Name is what it is titled.
	Name string

	// Notes are what it says of itself, in Markdown.
	Notes string

	// URL is its page on GitHub.
	URL string

	PublishedAt time.Time
}

// Update is what looking for a newer release of tarhche found.
type Update struct {
	// Current is the version running: a release's, or dev for a build of
	// one's own.
	Current string

	// Available reports whether Latest is newer than Current.
	Available bool

	// Latest is the newest release.
	Latest Release

	// Target is what upgrading replaces: the binary running, or the macOS
	// app bundle it runs from. There is none where the system installs the
	// release, and asks first.
	Target string

	// Unsupported says why this build cannot upgrade itself, when it
	// cannot: then there is no Target.
	Unsupported string
}

// Upgraded is what an upgrade installed.
type Upgraded struct {
	Version string

	// Path is what it replaced: the binary, or the macOS app bundle.
	Path string

	// Handed reports whether the system was asked to install it instead, which
	// it does once the person who uses it agrees, and ends the app for it.
	Handed bool
}

// Starter starts the program name with args apart from the app, which may
// quit while it runs on, and does not wait for it.
type Starter func(name string, args ...string) error

// UpdateProgress is how much of the download of a release an upgrade
// installs has arrived.
type UpdateProgress struct {
	// Done is how many bytes of it arrived, of Total, which is 0 while how
	// many there are is not known.
	Done  int64
	Total int64
}

// Updates is how the app looks for a newer release of tarhche, upgrades
// itself to it, and then restarts into the version it installed.
type Updates struct {
	upgrader Upgrader
	flags    func() []string
	quit     func()

	start Starter
	goos  string

	lock      sync.Mutex
	upgrading bool
	latest    *upgrade.Release
	installed *upgrade.Installation
}

// NewUpdates is the update service over upgrader, which restarts the app
// into what it installed by starting that, with what flags answers then, and
// quitting with quit.
func NewUpdates(upgrader Upgrader, flags func() []string, quit func()) *Updates {
	return &Updates{upgrader: upgrader, flags: flags, quit: quit, start: startDetached, goos: runtime.GOOS}
}

// Version is the version of tarhche running.
func (u *Updates) Version() string {
	return u.upgrader.Current()
}

// Released reports whether the version running is a release, rather than a
// build of one's own, which no release is newer or older than.
func (u *Updates) Released() bool {
	return released.MatchString(u.Version())
}

// Check looks for a release newer than the version running, and says what
// upgrading to it replaces, or why this build cannot upgrade itself.
func (u *Updates) Check(ctx context.Context) (Update, error) {
	checked, err := u.upgrader.Check(ctx)
	if err != nil {
		return Update{}, err
	}

	update := Update{Current: checked.Current, Available: checked.Available, Latest: releaseOf(checked.Latest)}

	target, err := u.upgrader.Target()
	switch {
	case errors.Is(err, upgrade.ErrUnsupported):
		update.Unsupported = err.Error()
	case err != nil:
		return Update{}, err
	default:
		update.Target = target
	}

	u.lock.Lock()
	u.latest = &checked.Latest
	u.lock.Unlock()

	return update, nil
}

// Upgrade installs the release of version in place of the app, one upgrade
// at a time, telling progress how much of its download arrived: the release
// the last Check found, or the one published as version.
func (u *Updates) Upgrade(ctx context.Context, version string, progress func(UpdateProgress)) (Upgraded, error) {
	if !u.begin() {
		return Upgraded{}, ErrUpgrading
	}
	defer u.end()

	release, err := u.release(ctx, version)
	if err != nil {
		return Upgraded{}, err
	}

	installed, err := u.upgrader.Install(ctx, release, stepwise(progress))
	if err != nil {
		return Upgraded{}, u.explained(err)
	}

	if installed.Handed {
		return Upgraded{Version: installed.Version, Handed: true}, nil
	}

	u.lock.Lock()
	u.installed = &installed
	u.lock.Unlock()

	return Upgraded{Version: installed.Version, Path: installed.Path}, nil
}

// Restart starts the version an upgrade installed as a desktop app, on what
// this one is on, and quits this one once it started.
func (u *Updates) Restart() error {
	u.lock.Lock()
	installed := u.installed
	u.lock.Unlock()

	if installed == nil {
		return ErrNothingInstalled
	}

	name, args := restartCommand(u.goos, *installed, u.flags())
	if err := u.start(name, args...); err != nil {
		return fmt.Errorf("starting tarhche %s: %w", installed.Version, err)
	}

	go u.quit()

	return nil
}

// begin takes the upgrade in hand, unless another one is under way.
func (u *Updates) begin() bool {
	u.lock.Lock()
	defer u.lock.Unlock()

	if u.upgrading {
		return false
	}

	u.upgrading = true

	return true
}

// end lets another upgrade begin.
func (u *Updates) end() {
	u.lock.Lock()
	u.upgrading = false
	u.lock.Unlock()
}

// release is the release of version: the one the last Check found when it
// is that one, and else the one published as version.
func (u *Updates) release(ctx context.Context, version string) (upgrade.Release, error) {
	u.lock.Lock()
	latest := u.latest
	u.lock.Unlock()

	if latest != nil && sameVersion(latest.Version, version) {
		return *latest, nil
	}

	return u.upgrader.Release(ctx, version)
}

// stepwise tells progress how much of a download arrived: each time a whole
// percent more of it did, or, while how large it is is not known, each
// mebibyte more, and once all of it did.
func stepwise(progress func(UpdateProgress)) upgrade.Progress {
	told := int64(-1)

	return func(done, total int64) {
		step := done >> 20
		if total > 0 {
			step = done * 100 / total
		}

		if step == told && done != total {
			return
		}

		told = step
		progress(UpdateProgress{Done: done, Total: total})
	}
}

// explained is err, which names what could not be replaced, saying how to
// upgrade where the user may not write when that is why it failed: as an
// administrator, from a terminal.
func (u *Updates) explained(err error) error {
	if !errors.Is(err, upgrade.ErrPermission) {
		return err
	}

	if u.goos == "windows" {
		return fmt.Errorf("%w: only an administrator may, so run tarhche upgrade in a terminal opened as administrator", err)
	}

	return fmt.Errorf("%w: only an administrator may, so run sudo tarhche upgrade in a terminal", err)
}

// releaseOf is release as the app shows it.
func releaseOf(release upgrade.Release) Release {
	return Release{
		Version:     release.Version,
		Name:        release.Name,
		Notes:       release.Notes,
		URL:         release.URL,
		PublishedAt: release.PublishedAt,
	}
}

// sameVersion reports whether a and b name one version, a tag's v or not.
func sameVersion(a, b string) bool {
	return strings.TrimPrefix(a, "v") == strings.TrimPrefix(b, "v")
}

// restartCommand is what starts installed as a desktop app on goos, with
// flags: on macOS its app bundle, through open as any app is opened, and its
// binary with --desktop otherwise.
func restartCommand(goos string, installed upgrade.Installation, flags []string) (string, []string) {
	if goos == "darwin" && strings.HasSuffix(installed.Path, ".app") {
		return "open", append([]string{"-n", installed.Path, "--args", "--desktop"}, flags...)
	}

	return installed.Executable, append([]string{"--desktop"}, flags...)
}
