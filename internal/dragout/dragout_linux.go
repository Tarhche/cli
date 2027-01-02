//go:build linux && !android

package dragout

import (
	"context"
	"net/url"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
)

// uriList is the MIME type files are dropped as.
const uriList = "text/uri-list"

// actionCopy is GDK_ACTION_COPY.
const actionCopy = 1

// Where the class of a content provider keeps what it does, as gdk's header
// lays it out: after its parent's, a GObjectClass, as large as 17 pointers,
// one pointer each.
const (
	pointerSize     = unsafe.Sizeof(uintptr(0))
	objectClassSize = 17 * pointerSize

	refFormatsAt  = objectClassSize + 3*pointerSize
	writeAsyncAt  = objectClassSize + 5*pointerSize
	writeFinishAt = objectClassSize + 6*pointerSize
)

// typeQuery is a GTypeQuery.
type typeQuery struct {
	kind         uintptr
	_            uintptr // its name.
	classSize    uint32
	instanceSize uint32
}

// toolkit is what is asked of GTK, which the app's window is of.
type toolkit struct {
	nativeSurface  func(window uintptr) uintptr
	display        func(surface uintptr) uintptr
	seat           func(display uintptr) uintptr
	pointer        func(seat uintptr) uintptr
	begin          func(surface, device, content uintptr, actions int32, x, y float64) uintptr
	providerType   func() uintptr
	formats        func(types *uintptr, count uint32) uintptr
	position       func(surface, device uintptr, x, y *float64, keys *int32) int32
	query          func(kind uintptr, query *typeQuery)
	register       func(parent uintptr, name string, classSize uint32, classInit uintptr, instanceSize uint32, instanceInit uintptr, flags uint32) uintptr
	newObject      func(kind, end uintptr) uintptr
	unref          func(object uintptr)
	weakRef        func(object, notify, data uintptr)
	connect        func(object uintptr, signal string, handler, data, destroy uintptr, flags int32) uintptr
	newTask        func(source, cancellable, done, data uintptr) uintptr
	returnBoolean  func(task uintptr, result int32)
	returnError    func(task, failure uintptr)
	propagate      func(task uintptr, failure uintptr) int32
	newError       func(domain uint32, code int32, message string) uintptr
	quark          func(text string) uint32
	writeAll       func(stream, content, size uintptr, priority int32, cancellable, done, data uintptr)
	writeAllFinish func(stream, result uintptr, written *uintptr, failure *uintptr) int32
	idle           func(do, data uintptr) uint32
	duplicate      func(text string) uintptr
	free           func(memory uintptr)
}

// gtk loads what is asked of GTK, once.
var gtk = sync.OnceValues(func() (*toolkit, error) {
	t := &toolkit{}

	for _, library := range []struct {
		name      string
		functions map[string]any
	}{
		{"libgtk-4.so.1", map[string]any{
			"gtk_native_get_surface": &t.nativeSurface, "gdk_surface_get_device_position": &t.position,
			"gdk_surface_get_display": &t.display, "gdk_display_get_default_seat": &t.seat, "gdk_seat_get_pointer": &t.pointer, "gdk_drag_begin": &t.begin,
			"gdk_content_provider_get_type": &t.providerType, "gdk_content_formats_new": &t.formats,
		}},
		{"libgobject-2.0.so.0", map[string]any{
			"g_type_query": &t.query, "g_type_register_static_simple": &t.register, "g_object_new": &t.newObject, "g_object_unref": &t.unref,
			"g_object_weak_ref": &t.weakRef, "g_signal_connect_data": &t.connect,
		}},
		{"libgio-2.0.so.0", map[string]any{
			"g_task_new": &t.newTask, "g_task_return_boolean": &t.returnBoolean, "g_task_return_error": &t.returnError, "g_task_propagate_boolean": &t.propagate,
			"g_output_stream_write_all_async": &t.writeAll, "g_output_stream_write_all_finish": &t.writeAllFinish,
		}},
		{"libglib-2.0.so.0", map[string]any{
			"g_error_new_literal": &t.newError, "g_quark_from_string": &t.quark, "g_idle_add": &t.idle, "g_strdup": &t.duplicate, "g_free": &t.free,
		}},
	} {
		handle, err := purego.Dlopen(library.name, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return nil, err
		}

		for name, function := range library.functions {
			symbol, err := purego.Dlsym(handle, name)
			if err != nil {
				return nil, err
			}

			purego.RegisterFunc(function, symbol)
		}
	}

	return t, nil
})

