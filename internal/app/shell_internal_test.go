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

	"github.com/Tarhche/cli/internal/auth"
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

	t.Run("whoever may see nothing is told so", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: []string{}})
		w.see("Account: Ada Example")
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

		w := open(t, estate{permissions: granted})
		w.upgrader.On("Check", testify.Anything).Return(check, err)
		w.upgrader.On("Target").Return(target, unsupported)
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
