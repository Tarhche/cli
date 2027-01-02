package transfer

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
)

// listScript writes what the directory $1 holds: a line of each entry's mode
// (in hexadecimal, as stat has it), size, modification time and name, then,
// after a line of its own, the names of the symlinks that lead to
// directories. It is POSIX sh but for stat's -c, which both GNU's and
// busybox's take.
const listScript = `cd "$1" || exit 1
set -- .* *
stat -c '%f %s %Y %n' -- "$@" 2>/dev/null
echo "` + linksMark + `"
for entry; do if [ -L "$entry" ] && [ -d "$entry" ]; then printf '%s\n' "$entry"; fi; done`

// linksMark is the line between the two halves of what listScript writes.
const linksMark = "== links"

// The statuses docker exec exits with when the container has nothing to run
// a command with: the command is not executable, or not found.
const (
	notExecutable = 126
	notFound      = 127
)

// ErrNotRunning is a container whose files cannot be listed, since nothing
// runs in it to list them.
var ErrNotRunning = errors.New("the container is not running")

// Entry is one thing a directory of a workload holds.
type Entry struct {
	Name string

	// Dir reports whether it is a directory, or a symlink to one.
	Dir bool

	// Link reports whether it is a symlink.
	Link bool

	// Size is how many bytes a file has.
	Size     int64
	Modified time.Time
}

// List is what the directory path holds.
func (v vm) List(ctx context.Context, path string) ([]Entry, error) {
	return list(ctx, v.runner, nil, fromRoot(path))
}

// List is what the directory path of a running container holds, listed by
// its own shell. A container whose image has none is listed by its VM's,
// through the root of its first process.
func (c container) List(ctx context.Context, path string) ([]Entry, error) {
	entries, err := list(ctx, c.runner, []string{"docker", "exec", c.id}, fromRoot(path))

	var failed exitCoder
	if !errors.As(err, &failed) || failed.ExitCode() != notExecutable && failed.ExitCode() != notFound {
		return entries, err
	}

	var said bytes.Buffer
	if err := c.runner.Run(ctx, []string{"docker", "inspect", "-f", "{{.State.Pid}}", c.id}, nil, &said); err != nil {
		return nil, err
	}

	pid := strings.TrimSpace(said.String())
	if len(pid) == 0 || pid == "0" {
		return nil, ErrNotRunning
	}

	return list(ctx, c.runner, nil, "/proc/"+pid+"/root"+fromRoot(path))
}

// list runs listScript on the directory path through prefix, and reads what
// it writes.
func list(ctx context.Context, runner Runner, prefix []string, path string) ([]Entry, error) {
	var said bytes.Buffer

	command := append(slices.Clone(prefix), "sh", "-c", listScript, "sh", path)
	if err := runner.Run(ctx, command, nil, &said); err != nil {
		return nil, err
	}

	return entriesIn(said.String()), nil
}

// entriesIn are the entries listScript wrote, directories first, each half
// by name whatever its case.
func entriesIn(said string) []Entry {
	stats, links, _ := strings.Cut(said, linksMark+"\n")

	entries := []Entry{}

	for line := range strings.Lines(stats) {
		line = strings.TrimSuffix(line, "\n")

		entry, isEntry := entryOf(line)

		switch {
		case isEntry:
			entries = append(entries, entry)
		case len(entries) > 0:
			entries[len(entries)-1].Name += "\n" + line
		}
	}

	leading := make(map[string]bool)
	for line := range strings.Lines(links) {
		leading[strings.TrimSuffix(line, "\n")] = true
	}

	entries = slices.DeleteFunc(entries, func(e Entry) bool { return e.Name == "." || e.Name == ".." })

	for i := range entries {
		entries[i].Dir = entries[i].Dir || entries[i].Link && leading[entries[i].Name]
	}

	slices.SortFunc(entries, func(a, b Entry) int {
		if a.Dir != b.Dir {
			if a.Dir {
				return -1
			}

			return 1
		}

		if order := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); order != 0 {
			return order
		}

		return strings.Compare(a.Name, b.Name)
	})

	return entries
}

// The bits of a mode, as stat has it, that say what an entry is.
const (
	modeType    = 0o170000
	modeDir     = 0o040000
	modeSymlink = 0o120000
)

// entryOf is the entry a line of listScript's first half says, if it says
// one.
func entryOf(line string) (Entry, bool) {
	fields := strings.SplitN(line, " ", 4)
	if len(fields) != 4 || len(fields[3]) == 0 {
		return Entry{}, false
	}

	mode, modeErr := strconv.ParseUint(fields[0], 16, 32)
	size, sizeErr := strconv.ParseInt(fields[1], 10, 64)
	modified, modifiedErr := strconv.ParseInt(fields[2], 10, 64)

	if modeErr != nil || sizeErr != nil || modifiedErr != nil {
		return Entry{}, false
	}

	return Entry{
		Name:     fields[3],
		Dir:      mode&modeType == modeDir,
		Link:     mode&modeType == modeSymlink,
		Size:     size,
		Modified: time.Unix(modified, 0),
	}, true
}
