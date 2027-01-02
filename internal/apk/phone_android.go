package apk

/*
#cgo LDFLAGS: -Wl,--wrap=wailsuiAttach
#include <stdlib.h>
#include "android.h"
*/
import "C"

import (
	"fmt"
	"unsafe"
)

var _ Device = Phone{}

// Phone is the phone the app runs on, which is reached through its Java, once
// the app has a view: whatever is asked before waits for it.
type Phone struct{}

// Cache is the folder of the app's cache.
func (Phone) Cache() (string, error) {
	return answered(func(failure **C.char) *C.char { return C.tarhche_cache(failure) })
}

// Identifier is what the app is called to Android.
func (Phone) Identifier() (string, error) {
	return answered(func(failure **C.char) *C.char { return C.tarhche_identifier(failure) })
}

// Open asks Android to install the package at address, and lets it read what
// is there.
func (Phone) Open(address string) error {
	given := C.CString(address)
	defer C.free(unsafe.Pointer(given))

	_, err := answered(func(failure **C.char) *C.char {
		C.tarhche_install(given, failure)

		return nil
	})

	return err
}

// answered is what Android answers ask, or why it did not.
func answered(ask func(failure **C.char) *C.char) (string, error) {
	var failure *C.char

	answer := ask(&failure)
	defer C.free(unsafe.Pointer(answer))
	defer func() { C.free(unsafe.Pointer(failure)) }()

	if failure != nil {
		return "", fmt.Errorf("%w: %s", ErrAndroid, C.GoString(failure))
	}

	return C.GoString(answer), nil
}
