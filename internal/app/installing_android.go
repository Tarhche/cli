package app

import (
	"github.com/Tarhche/cli/internal/apk"
	"github.com/Tarhche/cli/internal/upgrade"
)

// installing hands a newer release to Android, which alone installs apps.
// What was handed to it before the app started is of no more use.
func installing() []upgrade.Option {
	installer := apk.New(apk.Phone{})

	go func() { _ = installer.Clean() }()

	return []upgrade.Option{upgrade.WithInstaller(installer)}
}
