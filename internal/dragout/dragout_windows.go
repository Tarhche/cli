package dragout

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// What OLE answers, and is answered.
const (
	resultOK             = 0
	resultFalse          = 1
	resultDrop           = 0x00040100
	resultCancel         = 0x00040101
	resultDefaultCursors = 0x00040102
	resultNotImplemented = 0x80004001
	resultNoInterface    = 0x80004002
	resultNoMemory       = 0x8007000E
	resultNoFormat       = 0x80040064
	resultNoAdvice       = 0x80040003
)

const (
	// formatDrop is CF_HDROP, a list of files, and mediumMemory
	// TYMED_HGLOBAL, memory of the system's.
	formatDrop   = 15
	mediumMemory = 1

	// aspectContent is DVASPECT_CONTENT.
	aspectContent = 1

	// directionGet is DATADIR_GET.
	directionGet = 1

	// effectNone and effectCopy are what a target says it would do.
	effectNone = 0
	effectCopy = 1

	// leftButton is MK_LBUTTON.
	leftButton = 1

	// memoryMoveable and memoryZeroed are what the system's memory is asked
	// for as.
	memoryMoveable = 0x0002
	memoryZeroed   = 0x0040

	// allInput wakes a wait for any message, and removeMessage takes one.
	allInput      = 0x04FF
	removeMessage = 1
	quitMessage   = 0x0012

	// pause is how long at most, in milliseconds, what was fetched waits to
	// be dropped.
	pause = 20
)

