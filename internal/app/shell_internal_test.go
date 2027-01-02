package app

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	testify "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/fluidui"

	accesspkg "github.com/Tarhche/cli/internal/access"
	"github.com/Tarhche/cli/internal/auth"
	desktopmock "github.com/Tarhche/cli/internal/desktop/mock"
	"github.com/Tarhche/cli/internal/upgrade"
	"github.com/Tarhche/cli/internal/workload"
	"github.com/Tarhche/cli/internal/workload/workloadtest"
)

func TestShell(t *testing.T) {
	t.Parallel()

	shop := workloadtest.VM("v-1", "shop", true, "running")

	t.Run("a phone has its navigation over the page", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{size: phoneSize, permissions: granted, api: workloadtest.New().On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page(shop))})
		w.see("Navigation")
		assert.NotContains(t, w.says(), "VMs")
		w.press("Navigation")
		w.press("VMs")
		w.see("docker · 1 vCPU · 512 MiB · 4 GiB")
		w.gone("Close the navigation")
	})

	t.Run("a window made narrow keeps its page and gives up its columns", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, api: workloadtest.New().On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page(shop))})
		w.press("VMs")
		w.see("ghcr.io/tarhche/docker:29")
		w.size = phoneSize
		w.see("docker · 1 vCPU · 512 MiB · 4 GiB")
		assert.NotContains(t, w.says(), "ghcr.io/tarhche/docker:29")
		w.size = desktopSize
		w.see("ghcr.io/tarhche/docker:29")
	})

	t.Run("whoever may do nothing has the dashboard all the same", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: []string{}, api: workloadtest.New().On(http.MethodGet, overviewPath, http.StatusOK, workloadtest.Object{"profile": profile, "roles": []any{}})})
		w.see("Welcome back, Ada Example")
		w.see("Account: Ada Example")

		for _, unseen := range []string{"WORKLOADS", "CONTENT", "ADMINISTRATION"} {
			assert.NotContains(t, w.says(), unseen)
		}
	})

	t.Run("a page one may see no more says so, and leads back to the dashboard", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, statements: statementsOf("self.files.index"), api: workloadtest.New().
			On(http.MethodGet, accesspkg.StatementsPath, http.StatusOK, workloadtest.Object{"statements": statementsOf(granted...)}).
			On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page(shop))})
		w.press("VMs")
		w.see("shop")
		w.grants("self.files.index")
		w.session.refresh()
		w.see("Your roles do not let you see this")
		w.gone("Containers")
		w.press("Go to the dashboard")
		w.see("Welcome back, Ada Example")
	})

	t.Run("the account says who is signed in, how, where and to what version", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, version: "0.8.0", upgrader: finding("0.8.0", "0.8.0", "")})
		w.press("Account: Ada Example")
		w.see("@ada · ada@example.com")
		w.see("Signed in with a password to test")
		w.see("Version 0.8.0")
	})

	t.Run("signing out shows the login", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted})
		w.see("Containers")
		w.authenticator.On("Logout", testify.Anything, testify.Anything).Run(func(testify.Arguments) {
			w.authenticator.ExpectedCalls = w.authenticator.ExpectedCalls[1:]
			w.authenticator.On("Status", testify.Anything, testify.Anything).Return(auth.Status{}, auth.ErrNotLoggedIn)
		}).Return(nil).Once()
		w.choose("Account: Ada Example", "Sign out")
		w.see("Sign in with browser")
	})
}

func TestTableNeeds(t *testing.T) {
	t.Parallel()

	bare := table[int]{}
	full := table[int]{
		icon: nil, state: func(int) (string, string) { return "", "" }, actions: func(int) []action { return nil },
		fields: []field[int]{{width: 80}, {}, {share: 2}},
	}

	assert.InDelta(t, besidePage+titleLeast, bare.needs(), 0)
	assert.InDelta(t, besidePage+titleLeast+80+3*shareLeast+3*columnGap+stateWidth+menuWidth+2*columnGap, full.needs(), 0)
}

