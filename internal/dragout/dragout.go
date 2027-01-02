// Package dragout drags what the app holds elsewhere out of its window,
// into a file manager or any other app that takes files: it is fetched once
// it is dropped, and not before. Wails has nothing for it, so each system is
// asked itself.
package dragout

import (
	"context"
	"errors"
)

// ErrUnsupported is a system nothing is dragged out of a window on: a phone.
var ErrUnsupported = errors.New("nothing is dragged out of a window here")

// Item is a file or a folder to drag out.
type Item struct {
	// Name is what it is called where it is dropped.
	Name string

	// Dir says it is a folder.
	Dir bool

	// Fetch puts it at path, which nothing is at, once it was dropped. It
	// runs on a goroutine of its own.
	Fetch func(ctx context.Context, path string) error
}
