package app

import (
	"context"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"

	"github.com/Tarhche/cli/internal/desktop"
	"github.com/Tarhche/cli/internal/dragout"
	"github.com/Tarhche/cli/internal/transfer"
)

// fileIcons are the icons of files, by what their names end in.
var fileIcons = map[string]lucide.Icon{
	".png": lucide.FileImage, ".jpg": lucide.FileImage, ".jpeg": lucide.FileImage, ".gif": lucide.FileImage, ".svg": lucide.FileImage, ".webp": lucide.FileImage,
	".mp4": lucide.FilePlay, ".mov": lucide.FilePlay, ".mkv": lucide.FilePlay, ".webm": lucide.FilePlay,
	".mp3": lucide.FileMusic, ".wav": lucide.FileMusic, ".flac": lucide.FileMusic, ".ogg": lucide.FileMusic,
	".zip": lucide.FileArchive, ".gz": lucide.FileArchive, ".tar": lucide.FileArchive, ".tgz": lucide.FileArchive, ".xz": lucide.FileArchive,
	".txt": lucide.FileText, ".md": lucide.FileText, ".log": lucide.FileText, ".pdf": lucide.FileText,
	".go": lucide.FileCode, ".js": lucide.FileCode, ".ts": lucide.FileCode, ".py": lucide.FileCode, ".sh": lucide.FileCode, ".json": lucide.FileCode, ".yaml": lucide.FileCode, ".yml": lucide.FileCode,
}

// entryIcon is the icon of what a folder holds.
func entryIcon(entry transfer.Entry) lucide.Icon {
	if entry.Dir {
		return lucide.Folder
	}

	if icon, known := fileIcons[strings.ToLower(path.Ext(entry.Name))]; known {
		return icon
	}

	return lucide.File
}

// explorer goes through the files of a workload, and carries them between
// it and this device.
type explorer struct {
	s      scope
	target desktop.Target
	name   string

	// dir is the folder shown.
	dir *fluidui.Property[string]

	// chosen is what of it is chosen, by its name.
	chosen *fluidui.Property[string]

	// entries are what it holds, as far as that was read, and reload reads it
	// again.
	entries func() []transfer.Entry
	reload  func()
}

// filesPanel are the files of a workload called name: its folders gone
// through, files dropped on them copied in, and what is chosen copied to
// this device.
func filesPanel(s scope, target desktop.Target, name string) fluidui.Element {
	e := &explorer{
		s: s, target: target, name: name,
		dir: fluidui.NewProperty("/"), chosen: fluidui.NewProperty(""),
		entries: func() []transfer.Entry { return nil }, reload: func() {},
	}

	return e.element()
}

func (e *explorer) element() fluidui.Element {
	s := e.s

	return fluidui.NewFlex(gapped(filling(), 8),
		row(8,
			iconButton(lucide.CornerLeftUp, "The folder above", func() { e.enter(path.Dir(e.dir.Get())) }).
				BindEnabled(fluidui.Computed(e.dir, func(dir string) bool { return dir != "/" })),
			slotIn(s, fluidui.FlexStyle{Direction: fluidui.Row, Grow: 1, Basis: fluidui.Px(0), MinWidth: fluidui.Px(0)}, fluidui.Ref[string](e.dir), func(_ scope, dir string) fluidui.Element {
				return fluidui.NewPathBar(&fluidui.PathBar{Items: stepsOf(dir), Active: dir, OnSelect: e.enter}).Fluid().AccessibleName("Where you are")
			}),
			iconButton(lucide.RefreshCw, "Read it again", func() { e.reload() }),
			button("Add files", lucide.Upload, fluidui.Default, e.choose),
		).Fluid().NoShrink(),
		fillingSlot(s, fluidui.Ref[string](e.dir), e.folder),
		e.foot(),
	)
}

// stepsOf are the folders down to dir.
func stepsOf(dir string) []fluidui.PathStep {
	steps := []fluidui.PathStep{{ID: "/", Text: "/"}}
	at := "/"

	for name := range strings.SplitSeq(strings.Trim(dir, "/"), "/") {
		if len(name) == 0 {
			continue
		}

		at = path.Join(at, name)
		steps = append(steps, fluidui.PathStep{ID: at, Text: name})
	}

	return steps
}

// enter shows another folder.
func (e *explorer) enter(dir string) {
	e.chosen.Set("")
	e.dir.Set(dir)
}

