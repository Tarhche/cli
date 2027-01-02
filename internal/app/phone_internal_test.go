package app

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"

	"github.com/Tarhche/cli/internal/config"
	"github.com/Tarhche/cli/internal/credentials"
)

// drawer are the secrets of a phone.
type drawer struct {
	kept map[string]string
	err  error
}

func (d drawer) SecureGet(key string) (value string, found bool, err error) {
	value, found = d.kept[key]

	return value, found, d.err
}

func (d drawer) SecureSet(key, value string) error {
	d.kept[key] = value

	return d.err
}

func (d drawer) SecureDelete(key string) error {
	delete(d.kept, key)

	return d.err
}

func TestVault(t *testing.T) {
	t.Parallel()

	t.Run("keeps sessions, as any keychain", func(t *testing.T) {
		t.Parallel()

		cfg, err := config.Load(t.TempDir())
		require.NoError(t, err)

		phone := drawer{kept: map[string]string{}}
		store, err := credentials.OpenWith(cfg, vault{secrets: phone})
		require.NoError(t, err)
		assert.IsType(t, &credentials.Keyring{}, store)

		session := credentials.Credentials{Method: credentials.MethodPassword, AccessToken: "token"}
		require.NoError(t, store.Set("lab", session))

		kept, err := store.Get("lab")
		require.NoError(t, err)
		assert.Equal(t, session, kept)

		require.NoError(t, store.Delete("lab"))
		assert.Empty(t, phone.kept)
	})

	t.Run("says what is not there, and what fails", func(t *testing.T) {
		t.Parallel()

		empty := vault{secrets: drawer{kept: map[string]string{}}}
		_, err := empty.Get("tarhche-cli", "lab")
		require.ErrorIs(t, err, keyring.ErrNotFound)
		require.ErrorIs(t, empty.Delete("tarhche-cli", "lab"), keyring.ErrNotFound)

		locked := errors.New("locked")
		_, err = vault{secrets: drawer{err: locked}}.Get("tarhche-cli", "lab")
		require.ErrorIs(t, err, locked)
	})
}

func TestHandheld(t *testing.T) {
	t.Parallel()

	assert.True(t, handheld("android"))
	assert.True(t, handheld("ios"))
	assert.False(t, handheld("darwin"))
	assert.IsType(t, credentials.SystemKeyring{}, keychain("linux"))
	assert.IsType(t, vault{}, keychain("ios"))
	assert.Empty(t, Dir(), "nowhere but on a phone")
}

func TestDownloads(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "/sdcard/Download", downloads(func(string) string { return "" }))
	assert.Equal(t, "/storage/emulated/10/Download", downloads(func(string) string { return "/storage/emulated/10" }))
}