func TestContexts(t *testing.T) {
	t.Parallel()

	t.Run("one is created, used and removed", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{size: tallSize, permissions: granted})
		w.choose("Context: test", "Manage contexts…")
		w.write("Name", "lab")
		w.write("API", "https://lab.example")
		w.press("Create", fluidui.AccessibilityButton)
		w.see("https://lab.example")
		w.choose("What to do with lab", "Use")
		w.see("Context: lab")
		w.authenticator.On("Logout", testify.Anything, "lab").Return(nil).Once()
		w.choose("Context: lab", "Manage contexts…")
		w.choose("What to do with lab", "Remove")
		w.gone("https://lab.example")
	})

	t.Run("what is wrong with one is said beside it", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{size: tallSize, permissions: granted})
		w.choose("Context: test", "Manage contexts…")
		w.write("Name", "lab")
		w.write("API", "nowhere")
		w.press("Create", fluidui.AccessibilityButton)
		w.until("the refusal", func() bool { return w.mentions("API") && w.mentions("nowhere") || w.mentions("http") })
	})
}

func TestUpdates(t *testing.T) {
	t.Parallel()

	release := upgrade.Release{Version: "0.9.0", Notes: "More of it.", URL: "https://github.example/0.9.0", PublishedAt: time.Now().Add(-48 * time.Hour)}

	look := func(t *testing.T, check upgrade.Check, err error, target string, unsupported error) *viewer {
		t.Helper()

		upgrader := &desktopmock.Upgrader{}
		upgrader.On("Check", testify.Anything).Return(check, err)
		upgrader.On("Target").Return(target, unsupported)

		w := open(t, estate{permissions: granted, version: check.Current, upgrader: upgrader})
		w.choose("Account: Ada Example", "Check for updates…")

		return w
	}

	t.Run("a newer release is installed, and restarted into", func(t *testing.T) {
		t.Parallel()

		w := look(t, upgrade.Check{Current: "0.8.0", Latest: release, Available: true}, nil, "/usr/local/bin/tarhche", nil)
		w.see("Tarhche 0.9.0 is available. You have 0.8.0.")
		w.see("Upgrading replaces /usr/local/bin/tarhche.")
		w.upgrader.On("Release", testify.Anything, "0.9.0").Return(release, nil)
		w.upgrader.On("Install", testify.Anything, testify.Anything, testify.Anything).Return(upgrade.Installation{Version: "0.9.0"}, nil)
		w.press("Upgrade")
		w.see("Upgraded to 0.9.0")
		w.see("Restart now")
	})

	t.Run("a release handed to Android is installed by it", func(t *testing.T) {
		t.Parallel()

		w := look(t, upgrade.Check{Current: "0.8.0", Latest: release, Available: true}, nil, "", nil)
		w.see("Android asks you before it installs it.")
		w.upgrader.On("Install", testify.Anything, testify.Anything, testify.Anything).Return(upgrade.Installation{Version: "0.9.0", Handed: true}, nil)
		w.press("Upgrade")
		w.see("Tarhche 0.9.0 is downloaded.")
		w.press("Ask again")
		w.until("asking again", func() bool {
			return w.upgrader.AssertNumberOfCalls(&testing.T{}, "Install", 2)
		})
		w.see("Tarhche 0.9.0 is downloaded.")
		assert.NotContains(t, w.says(), "Restart now")
	})

	t.Run("a download can be called off", func(t *testing.T) {
		t.Parallel()

		w := look(t, upgrade.Check{Current: "0.8.0", Latest: release, Available: true}, nil, "/usr/local/bin/tarhche", nil)
		w.upgrader.On("Release", testify.Anything, "0.9.0").Return(release, nil)
		w.upgrader.On("Install", testify.Anything, testify.Anything, testify.Anything).Run(func(args testify.Arguments) {
			ctx, _ := args.Get(0).(context.Context)
			<-ctx.Done()
		}).Return(upgrade.Installation{}, context.Canceled)
		w.press("Upgrade")
		w.see("Downloading Tarhche 0.9.0…")
		w.press("Cancel")
		w.see("Upgrade")
	})

	t.Run("the latest is said to be", func(t *testing.T) {
		t.Parallel()

		look(t, upgrade.Check{Current: "0.9.0", Latest: release}, nil, "/usr/local/bin/tarhche", nil).see("Tarhche 0.9.0 is the latest version.")
	})

	t.Run("a build that cannot replace itself offers nothing", func(t *testing.T) {
		t.Parallel()

		w := look(t, upgrade.Check{Current: "dev", Latest: release, Available: true}, nil, "", upgrade.ErrUnsupported)
		w.see("This build cannot upgrade itself")
		assert.NotContains(t, w.says(), "Upgrade")
	})

	t.Run("why none could be looked for is said", func(t *testing.T) {
		t.Parallel()

		look(t, upgrade.Check{}, errors.New("GitHub is unreachable"), "", nil).reads("GitHub is unreachable")
	})
}

