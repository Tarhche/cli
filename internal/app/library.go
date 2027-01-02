package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"

	"github.com/Tarhche/cli/internal/api"
	"github.com/Tarhche/cli/internal/desktop"
	"github.com/Tarhche/cli/internal/dragout"
)

const (
	// cardWidth is how wide the card of a file is, and pictureHeight how
	// tall the picture on it.
	cardWidth     = 156
	pictureHeight = 104
)

// mimeIcons are the icons of files, by their MIME type, or by what it
// starts with.
var mimeIcons = []struct {
	starts string
	icon   lucide.Icon
}{
	{"image/", lucide.FileImage},
	{"video/", lucide.FilePlay},
	{"audio/", lucide.FileMusic},
	{"application/pdf", lucide.FileText},
	{"application/msword", lucide.FileText},
	{"application/vnd.openxmlformats-officedocument.wordprocessingml", lucide.FileText},
	{"application/vnd.ms-excel", lucide.FileSpreadsheet},
	{"application/vnd.openxmlformats-officedocument.spreadsheetml", lucide.FileSpreadsheet},
	{"text/csv", lucide.FileSpreadsheet},
	{"application/vnd.ms-powerpoint", lucide.Presentation},
	{"application/vnd.openxmlformats-officedocument.presentationml", lucide.Presentation},
	{"application/zip", lucide.FileArchive},
	{"application/gzip", lucide.FileArchive},
	{"application/x-tar", lucide.FileArchive},
	{"application/x-7z-compressed", lucide.FileArchive},
	{"application/x-rar-compressed", lucide.FileArchive},
	{"text/html", lucide.FileCode},
	{"text/css", lucide.FileCode},
	{"application/javascript", lucide.FileCode},
	{"application/json", lucide.FileCode},
	{"application/xml", lucide.FileCode},
	{"application/x-sh", lucide.FileTerminal},
	{"application/x-python", lucide.FileTerminal},
	{"text/", lucide.FileText},
}

// mimeIcon is the icon of a file of a MIME type.
func mimeIcon(mimeType string) lucide.Icon {
	for _, known := range mimeIcons {
		if strings.HasPrefix(mimeType, known.starts) {
			return known.icon
		}
	}

	return lucide.File
}

// library is the page of the files uploaded to the estate.
type library struct {
	s scope

	// listing is whose files are shown: one's own, or everybody's.
	listing *fluidui.Property[string]
	page    *fluidui.Property[int]

	files  *query[api.Page[desktop.LibraryFile]]
	limits *query[desktop.UploadLimits]
	may    desktop.FileAbilities
}

// libraryPage are the files uploaded to the estate, a card each, with its
// picture when it is one; files dropped anywhere on it are uploaded.
func libraryPage(s scope) fluidui.Element {
	may := s.session.access.Get().abilities.Files

	listing := audienceMine
	if !may.Mine {
		listing = audienceEveryone
	}

	l := &library{s: s, may: may, listing: fluidui.NewProperty(listing), page: fluidui.NewProperty(1)}
	l.files = read(s, 0, func(ctx context.Context) (api.Page[desktop.LibraryFile], error) {
		return s.library.List(ctx, l.listing.Get() == audienceEveryone, uint(max(1, l.page.Get())))
	})
	l.limits = read(s, 0, s.library.Limits)

	s.ends(l.page.Watch(func(int) { l.files.reload() }))
	s.ends(l.listing.Watch(func(string) {
		l.page.Set(1)
		l.files.reload()
	}))
	s.ends(s.uploaded.Watch(func(int) { l.changed() }))
	s.ends(l.files.state.Watch(func(r reading[api.Page[desktop.LibraryFile]]) {
		// A page with nothing left on it gives way to the last one that has
		// files.
		if last := max(1, int(r.Value.Pagination.TotalPages)); r.Ready && len(r.Value.Items) == 0 && l.page.Get() > last {
			l.page.Set(last)
		}
	}))

	return l.element()
}

// changed reads the files again, and how many may still be uploaded.
func (l *library) changed() {
	l.files.reload()
	l.limits.reload()
}

