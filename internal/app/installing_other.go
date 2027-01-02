//go:build !android

package app

import "github.com/Tarhche/cli/internal/upgrade"

// installing is nothing beside what the upgrader does by itself: it replaces
// the app.
func installing() []upgrade.Option {
	return nil
}