// finding is what finds the release latest newer than current, which
// upgrading replaces target by.
func finding(current, latest, target string) *desktopmock.Upgrader {
	upgrader := &desktopmock.Upgrader{}
	upgrader.On("Check", testify.Anything).Return(upgrade.Check{Current: current, Available: current != latest, Latest: upgrade.Release{Version: latest, Notes: "More of it."}}, nil)
	upgrader.On("Target").Return(target, nil)

	return upgrader
}

func TestReleases(t *testing.T) {
	t.Parallel()

	t.Run("a newer one is told of, and offered until it is installed", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, version: "0.8.0", upgrader: finding("0.8.0", "0.9.0", "/usr/local/bin/tarhche")})
		w.reads("Tarhche 0.9.0 is available")
		w.press("Update to 0.9.0")
		w.see("Tarhche 0.9.0 is available. You have 0.8.0.")

		w.upgrader.On("Install", testify.Anything, testify.Anything, testify.Anything).Return(upgrade.Installation{Version: "0.9.0", Path: "/usr/local/bin/tarhche"}, nil)
		w.press("Upgrade")
		w.see("Upgraded to 0.9.0")
		w.gone("Update to 0.9.0")
	})

	t.Run("one is told of once", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, version: "0.8.0", upgrader: finding("0.8.0", "0.9.0", "/usr/local/bin/tarhche")})
		w.see("Update to 0.9.0")
		w.reads("Tarhche 0.9.0 is available")

		told := len(w.ui.AccessibilityAnnouncements(0))

		w.releases.look(t.Context())
		w.turn()
		assert.Len(t, w.ui.AccessibilityAnnouncements(0), told)
	})

	t.Run("what is told is over the page", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, size: phoneSize, api: workloadtest.New().On(http.MethodGet, overviewPath, http.StatusOK, overviewed()), version: "0.8.0", upgrader: finding("0.8.0", "0.9.0", "/usr/local/bin/tarhche")})
		w.see("Your subscription")
		w.press("Show")
		w.see("Tarhche 0.9.0 is available. You have 0.8.0.")
	})

	t.Run("the latest is told nothing", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, version: "0.9.0", upgrader: finding("0.9.0", "0.9.0", "/usr/local/bin/tarhche")})
		w.releases.look(t.Context())
		w.see("Containers")
		assert.False(t, w.mentions("0.9.0"))
	})

	t.Run("that none could be looked for is not said, as nobody asked", func(t *testing.T) {
		t.Parallel()

		upgrader := &desktopmock.Upgrader{}
		upgrader.On("Check", testify.Anything).Return(upgrade.Check{}, errors.New("GitHub is unreachable"))

		w := open(t, estate{permissions: granted, version: "0.8.0", upgrader: upgrader})
		w.releases.look(t.Context())
		w.see("Containers")
		assert.False(t, w.mentions("GitHub"))
	})

	t.Run("a build of one's own looks for none", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, upgrader: finding("dev", "0.9.0", "/usr/local/bin/tarhche")})
		w.releases.follow(t.Context())
		w.upgrader.AssertNotCalled(t, "Check", testify.Anything)
	})
}

func TestContainerKnown(t *testing.T) {
	t.Parallel()

	known := containerKnown(workload.ContainerManifest{Spec: workload.ContainerSpec{CPUs: 0.5, Memory: 64 << 20, Privileged: true, Mounts: []workload.Mount{{Type: "volume", Source: "data", Target: "/data", ReadOnly: true}}}})

	said := map[string]string{}
	for _, f := range known {
		said[f.name] = f.value
	}

	require.Equal(t, "volume: data → /data (read only)", said["Mounts"])
	assert.Equal(t, "0.5", said["CPUs"])
	assert.Equal(t, "64 MiB", said["Memory"])
	assert.Equal(t, "yes", said["Privileged"])
}