// held is what is kept of a number for C to give back: Go's own pointers
// are never given to it.
type held[T any] struct {
	sync.Map
	last atomic.Uintptr
}

func (h *held[T]) keep(value T) uintptr {
	id := h.last.Add(1)
	h.Store(id, value)

	return id
}

func (h *held[T]) at(id uintptr) (T, bool) {
	value, found := h.Load(id)
	if !found {
		var none T

		return none, false
	}

	return value.(T), true //nolint:forcetypeassert // only keep stores anything.
}

// offering is a drop somebody asked what was dropped of.
type offering struct {
	task, stream uintptr
	cancellable  uintptr
	priority     int32

	// content is what is written, which C owns, and failure why there is
	// nothing to write.
	content uintptr
	size    uintptr
	failure error
}

var (
	// offered are the items of the providers there are, by their addresses.
	offered sync.Map

	// offerings are the drops being answered.
	offerings held[*offering]
)

// dragged is a drag that is going on.
type dragged struct {
	surface, device, content uintptr
}

// drags are the drags that are going on, by their addresses.
var drags sync.Map

// called are what GTK calls, made once: there is no end to one.
var called struct {
	sync.Once
	gone, ready, written, dropped, over uintptr
}

// callbacks makes what GTK calls.
func callbacks() {
	called.Do(func() {
		called.gone = purego.NewCallback(func(_, provider uintptr) uintptr {
			offered.Delete(provider)

			return 0
		})
		called.ready = purego.NewCallback(write)
		called.written = purego.NewCallback(wrote)
		called.dropped = purego.NewCallback(dropped)
		called.over = purego.NewCallback(func(drag, _, _ uintptr) uintptr {
			_, going := drags.LoadAndDelete(drag)

			if t, err := gtk(); err == nil && going {
				t.unref(drag)
			}

			return 0
		})
	})
}

// dropped gives up what was dropped back on the window it came from, before
// it is asked for.
func dropped(drag, _ uintptr) uintptr {
	known, _ := drags.Load(drag)
	d, going := known.(dragged)

	t, err := gtk()
	if err != nil || !going {
		return 0
	}

	var (
		x, y float64
		keys int32
	)

	if t.position(d.surface, d.device, &x, &y, &keys) != 0 {
		offered.Delete(d.content)
	}

	return 0
}

// address is an address of C's, as a pointer.
func address(at uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&at))
}

// providerClass is the type of a content provider that fetches what it
// offers once it is asked for it.
var providerClass = sync.OnceValues(func() (uintptr, error) {
	t, err := gtk()
	if err != nil {
		return 0, err
	}

	classInit := purego.NewCallback(func(class, _ uintptr) uintptr {
		*(*uintptr)(address(class + refFormatsAt)) = purego.NewCallback(refFormats)
		*(*uintptr)(address(class + writeAsyncAt)) = purego.NewCallback(writeAsync)
		*(*uintptr)(address(class + writeFinishAt)) = purego.NewCallback(writeFinish)

		return 0
	})

	var parent typeQuery

	t.query(t.providerType(), &parent)

	return t.register(parent.kind, "TarhcheDroppedFile", parent.classSize, classInit, parent.instanceSize, 0, 0), nil
})

