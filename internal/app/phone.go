package app

import (
	"cmp"
	"path/filepath"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/zalando/go-keyring"

	"github.com/Tarhche/cli/internal/credentials"
)

// handheld reports whether goos is that of phones and tablets.
func handheld(goos string) bool {
	return goos == "android" || goos == "ios"
}

// Dir is the directory the app keeps its configuration in on a phone, where
// nobody has a home directory and an app writes in a place of its own. It is
// empty anywhere else: what the CLI uses is used.
func Dir() string {
	at := application.Mobile.StoragePath()
	if len(at) == 0 {
		return ""
	}

	return filepath.Join(at, "tarhche")
}

// keychain is where sessions are kept on goos.
func keychain(goos string) credentials.Backend {
	if handheld(goos) {
		return vault{secrets: application.Mobile}
	}

	return credentials.SystemKeyring{}
}

// secrets is what a phone keeps an app's secrets in: the keychain of iOS, and
// the keystore of Android.
type secrets interface {
	SecureGet(key string) (value string, found bool, err error)
	SecureSet(key, value string) error
	SecureDelete(key string) error
}

// vault is a keychain over the secrets of a phone.
type vault struct {
	secrets secrets
}

var _ credentials.Backend = vault{}

// Get is the secret kept for user under service.
func (v vault) Get(service, user string) (string, error) {
	secret, found, err := v.secrets.SecureGet(secretName(service, user))
	if err != nil {
		return "", err
	}

	if !found {
		return "", keyring.ErrNotFound
	}

	return secret, nil
}

// Set keeps secret for user under service.
func (v vault) Set(service, user, secret string) error {
	return v.secrets.SecureSet(secretName(service, user), secret)
}

// Delete forgets the secret of user under service. A phone says nothing of
// one that is not there, which is told apart by asking for it.
func (v vault) Delete(service, user string) error {
	if _, err := v.Get(service, user); err != nil {
		return err
	}

	return v.secrets.SecureDelete(secretName(service, user))
}

// secretName is what the secret of user under service is called on a phone.
func secretName(service, user string) string {
	return service + "/" + user
}

// downloads is the folder Android keeps what was downloaded in, where every
// app may put files of its own.
func downloads(getenv func(string) string) string {
	return filepath.Join(cmp.Or(getenv("EXTERNAL_STORAGE"), "/sdcard"), "Download")
}