// folder is what dir holds.
func (e *explorer) folder(s scope, dir string) fluidui.Element {
	held := read(s, 0, func(ctx context.Context) ([]transfer.Entry, error) { return s.files.List(ctx, e.target, dir) })
	e.reload = held.reload
	e.entries = func() []transfer.Entry { return held.state.Get().Value }

	return fluidui.NewFlex(filling(), held.shown(s, dir+" could not be read", func(s scope, entries fluidui.Ref[[]transfer.Entry]) fluidui.Element {
		return filled(s, entries, nothing(lucide.FolderOpen, "This folder is empty", e.emptyHint()), func(s scope) fluidui.Element {
			return e.list(s, dir, entries)
		})
	})).OnFileDrop(e.dropped(dir)).Radius(10).Border(1, fluidui.Solid(fluidui.ColorBorder)).Background(fluidui.Solid(fluidui.ColorCard)).Padding(6)
}

// dropped copies what is dropped into dir.
func (e *explorer) dropped(dir string) func([]string) error {
	return func(paths []string) error {
		paths = slices.DeleteFunc(paths, dragout.Fetched)

		e.s.post(func() { e.copyIn(dir, paths) })

		return nil
	}
}

// press goes into an entry of dir that is a folder, and chooses one that is
// a file.
func (e *explorer) press(dir string, entry transfer.Entry) {
	if entry.Dir {
		e.enter(path.Join(dir, entry.Name))

		return
	}

	e.chosen.Set(entry.Name)
}

// list are the entries of dir.
func (e *explorer) list(s scope, dir string, entries fluidui.Ref[[]transfer.Entry]) fluidui.Element {
	list := fluidui.List(entries, func(entry transfer.Entry) fluidui.Element { return e.row(s, dir, entry) }).
		Key(func(entry transfer.Entry) string { return entry.Name }).
		OnRow(func(entry transfer.Entry) error {
			s.post(func() { e.press(dir, entry) })

			return nil
		})

	return list.WithFlex(filling())
}

// row is one of the entries of dir.
func (e *explorer) row(s scope, dir string, entry transfer.Entry) fluidui.Element {
	size, modified := "", ago(entry.Modified)
	if !entry.Dir {
		size = sizeText(entry.Size)
	}

	named := []fluidui.Element{asWritten(body(entry.Name)).Truncate().MinWidth(fluidui.Px(0))}
	if entry.Link {
		named = append(named, tag("link", fluidui.ToneMuted))
	}

	narrow := fluidui.Computed(s.wide, func(wide bool) bool { return !wide })
	is := fluidui.Computed(e.chosen, func(chosen string) bool { return chosen == entry.Name })

	line := row(12,
		glyph(entryIcon(entry), 18),
		fluidui.FlexColumn(
			row(8, named...).Fluid(),
			quiet(joined(size, modified)).Truncate().Fluid().BindVisible(narrow),
		).Gap(1).Grow(1).Basis(fluidui.Px(0)).MinWidth(fluidui.Px(0)),
		quiet(size).Width(fluidui.Px(90)).NoShrink().BindVisible(s.wide),
		quiet(modified).Width(fluidui.Px(120)).NoShrink().BindVisible(s.wide),
		glyph(lucide.Check, 16).BindVisible(is),
		menu("What to do with "+entry.Name, e.actions(dir, entry)),
	).Fluid().MinHeight(fluidui.Px(38))

	if entry.Dir {
		line = line.OnFileDrop(e.dropped(path.Join(dir, entry.Name)))
	}

	return s.draggable(line, outbound{name: entry.Name, dir: entry.Dir, from: e.name + ":" + dir, write: func(ctx context.Context, local string, progress func(done, total int64)) error {
		return e.fetch(ctx, dir, entry, local, progress)
	}}, func() { e.press(dir, entry) })
}

// actions are what there is to do with an entry of dir.
func (e *explorer) actions(dir string, entry transfer.Entry) []action {
	return offered(
		action{title: "Open", icon: lucide.FolderOpen, do: when(entry.Dir, func() { e.enter(path.Join(dir, entry.Name)) })},
		action{title: "Save to this device…", icon: lucide.Download, do: func() { e.copyOut(dir, entry) }},
		action{title: "Copy its path", icon: lucide.Copy, do: func() { e.s.host.Copy(path.Join(dir, entry.Name)) }},
	)
}

// foot says how files get in and out, and copies what is chosen out.
func (e *explorer) foot() fluidui.Element {
	return slot[string](e.s, e.chosen, func(_ scope, chosen string) fluidui.Element {
		if len(chosen) == 0 {
			return quiet(e.hint()).Fluid().Padding(0, 0, 14, 0)
		}

		return row(8,
			asWritten(body(chosen)).FontSize(13).Weight(500).Truncate().Grow(1).MinWidth(fluidui.Px(0)),
			button("Save to this device…", lucide.Download, fluidui.Outline, func() {
				at := slices.IndexFunc(e.entries(), func(entry transfer.Entry) bool { return entry.Name == chosen })
				if at >= 0 {
					e.copyOut(e.dir.Get(), e.entries()[at])
				}
			}),
			iconButton(lucide.X, "Choose nothing", func() { e.chosen.Set("") }),
		).Fluid().Padding(0, 0, 14, 0)
	})
}