// provider offers item to whatever it is dropped on.
func provider(t *toolkit, item Item) (uintptr, error) {
	class, err := providerClass()
	if err != nil {
		return 0, err
	}

	made := t.newObject(class, 0)
	offered.Store(made, item)

	callbacks()
	t.weakRef(made, called.gone, made)

	return made, nil
}

// refFormats says what is offered: a list of files.
func refFormats(uintptr) uintptr {
	t, err := gtk()
	if err != nil {
		return 0
	}

	name := t.duplicate(uriList)
	defer t.free(name)

	return t.formats(&name, 1)
}

// writeAsync fetches what was dropped, beside the main thread, and has it
// said where it is once it is there.
func writeAsync(provider, _, stream uintptr, priority int32, cancellable, done, data uintptr) uintptr {
	t, err := gtk()
	if err != nil {
		return 0
	}

	o := &offering{task: t.newTask(provider, cancellable, done, data), stream: stream, cancellable: cancellable, priority: priority}
	id := offerings.keep(o)
	item, _ := offered.Load(provider)

	go func() {
		said, err := fetched(item)
		if err == nil {
			o.content, o.size = t.duplicate(said), uintptr(len(said))
		}

		o.failure = err
		t.idle(called.ready, id)
	}()

	return 0
}

// fetched fetches an item to a folder of its own, and answers the list of
// files it is.
func fetched(held any) (string, error) {
	item, is := held.(Item)
	if !is {
		return "", context.Canceled
	}

	path, err := temporary(item.Name)
	if err != nil {
		return "", err
	}

	if err := item.Fetch(context.Background(), path); err != nil {
		return "", err
	}

	return (&url.URL{Scheme: "file", Path: path}).String() + "\r\n", nil
}

// write writes what was fetched, on the main thread.
func write(id uintptr) uintptr {
	o, found := offerings.at(id)

	t, err := gtk()
	if err != nil || !found {
		return 0
	}

	if o.failure != nil {
		offerings.Delete(id)
		t.returnError(o.task, t.newError(t.quark("tarhche"), 1, o.failure.Error()))
		t.unref(o.task)

		return 0
	}

	t.writeAll(o.stream, o.content, o.size, o.priority, o.cancellable, called.written, id)

	return 0
}

// wrote says what was to be written is.
func wrote(stream, result, id uintptr) uintptr {
	o, found := offerings.at(id)

	t, err := gtk()
	if err != nil || !found {
		return 0
	}

	offerings.Delete(id)
	t.free(o.content)

	var count, failure uintptr

	if t.writeAllFinish(stream, result, &count, &failure) != 0 {
		t.returnBoolean(o.task, 1)
	} else {
		t.returnError(o.task, failure)
	}

	t.unref(o.task)

	return 0
}

// writeFinish answers how writing it went.
func writeFinish(_, result, failure uintptr) uintptr {
	t, err := gtk()
	if err != nil {
		return 0
	}

	return uintptr(t.propagate(result, failure))
}

// Begin drags item from under the pointer out of window, a GtkWindow. It is
// called on the main thread, while the button is held.
func Begin(window unsafe.Pointer, item Item) error {
	t, err := gtk()
	if err != nil {
		return err
	}

	content, err := provider(t, item)
	if err != nil {
		return err
	}

	defer t.unref(content)

	d := dragged{surface: t.nativeSurface(uintptr(window)), content: content}
	d.device = t.pointer(t.seat(t.display(d.surface)))

	drag := t.begin(d.surface, d.device, content, actionCopy, 0, 0)
	if drag == 0 {
		// The button was released before it began.
		return nil
	}

	// It has no icon: GTK draws one with a renderer of its own, beside which
	// FluidUI's crashes. The pointer says what would happen.
	drags.Store(drag, d)
	t.connect(drag, "drop-performed", called.dropped, 0, 0, 0)
	t.connect(drag, "dnd-finished", called.over, 0, 0, 0)
	t.connect(drag, "cancel", called.over, 0, 0, 0)

	return nil
}
