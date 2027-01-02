package apk_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	testify "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/Tarhche/cli/internal/apk"
	"github.com/Tarhche/cli/internal/apk/mock"
)

func TestInstaller(t *testing.T) {
	t.Parallel()

	refused := errors.New("android refused")

	newDevice := func(t *testing.T) *mock.Device {
		t.Helper()

		device := &mock.Device{}
		t.Cleanup(func() { device.AssertExpectations(t) })

		return device
	}

	t.Run("a package is downloaded to where the app's provider lets Android read", func(t *testing.T) {
		t.Parallel()

		cache := t.TempDir()
		device := newDevice(t)
		device.On("Cache").Return(cache, nil)

		folder, err := apk.New(device).Folder()

		require.NoError(t, err)
		assert.Equal(t, filepath.Join(cache, "captures"), folder)
		assert.DirExists(t, folder)
	})

	t.Run("Android is given the package's address, not its path", func(t *testing.T) {
		t.Parallel()

		device := newDevice(t)
		device.On("Identifier").Return("com.example.app", nil)
		device.On("Open", "content://com.example.app.fileprovider/captures/tarhche_0.9.0_android_arm64.apk").Return(nil)

		assert.NoError(t, apk.New(device).Install("/data/cache/captures/tarhche_0.9.0_android_arm64.apk"))
	})

	t.Run("what was handed over before is removed, and nothing else", func(t *testing.T) {
		t.Parallel()

		cache := t.TempDir()
		folder := filepath.Join(cache, "captures")
		require.NoError(t, os.MkdirAll(folder, 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(folder, "tarhche_0.8.0_android_arm64.apk"), nil, 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(folder, "notes.txt"), nil, 0o600))

		device := newDevice(t)
		device.On("Cache").Return(cache, nil)
		require.NoError(t, apk.New(device).Clean())

		assert.NoFileExists(t, filepath.Join(folder, "tarhche_0.8.0_android_arm64.apk"))
		assert.FileExists(t, filepath.Join(folder, "notes.txt"))
	})

	t.Run("why Android refused is said", func(t *testing.T) {
		t.Parallel()

		device := newDevice(t)
		device.On("Cache").Return("", refused)
		device.On("Identifier").Return("", refused).Once()
		device.On("Identifier").Return("com.example.app", nil)
		device.On("Open", testify.Anything).Return(refused)

		installer := apk.New(device)

		_, err := installer.Folder()
		assert.ErrorIs(t, err, refused)
		assert.ErrorIs(t, installer.Clean(), refused)
		assert.ErrorIs(t, installer.Install("a.apk"), refused)
		assert.ErrorIs(t, installer.Install("a.apk"), refused)
	})
}
