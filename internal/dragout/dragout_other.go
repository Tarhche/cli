//go:build !windows && (!darwin || ios) && (!linux || android)

package dragout

import "unsafe"

// Supported says whether something can be dragged out of a window here.
const Supported = false

// Begin drags nothing out of a window here.
func Begin(unsafe.Pointer, Item) error {
	return ErrUnsupported
}

// Fetched says whether what is at a path was fetched for a drop back on the
// window it came from: nothing is here.
func Fetched(string) bool {
	return false
}

// Clean removes what was fetched for a drop: nothing is.
func Clean() {}