var (
	ole32    = windows.NewLazySystemDLL("ole32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	user32   = windows.NewLazySystemDLL("user32.dll")

	oleInitialize    = ole32.NewProc("OleInitialize")
	oleUninitialize  = ole32.NewProc("OleUninitialize")
	doDragDrop       = ole32.NewProc("DoDragDrop")
	enumerateFormats = shell32.NewProc("SHCreateStdEnumFmtEtc")
	globalAlloc      = kernel32.NewProc("GlobalAlloc")
	globalLock       = kernel32.NewProc("GlobalLock")
	globalUnlock     = kernel32.NewProc("GlobalUnlock")
	waitForMessages  = user32.NewProc("MsgWaitForMultipleObjects")
	peekMessage      = user32.NewProc("PeekMessageW")
	translateMessage = user32.NewProc("TranslateMessage")
	dispatchMessage  = user32.NewProc("DispatchMessageW")
	postQuitMessage  = user32.NewProc("PostQuitMessage")
	getCursorPos     = user32.NewProc("GetCursorPos")
	windowFromPoint  = user32.NewProc("WindowFromPoint")
	windowProcess    = user32.NewProc("GetWindowThreadProcessId")

	unknownID    = windows.GUID{Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	dropSourceID = windows.GUID{Data1: 0x00000121, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	dataObjectID = windows.GUID{Data1: 0x0000010E, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

// format is a FORMATETC: what something is asked for as.
type format struct {
	kind   uint16
	device uintptr
	aspect uint32
	index  int32
	medium uint32
}

// takes reports whether what is offered is asked for: a list of files, in
// the system's memory.
func (f *format) takes() bool {
	return f.kind == formatDrop && f.aspect == aspectContent && f.medium&mediumMemory != 0
}

// medium is a STGMEDIUM: what something is answered in.
type medium struct {
	kind    uint32
	handle  uintptr
	release uintptr
}

// dropFiles is a DROPFILES: what is before the names of a list of files.
type dropFiles struct {
	offset     uint32
	x, y       int32
	nonClient  int32
	wideString int32
}

// message is a MSG.
type message struct {
	window  uintptr
	kind    uint32
	wide    uintptr
	long    uintptr
	time    uint32
	x, y    int32
	private uint32
}

// dataObject offers the file at path, which it is fetched to before anybody
// is told it was dropped.
type dataObject struct {
	// table is what COM knows it by, its functions, and held how many hold
	// it.
	table *[12]uintptr
	held  int32

	path *uint16
	size uintptr
}

// dropSource says when what is dragged is dropped, and fetches it then.
type dropSource struct {
	// table is what COM knows it by, its functions, and held how many hold
	// it.
	table *[12]uintptr
	held  int32

	item Item
	path string

	// effect is what whatever is under the pointer would do with it.
	effect uint32

	// failed says it could not be fetched.
	failed bool
}

// alive are the objects somebody holds, for as long as they do: COM keeps
// no pointer Go knows of.
var alive sync.Map

// live is an object to give to COM, held once.
func live[T any](made *T) uintptr {
	at := uintptr(unsafe.Pointer(made))
	alive.Store(at, made)

	return at
}

// of is the object at an address COM gives back.
func of[T any](at uintptr) *T {
	made, _ := alive.Load(at)
	known, _ := made.(*T)

	return known
}

// answers is what an object answers when it is asked for an interface.
func answers(ids ...windows.GUID) uintptr {
	return syscall.NewCallback(func(this uintptr, id *windows.GUID, answer *uintptr) uintptr {
		if !slices.Contains(ids, *id) {
			*answer = 0

			return resultNoInterface
		}

		*answer = this
		hold(this)

		return resultOK
	})
}

// counted is how many hold the object at an address, as it is changed.
func counted(at uintptr, change int32) uintptr {
	made, _ := alive.Load(at)

	var holders *int32

	switch made := made.(type) {
	case *dataObject:
		holders = &made.held
	case *dropSource:
		holders = &made.held
	default:
		return 0
	}

	left := atomic.AddInt32(holders, change)
	if left <= 0 {
		alive.Delete(at)
	}

	return uintptr(max(0, left))
}

func hold(at uintptr) uintptr { return counted(at, 1) }

func letGo(at uintptr) uintptr { return counted(at, -1) }

// dataTable are the functions of an IDataObject.
var dataTable = sync.OnceValue(func() *[12]uintptr {
	refuse := func(result uintptr) uintptr {
		return syscall.NewCallback(func(uintptr, uintptr) uintptr { return result })
	}

	return &[12]uintptr{
		answers(unknownID, dataObjectID),
		syscall.NewCallback(hold),
		syscall.NewCallback(letGo),
		syscall.NewCallback(getData),
		syscall.NewCallback(func(_ uintptr, _ *format, _ *medium) uintptr { return resultNotImplemented }),
		syscall.NewCallback(func(_ uintptr, asked *format) uintptr {
			if asked.takes() {
				return resultOK
			}

			return resultNoFormat
		}),
		syscall.NewCallback(func(_, _, _ uintptr) uintptr { return resultNotImplemented }),
		syscall.NewCallback(func(_, _, _, _ uintptr) uintptr { return resultNotImplemented }),
		syscall.NewCallback(func(_, direction uintptr, answer *uintptr) uintptr {
			if direction != directionGet {
				return resultNotImplemented
			}

			only := format{kind: formatDrop, aspect: aspectContent, index: -1, medium: mediumMemory}
			result, _, _ := enumerateFormats.Call(1, uintptr(unsafe.Pointer(&only)), uintptr(unsafe.Pointer(answer)))

			return result
		}),
		syscall.NewCallback(func(_, _, _, _, _ uintptr) uintptr { return resultNoAdvice }),
		refuse(resultNoAdvice),
		refuse(resultNoAdvice),
	}
})

// getData answers the list of files that is offered: the one file.
func getData(this uintptr, asked *format, answer *medium) uintptr {
	offered := of[dataObject](this)
	if offered == nil || !asked.takes() {
		return resultNoFormat
	}

	before := unsafe.Sizeof(dropFiles{})

	// A name ends with a zero, and the list with another.
	memory, _, _ := globalAlloc.Call(memoryMoveable|memoryZeroed, before+(offered.size+1)*2)
	if memory == 0 {
		return resultNoMemory
	}

	locked, _, _ := globalLock.Call(memory)
	at := *(*unsafe.Pointer)(unsafe.Pointer(&locked))
	*(*dropFiles)(at) = dropFiles{offset: uint32(before), wideString: 1}
	copy(unsafe.Slice((*uint16)(unsafe.Add(at, before)), offered.size), unsafe.Slice(offered.path, offered.size))
	_, _, _ = globalUnlock.Call(memory)

	*answer = medium{kind: mediumMemory, handle: memory}

	return resultOK
}

// sourceTable are the functions of an IDropSource.
var sourceTable = sync.OnceValue(func() *[12]uintptr {
	return &[12]uintptr{
		answers(unknownID, dropSourceID),
		syscall.NewCallback(hold),
		syscall.NewCallback(letGo),
		syscall.NewCallback(func(this, escaped, keys uintptr) uintptr {
			source := of[dropSource](this)

			switch {
			case source == nil || uint32(escaped) != 0:
				return resultCancel
			case keys&leftButton != 0:
				return resultOK
			case source.effect == effectNone || overSelf() || !source.fetch():
				return resultCancel
			default:
				return resultDrop
			}
		}),
		syscall.NewCallback(func(this, effect uintptr) uintptr {
			if source := of[dropSource](this); source != nil {
				source.effect = uint32(effect)
			}

			return resultDefaultCursors
		}),
	}
})

// overSelf says whether the pointer is over a window of this app, where what
// came from it is not fetched to be put back.
func overSelf() bool {
	var at [2]int32

	if found, _, _ := getCursorPos.Call(uintptr(unsafe.Pointer(&at))); found == 0 {
		return false
	}

	// A point is given by value: as many numbers as it takes of the
	// machine's.
	numbers := unsafe.Slice((*uintptr)(unsafe.Pointer(&at)), unsafe.Sizeof(at)/unsafe.Sizeof(uintptr(0)))
	window, _, _ := windowFromPoint.Call(numbers...)

	var process uint32

	_, _, _ = windowProcess.Call(window, uintptr(unsafe.Pointer(&process)))

	return process == windows.GetCurrentProcessId()
}

// fetch fetches what is dropped, before whatever it is dropped on is told,
// and answers whether it is there. The window goes on meanwhile.
func (s *dropSource) fetch() bool {
	ended := make(chan error, 1)

	go func() { ended <- s.item.Fetch(context.Background(), s.path) }()

	for {
		select {
		case err := <-ended:
			s.failed = err != nil

			return err == nil
		default:
		}

		_, _, _ = waitForMessages.Call(0, 0, 0, pause, allInput)

		var next message
		for {
			found, _, _ := peekMessage.Call(uintptr(unsafe.Pointer(&next)), 0, 0, 0, removeMessage)
			if found == 0 {
				break
			}

			if next.kind == quitMessage {
				_, _, _ = postQuitMessage.Call(next.wide)

				return false
			}

			_, _, _ = translateMessage.Call(uintptr(unsafe.Pointer(&next)))
			_, _, _ = dispatchMessage.Call(uintptr(unsafe.Pointer(&next)))
		}
	}
}

// offer is what is dragged, and what says when it is dropped.
func offer(item Item) (data *dataObject, source *dropSource, err error) {
	path, err := temporary(item.Name)
	if err != nil {
		return nil, nil, err
	}

	wide, err := windows.UTF16FromString(path)
	if err != nil {
		return nil, nil, err
	}

	return &dataObject{table: dataTable(), held: 1, path: &wide[0], size: uintptr(len(wide))},
		&dropSource{table: sourceTable(), held: 1, item: item, path: path}, nil
}

// Begin drags item from under the pointer out of the window. It is called
// on the main thread, while the button is held, and answers once it was
// dropped.
func Begin(_ unsafe.Pointer, item Item) error {
	if result, _, _ := oleInitialize.Call(0); result == resultOK || result == resultFalse {
		defer func() { _, _, _ = oleUninitialize.Call() }()
	}

	data, source, err := offer(item)
	if err != nil {
		return err
	}

	dragged, from := live(data), live(source)

	defer letGo(dragged)
	defer letGo(from)

	var effect uint32

	result, _, _ := doDragDrop.Call(dragged, from, effectCopy, uintptr(unsafe.Pointer(&effect)))
	if uint32(result)&0x80000000 != 0 {
		return syscall.Errno(result)
	}

	return nil
}
