//go:build darwin && !ios

package dragout

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// Supported says whether something can be dragged out of a window here.
const Supported = true

// What AppKit calls by number.
const (
	// leftMouseDragged is NSEventTypeLeftMouseDragged.
	leftMouseDragged uint = 6

	// operationNone and operationCopy are NSDragOperationNone and
	// NSDragOperationCopy.
	operationNone uint = 0
	operationCopy uint = 1

	// userCancelled is NSUserCancelledError.
	userCancelled = 3072
)

// The types a promise is made of: any file, and a folder.
const (
	typeFile   = "public.data"
	typeFolder = "public.folder"
)

// iconSide is how large the icon under the pointer is.
const iconSide = 32

type point struct{ X, Y float64 }

type size struct{ Width, Height float64 }

type rect struct {
	Origin point
	Size   size
}

// promises are what is promised, by the object that answers for it, for as
// long as somebody may ask for it.
var promises = struct {
	sync.Mutex
	items map[objc.ID]Item
}{items: map[objc.ID]Item{}}

func promised(keeper objc.ID) Item {
	promises.Lock()
	defer promises.Unlock()

	return promises.items[keeper]
}

func forget(keeper objc.ID) {
	promises.Lock()
	defer promises.Unlock()

	if _, held := promises.items[keeper]; held {
		delete(promises.items, keeper)
		keeper.Send(sel("release"))
	}
}

func sel(name string) objc.SEL {
	return objc.RegisterName(name)
}

func class(name string) objc.ID {
	return objc.ID(objc.GetClass(name))
}

func text(said string) objc.ID {
	return class("NSString").Send(sel("stringWithUTF8String:"), said)
}

func said(text objc.ID) string {
	return objc.Send[string](text, sel("UTF8String"))
}

// queue is where promises are kept, beside the main thread.
var queue = sync.OnceValue(func() objc.ID {
	return class("NSOperationQueue").Send(sel("new"))
})

// keeperClass is the class of what answers for a promise, as both the
// source of its drag and the delegate of its provider.
var keeperClass = sync.OnceValues(func() (objc.Class, error) {
	if _, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_GLOBAL|purego.RTLD_LAZY); err != nil {
		return 0, err
	}

	// Its protocols are left out: the system only knows those some program
	// was compiled with, and asks for the methods themselves.
	return objc.RegisterClass("TarhcheFilePromiseKeeper", objc.GetClass("NSObject"), nil, nil,
		[]objc.MethodDef{
			{Cmd: sel("filePromiseProvider:fileNameForType:"), Fn: func(self objc.ID, _ objc.SEL, _, _ objc.ID) objc.ID {
				return text(promised(self).Name)
			}},
			{Cmd: sel("operationQueueForFilePromiseProvider:"), Fn: func(objc.ID, objc.SEL, objc.ID) objc.ID { return queue() }},
			{Cmd: sel("filePromiseProvider:writePromiseToURL:completionHandler:"), Fn: keep},
			{Cmd: sel("draggingSession:sourceOperationMaskForDraggingContext:"), Fn: func(objc.ID, objc.SEL, objc.ID, int) uint { return operationCopy }},
			{Cmd: sel("draggingSession:endedAtPoint:operation:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID, _ point, operation uint) {
				if operation == operationNone {
					forget(self)
				}
			}},
		})
})

// keep fetches what was promised to where it was dropped, and says once it
// is there.
func keep(self objc.ID, _ objc.SEL, _, url objc.ID, done objc.Block) {

	item, path := promised(self), said(url.Send(sel("path")))
	done = done.Copy()

	go func() {
		defer done.Release()
		defer forget(self)

		if item.Fetch == nil || item.Fetch(context.Background(), path) != nil {
			// What went wrong is said by the app itself: the Finder is told
			// what it says nothing of.
			done.Invoke(class("NSError").Send(sel("errorWithDomain:code:userInfo:"), text("NSCocoaErrorDomain"), userCancelled, objc.ID(0)))

			return
		}

		done.Invoke(objc.ID(0))
	}()
}

// promise is a provider of item for a pasteboard, and what answers for it.
func promise(item Item) (provider, keeper objc.ID, err error) {
	kept, err := keeperClass()
	if err != nil {
		return 0, 0, err
	}

	kind := typeFile
	if item.Dir {
		kind = typeFolder
	}

	keeper = objc.ID(kept).Send(sel("new"))

	promises.Lock()
	promises.items[keeper] = item
	promises.Unlock()

	return class("NSFilePromiseProvider").Send(sel("alloc")).Send(sel("initWithFileType:delegate:"), text(kind), keeper), keeper, nil
}

// Begin drags item from under the pointer out of window, an NSWindow. It is
// called on the main thread, while the button is held.
func Begin(window unsafe.Pointer, item Item) error {
	if objc.Send[uint](class("NSEvent"), sel("pressedMouseButtons"))&1 == 0 {
		return nil
	}

	provider, keeper, err := promise(item)
	if err != nil {
		return err
	}

	native := objc.ID(uintptr(window))
	view := native.Send(sel("contentView"))
	at := objc.Send[point](native, sel("mouseLocationOutsideOfEventStream"))
	in := objc.Send[point](view, sel("convertPoint:fromView:"), at, objc.ID(0))

	dragged := class("NSDraggingItem").Send(sel("alloc")).Send(sel("initWithPasteboardWriter:"), provider)
	dragged.Send(sel("setDraggingFrame:contents:"), rect{Origin: point{X: in.X - iconSide/2, Y: in.Y - iconSide/2}, Size: size{Width: iconSide, Height: iconSide}}, icon(item))

	event := class("NSEvent").Send(sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
		leftMouseDragged, at, uint(0), objc.Send[float64](class("NSProcessInfo").Send(sel("processInfo")), sel("systemUptime")),
		objc.Send[int](native, sel("windowNumber")), objc.ID(0), 0, 1, float32(1))

	view.Send(sel("beginDraggingSessionWithItems:event:source:"), class("NSArray").Send(sel("arrayWithObject:"), dragged), event, keeper)
	dragged.Send(sel("release"))
	provider.Send(sel("release"))

	return nil
}

// icon is the icon the system shows item with.
func icon(item Item) objc.ID {
	kind := strings.TrimPrefix(filepath.Ext(item.Name), ".")

	switch {
	case item.Dir:
		kind = typeFolder
	case len(kind) == 0:
		kind = typeFile
	}

	return class("NSWorkspace").Send(sel("sharedWorkspace")).Send(sel("iconForFileType:"), text(kind))
}

// Fetched says whether what is at a path was fetched for a drop back on the
// window it came from: nothing is here.
func Fetched(string) bool {
	return false
}

// Clean removes what was fetched for a drop: nothing here, where it is
// fetched to where it was dropped.
func Clean() {}
