//go:build !nodesktop

package upgrade_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	testify "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/Tarhche/cli/internal/upgrade"
	"github.com/Tarhche/cli/internal/upgrade/mock"
	"github.com/Tarhche/cli/internal/upgrade/upgradetest"
)

func TestInstaller(t *testing.T) {
	t.Parallel()

	const name = "tarhche_0.3.0_android_arm64.apk"

	android := upgrade.Platform{OS: "android", Arch: "arm64"}

	// released is an app on Android over GitHub's releases, whose newest holds
	// files, and what installs them.
	released := func(t *testing.T, files map[string][]byte) (*upgrade.Upgrader, *mock.Installer, string) {
		t.Helper()

		github := upgradetest.New(t, upgradetest.Release{Version: "0.3.0", Files: files})
		folder := t.TempDir()

		installer := &mock.Installer{}
		installer.On("Folder").Return(folder, nil).Maybe()
		t.Cleanup(func() { installer.AssertExpectations(t) })

		return upgrade.New(upgrade.WithAPI(github.URL), upgrade.WithPlatform(android), upgrade.WithInstaller(installer), upgrade.WithCurrent("0.2.0")), installer, folder
	}

	files := func(t *testing.T, folder string) []string {
		t.Helper()

		entries, err := os.ReadDir(folder)
		require.NoError(t, err)

		names := []string{}
		for _, entry := range entries {
			names = append(names, entry.Name())
		}

		return names
	}

	t.Run("a release is handed to the system as it was published", func(t *testing.T) {
		t.Parallel()

		upgrader, installer, folder := released(t, upgradetest.Checksummed("0.3.0", map[string][]byte{name: []byte("package")}))

		var handed []byte

		installer.On("Install", filepath.Join(folder, name)).Run(func(args testify.Arguments) {
			handed, _ = os.ReadFile(args.String(0))
		}).Return(nil).Once()

		checked, err := upgrader.Check(context.Background())
		require.NoError(t, err)
		assert.True(t, checked.Available)

		installation, err := upgrader.Install(context.Background(), checked.Latest, nil)
		require.NoError(t, err)

		assert.Equal(t, upgrade.Installation{Version: "0.3.0", Handed: true}, installation)
		assert.Equal(t, "package", string(handed))
		assert.Equal(t, []string{name}, files(t, folder), "the system reads it after this")
	})

	t.Run("nothing of its own is replaced", func(t *testing.T) {
		t.Parallel()

		upgrader, _, _ := released(t, nil)

		target, err := upgrader.Target()

		require.NoError(t, err)
		assert.Empty(t, target)
	})

	t.Run("what does not match its checksum is not handed over", func(t *testing.T) {
		t.Parallel()

		published := upgradetest.Checksummed("0.3.0", map[string][]byte{name: []byte("package")})
		published[name] = []byte("another")
		upgrader, _, folder := released(t, published)

		release, err := upgrader.Release(context.Background(), "0.3.0")
		require.NoError(t, err)

		_, err = upgrader.Install(context.Background(), release, nil)

		require.ErrorIs(t, err, upgrade.ErrChecksum)
		assert.Empty(t, files(t, folder))
	})

	t.Run("a release without a package says so", func(t *testing.T) {
		t.Parallel()

		upgrader, _, _ := released(t, upgradetest.Checksummed("0.3.0", map[string][]byte{"tarhche_0.3.0_linux_arm64.tar.gz": nil}))

		release, err := upgrader.Release(context.Background(), "0.3.0")
		require.NoError(t, err)

		_, err = upgrader.Install(context.Background(), release, nil)

		require.ErrorIs(t, err, upgrade.ErrNoBuild)
		assert.ErrorContains(t, err, name)
	})

	t.Run("nothing stays of what the system refused", func(t *testing.T) {
		t.Parallel()

		upgrader, installer, folder := released(t, upgradetest.Checksummed("0.3.0", map[string][]byte{name: []byte("package")}))
		refused := errors.New("no app opens it")
		installer.On("Install", testify.Anything).Return(refused).Once()

		release, err := upgrader.Release(context.Background(), "0.3.0")
		require.NoError(t, err)

		_, err = upgrader.Install(context.Background(), release, nil)

		require.ErrorIs(t, err, refused)
		assert.Empty(t, files(t, folder))
	})

	t.Run("where there is nowhere to download to, why is said", func(t *testing.T) {
		t.Parallel()

		lost := errors.New("no cache")
		installer := &mock.Installer{}
		installer.On("Folder").Return("", lost)

		_, err := upgrade.New(upgrade.WithPlatform(android), upgrade.WithInstaller(installer)).Target()

		assert.ErrorIs(t, err, lost)
	})
}

func TestSupported(t *testing.T) {
	t.Parallel()

	t.Run("an iPhone's app cannot upgrade itself", func(t *testing.T) {
		t.Parallel()

		_, err := upgrade.New(upgrade.WithPlatform(upgrade.Platform{OS: "ios", Arch: "arm64"})).Target()

		assert.ErrorIs(t, err, upgrade.ErrUnsupported)
		assert.ErrorContains(t, err, "iOS")
	})
}