// hint says how files are carried where they can be dragged, and where they
// cannot.
func (e *explorer) hint() string {
	if !e.s.host.CanDragOut() {
		return "Add files to copy them into " + e.name + ", and choose one to save it to this device."
	}

	return "Drop files on a folder to copy them into " + e.name + ", and drag them out to copy them to this device."
}

// emptyHint says how files get into a folder that holds none.
func (e *explorer) emptyHint() string {
	if !e.s.host.CanDragOut() {
		return "Add files to copy them in."
	}

	return "Drop files here to copy them in."
}

// choose asks for files on this device, and copies them into the folder
// shown.
func (e *explorer) choose() {
	dir := e.dir.Get()

	go func() {
		paths, err := e.s.host.ChooseFiles("Copy into " + dir)
		if err != nil {
			e.s.failed("Choosing files", err)

			return
		}

		e.s.post(func() { e.copyIn(dir, paths) })
	}()
}

// copyIn copies files and folders of this device into dir, asking before
// it replaces what has the name of one there.
func (e *explorer) copyIn(dir string, paths []string) {
	if len(paths) == 0 {
		return
	}

	var there []string

	if dir == e.dir.Get() {
		for _, local := range paths {
			name := filepath.Base(local)
			if slices.ContainsFunc(e.entries(), func(entry transfer.Entry) bool { return entry.Name == name }) {
				there = append(there, name)
			}
		}
	}

	if len(there) == 0 {
		e.carryIn(dir, paths)

		return
	}

	e.s.ask(question{
		title: "Replace what is there?", text: strings.Join(there, ", ") + " " + are(len(there)) + " in " + dir + " already, and would be replaced.",
		yes: "Replace", severe: true, do: func(context.Context) error { return nil }, then: func() { e.carryIn(dir, paths) },
	})
}

// are is is or are, as many as there are.
func are(count int) string {
	if count == 1 {
		return "is"
	}

	return "are"
}

func (e *explorer) carryIn(dir string, paths []string) {
	for _, local := range paths {
		name := filepath.Base(local)
		e.s.transfers.begin(name, "to "+e.name+":"+dir, func(ctx context.Context, progress func(done, total int64)) error {
			total := sizeOf(local)

			return e.s.files.CopyIn(ctx, desktop.CopyRequest{Target: e.target, Path: strings.TrimSuffix(dir, "/") + "/", LocalPath: local, Progress: func(done int64) { progress(min(done, total), total) }})
		}, func() {
			e.s.post(func() {
				if dir == e.dir.Get() {
					e.reload()
				}
			})
		})
	}
}

// copyOut asks for a folder of this device, and copies an entry of dir
// there.
func (e *explorer) copyOut(dir string, entry transfer.Entry) {
	e.s.saveTo(entry.Name, func(ctx context.Context, local string, progress func(done, total int64)) error {
		return e.fetch(ctx, dir, entry, local, progress)
	})
}

// fetch copies an entry of dir to local, which nothing is at.
func (e *explorer) fetch(ctx context.Context, dir string, entry transfer.Entry, local string, progress func(done, total int64)) error {
	return e.s.files.CopyOut(ctx, desktop.CopyRequest{Target: e.target, Path: path.Join(dir, entry.Name), LocalPath: local, Progress: func(done int64) {
		if entry.Dir || entry.Link {
			progress(done, 0)

			return
		}

		progress(min(done, entry.Size), entry.Size)
	}})
}

// sizeOf is how many bytes what is at a path of this device holds, as far
// as it can be read.
func sizeOf(local string) int64 {
	var size int64

	_ = filepath.WalkDir(local, func(_ string, entry fs.DirEntry, unread error) error {
		if unread == nil {
			if info, err := entry.Info(); err == nil && info.Mode().IsRegular() {
				size += info.Size()
			}
		}

		return nil
	})

	return size
}

// freePath is where something called name can go in folder: under that
// name, or, when something has it, under it with a number.
func freePath(folder, name string) string {
	extension := filepath.Ext(name)
	bare := strings.TrimSuffix(name, extension)
	at := filepath.Join(folder, name)

	for n := 2; ; n++ {
		if _, err := os.Lstat(at); err != nil {
			return at
		}

		at = filepath.Join(folder, bare+" ("+strconv.Itoa(n)+")"+extension)
	}
}