func (l *library) element() fluidui.Element {
	s := l.s
	title, description := "Files", ""

	if d, known := s.session.access.Get().definition(resourceFile); known {
		title, description = d.Title, d.Description
	}

	actions := []fluidui.Element{iconButton(lucide.RefreshCw, "Read them again", l.changed)}
	if l.may.Upload {
		full := fluidui.Computed[reading[desktop.UploadLimits], bool](l.limits.state, func(r reading[desktop.UploadLimits]) bool { return !r.Value.Full() })
		actions = append(actions, button("Add files", lucide.Upload, fluidui.Default, l.choose).BindEnabled(full))
	}

	parts := []fluidui.Element{header(title, description, actions...)}
	if l.may.Mine && l.may.Everyone {
		parts = append(parts, choice(l.listing, option{value: audienceMine, text: "My files"}, option{value: audienceEveryone, text: "All files"}).Padding(0, 0, 10, 0))
	}

	if l.may.Upload {
		parts = append(parts, quiet("").Fluid().Padding(0, 0, 10, 0).BindText(fluidui.Computed2[reading[desktop.UploadLimits], []carried](l.limits.state, s.transfers.list, func(r reading[desktop.UploadLimits], all []carried) string {
			return uploadsHint(r.Value, len(uploadsOf(all)), s.host.CanDragOut())
		})))
	}

	page := fluidui.NewFlex(filling(), append(parts, l.files.shown(s, "The files could not be read", func(s scope, files fluidui.Ref[api.Page[desktop.LibraryFile]]) fluidui.Element {
		return fluidui.NewFlex(gapped(filling(), 12), l.cards(s, files), pager(s, pagesOf(files), l.page))
	}))...)

	if !l.may.Upload {
		return page
	}

	return page.OnFileDrop(func(paths []string) error {
		paths = slices.DeleteFunc(paths, dragout.Fetched)

		s.post(func() { l.upload(paths) })

		return nil
	})
}

// uploadsHint says how files are uploaded where they can be dropped and where
// they cannot, how many are being, or that no more may be.
func uploadsHint(limits desktop.UploadLimits, uploading int, droppable bool) string {
	each := ""
	if limits.Largest > 0 {
		each = ", up to " + sizeText(limits.Largest) + " each"
	}

	switch {
	case uploading > 0:
		return "Files still uploading: " + numberText(uploading)
	case limits.Full():
		return "You keep the " + counted(limits.Max, "file") + " your plan allows: delete one to upload another."
	case droppable:
		return "Drop files here to upload them" + each + "."
	default:
		return "Add files to upload them" + each + "."
	}
}

// uploadsOf are the files still on their way to the library.
func uploadsOf(all []carried) []carried {
	return slices.DeleteFunc(slices.Clone(all), func(c carried) bool { return len(c.upload) == 0 || c.ended() })
}

// cards are the files still uploading, then those of the page.
func (l *library) cards(s scope, files fluidui.Ref[api.Page[desktop.LibraryFile]]) fluidui.Element {
	type shown struct {
		uploads []string
		files   []desktop.LibraryFile
		of      string
	}

	// Whose files they are is asked as they arrive: what may be done with
	// them goes by it.
	which := fluidui.Computed2[[]carried, api.Page[desktop.LibraryFile]](s.transfers.list, files, func(all []carried, page api.Page[desktop.LibraryFile]) shown {
		at := shown{files: page.Items, of: l.listing.Get()}
		for _, c := range uploadsOf(all) {
			at.uploads = append(at.uploads, c.id)
		}

		return at
	})

	return fillingSlot(s, which, func(s scope, at shown) fluidui.Element {
		if len(at.uploads) == 0 && len(at.files) == 0 {
			return nothing(lucide.Files, "No file found", "There are currently no files.")
		}

		cards := make([]fluidui.Element, 0, len(at.uploads)+len(at.files))
		for _, id := range slices.Backward(at.uploads) {
			cards = append(cards, l.uploading(id))
		}

		for _, f := range at.files {
			cards = append(cards, l.card(s, f, at.of == audienceEveryone))
		}

		return scrolling(fluidui.FlexRow(cards...).Wrap().Gap(12).Fluid().NoShrink())
	})
}

// fileCard is the card of a file: its picture, what it is called, and what
// is under that.
func fileCard(picture fluidui.Element, name string, under ...fluidui.Element) fluidui.Element {
	return fluidui.FlexColumn(append([]fluidui.Element{
		fluidui.FlexRow(picture).Align(fluidui.AlignCenter).Justify(fluidui.JustifyCenter).Fluid().Height(fluidui.Px(pictureHeight)).NoShrink().
			Radius(8).Background(fluidui.Solid(fluidui.ColorMuted)),
		body(name).FontSize(13).Weight(500).Truncate().Fluid(),
	}, under...)...).Gap(6).Width(fluidui.Px(cardWidth)).NoShrink().Padding(8).Radius(12).
		Background(fluidui.Solid(fluidui.ColorCard)).Border(1, fluidui.Solid(fluidui.ColorBorder))
}

