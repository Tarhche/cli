// Package apk hands the Android package of a newer release to Android, which
// alone installs apps: it asks the person who uses the phone, and ends the app
// that is replaced.
package apk

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	"github.com/Tarhche/cli/internal/upgrade"
)

const (
	// folder is the folder of the app's cache whose files the app's provider
	// lets others read, when it is asked to: the one there is, which Wails
	// names after what it keeps there (res/xml/file_paths.xml).
	folder = "captures"

	// authority is what the app's provider is called after the app's own
	// identifier (build/android/AndroidManifest.xml).
	authority = ".fileprovider"
)

// ErrAndroid is what Android refuses with.
var ErrAndroid = errors.New("android refused")

var _ upgrade.Installer = (*Installer)(nil)

// Device is the phone the app runs on: a Phone.
type Device interface {
	// Cache is the folder of the app's cache.
	Cache() (string, error)

	// Identifier is what the app is called to Android.
	Identifier() (string, error)

	// Open asks Android to install the package at address, a content address
	// of the app's provider, and lets it read what is there.
	Open(address string) error
}

// Installer hands packages to Android.
type Installer struct {
	device Device
}

// New is an Installer on device.
func New(device Device) *Installer {
	return &Installer{device: device}
}

// Folder is where a package is downloaded to, for Android to read it there.
func (i *Installer) Folder() (string, error) {
	cache, err := i.device.Cache()
	if err != nil {
		return "", err
	}

	path := filepath.Join(cache, folder)
	if err := os.MkdirAll(path, 0o700); err != nil {
		return "", err
	}

	return path, nil
}

// Clean removes the packages handed to Android before: it has read them by
// the time the app starts again.
func (i *Installer) Clean() error {
	path, err := i.Folder()
	if err != nil {
		return err
	}

	packages, err := filepath.Glob(filepath.Join(path, "*.apk"))
	if err != nil {
		return err
	}

	for _, one := range packages {
		if err := os.Remove(one); err != nil {
			return err
		}
	}

	return nil
}

// Install asks Android to install the package at path, which is in Folder.
func (i *Installer) Install(path string) error {
	identifier, err := i.device.Identifier()
	if err != nil {
		return err
	}

	address := url.URL{Scheme: "content", Host: identifier + authority, Path: "/" + folder + "/" + filepath.Base(path)}

	if err := i.device.Open(address.String()); err != nil {
		return fmt.Errorf("installing %s: %w", filepath.Base(path), err)
	}

	return nil
}