// pictureOf is the picture of a file, or the icon of its type when it is
// not one.
func pictureOf(source, mimeType string) fluidui.Element {
	if !strings.HasPrefix(mimeType, "image/") {
		return glyph(mimeIcon(mimeType), 36)
	}

	return fluidui.NewImage(fluidui.ImageProps{Source: source, Fit: fluidui.ImageCover, Radius: 8}).Fluid().Height(fluidui.Px(pictureHeight))
}

// card is a file of the library, and what there is to do with it.
func (l *library) card(s scope, f desktop.LibraryFile, everyone bool) fluidui.Element {
	buttons := []fluidui.Element{
		iconButton(lucide.Eye, "View "+f.Name, func() { l.view(f) }),
		iconButton(lucide.Download, "Save "+f.Name+" to this device", func() { l.save(f) }),
		spacer(),
	}

	if everyone && l.may.DeleteEveryone || !everyone && l.may.DeleteMine {
		buttons = append(buttons, removal(s, "Delete "+f.Name, func() {
			s.act("Deleting "+f.Name, func(ctx context.Context) error { return s.library.Delete(ctx, everyone, f.UUID) }, l.changed)
		}))
	}

	card := fileCard(pictureOf(libraryPicture+f.UUID, f.MimeType), f.Name,
		quiet(sizeText(f.Size)),
		row(0, buttons...).Fluid(),
	)

	return s.draggable(card, outbound{name: f.Name, from: "the files", write: func(ctx context.Context, local string, progress func(done, total int64)) error {
		return s.library.Download(ctx, f, local, progress)
	}}, func() {})
}

// uploading is a file on its way to the library: how much of it is there.
func (l *library) uploading(id string) fluidui.Element {
	s := l.s
	one := s.transfers.one(id)
	c := one.Get()

	return fileCard(pictureOf(devicePicture+c.upload, mimeTypeOf(c.upload)), c.name,
		quiet("").Truncate().Fluid().BindText(fluidui.Computed(one, carried.said)),
		row(8,
			progress(0).Grow(1).MinWidth(fluidui.Px(0)).BindNumber(fluidui.Computed(one, carried.part)),
			iconButton(lucide.X, "Cancel uploading "+c.name, func() { s.transfers.drop(id) }),
		).Fluid(),
	)
}

// view opens a file in the browser.
func (l *library) view(f desktop.LibraryFile) {
	address, err := l.s.library.Address(f.UUID)
	if err != nil {
		l.s.failed("Opening "+f.Name, err)

		return
	}

	l.s.browse(address)
}

// save asks for a folder of this device, and writes a file there, under a
// name nothing there has.
func (l *library) save(f desktop.LibraryFile) {
	l.s.saveTo(f.Name, func(ctx context.Context, local string, progress func(done, total int64)) error {
		return l.s.library.Download(ctx, f, local, progress)
	})
}

// choose asks for files on this device, and uploads them.
func (l *library) choose() {
	go func() {
		paths, err := l.s.host.ChooseFiles("Upload files")
		if err != nil {
			l.s.failed("Choosing files", err)

			return
		}

		l.s.post(func() { l.upload(paths) })
	}()
}

var (
	errFolder   = errors.New("folders cannot be uploaded: open the folder and choose the files in it")
	errTooLarge = errors.New("this file is larger than your plan allows")
)

// upload uploads files of this device, as many as one's plan has room for.
// What is uploaded is listed first, so the first page is where it will be.
func (l *library) upload(paths []string) {
	s, limits := l.s, l.limits.state.Get().Value

	if limits.Max > 0 {
		room := max(0, limits.Max-limits.Held-len(uploadsOf(s.transfers.list.Get())))
		if len(paths) > room {
			s.notify(fluidui.ToastOptions{Title: "Not every file was uploaded", Description: "You keep the " + counted(limits.Max, "file") + " your plan allows: delete one to upload another.", Variant: fluidui.Destructive})

			paths = paths[:room]
		}
	}

	for _, local := range paths {
		name := filepath.Base(local)

		if err := uploadable(local, limits); err != nil {
			s.failed(name, err)

			continue
		}

		s.transfers.start(carried{name: name, what: "to your files", upload: local}, func(ctx context.Context, progress func(done, total int64)) error {
			return s.library.Upload(ctx, local, progress)
		}, func() { s.uploaded.Update(func(n int) int { return n + 1 }) })
	}

	l.page.Set(1)
}

// uploadable is why what is at a path of this device cannot be uploaded,
// if it cannot.
func uploadable(local string, limits desktop.UploadLimits) error {
	info, err := os.Stat(local)

	switch {
	case err != nil:
		return err
	case info.IsDir():
		return errFolder
	case limits.Largest > 0 && info.Size() > limits.Largest:
		return errTooLarge
	default:
		return nil
	}
}
