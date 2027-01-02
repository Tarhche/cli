package transfer

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// listed is a directory with one of everything a listing tells apart.
func listed(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	modified := time.Unix(1_700_000_000, 0)

	require.NoError(t, os.Mkdir(filepath.Join(root, "src"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "Read me.md"), []byte("hello"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, ".env.example"), nil, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "two\nlines"), []byte("a"), 0o600))
	require.NoError(t, os.Chtimes(filepath.Join(root, "Read me.md"), modified, modified))
	require.NoError(t, os.Symlink("src", filepath.Join(root, "latest")))
	require.NoError(t, os.Symlink("nowhere", filepath.Join(root, "broken")))

	return root
}

func TestList(t *testing.T) {
	t.Parallel()

	t.Run("what a vm's directory holds, its directories first", func(t *testing.T) {
		t.Parallel()
		needs(t, "sh", "stat")

		entries, err := VM(&localRunner{}).List(t.Context(), listed(t))
		require.NoError(t, err)

		names := make([]string, len(entries))
		for i, entry := range entries {
			names[i] = entry.Name
		}

		assert.Equal(t, []string{"latest", "src", ".env.example", "broken", "Read me.md", "two\nlines"}, names)
		assert.True(t, entries[0].Dir, "a symlink to a directory is opened as one")
		assert.True(t, entries[0].Link)
		assert.True(t, entries[1].Dir)
		assert.False(t, entries[3].Dir)
		assert.Equal(t, int64(5), entries[4].Size)
		assert.True(t, entries[4].Modified.Equal(time.Unix(1_700_000_000, 0)))
	})

	t.Run("nothing of an empty directory", func(t *testing.T) {
		t.Parallel()
		needs(t, "sh", "stat")

		entries, err := VM(&localRunner{}).List(t.Context(), t.TempDir())

		require.NoError(t, err)
		assert.Empty(t, entries)
	})

	t.Run("fails for a directory that is not there", func(t *testing.T) {
		t.Parallel()
		needs(t, "sh")

		_, err := VM(&localRunner{}).List(t.Context(), filepath.Join(t.TempDir(), "missing"))

		assert.Error(t, err)
	})

	t.Run("a container's by its own shell", func(t *testing.T) {
		t.Parallel()

		runner := &scriptedRunner{answer: func(_ []string, _ io.Reader, stdout io.Writer) error {
			_, err := io.WriteString(stdout, "41ed 4096 1700000000 etc\n"+linksMark+"\n")

			return err
		}}

		entries, err := Container(runner, "c1").List(t.Context(), "/")

		require.NoError(t, err)
		require.Len(t, entries, 1)
		assert.Equal(t, "etc", entries[0].Name)
		assert.True(t, entries[0].Dir)
		assert.Equal(t, []string{"docker", "exec", "c1", "sh", "-c", listScript, "sh", "/"}, runner.all()[0])
	})

	// shellless is a container whose image has no shell, whose first process
	// is pid.
	shellless := func(pid string) *scriptedRunner {
		return &scriptedRunner{answer: func(command []string, _ io.Reader, stdout io.Writer) error {
			switch strings.Join(command[:2], " ") {
			case "docker exec":
				return &failure{code: notFound, stderr: "sh: executable file not found"}
			case "docker inspect":
				_, err := io.WriteString(stdout, pid+"\n")

				return err
			}

			_, err := io.WriteString(stdout, "81a4 12 1700000000 app\n"+linksMark+"\n")

			return err
		}}
	}

	t.Run("a container's with no shell through its first process", func(t *testing.T) {
		t.Parallel()

		runner := shellless("42")

		entries, err := Container(runner, "c1").List(t.Context(), "/srv")

		require.NoError(t, err)
		require.Len(t, entries, 1)
		assert.Equal(t, "/proc/42/root/srv", runner.all()[2][4])
	})

	t.Run("none of a container with no shell that does not run", func(t *testing.T) {
		t.Parallel()

		_, err := Container(shellless("0"), "c1").List(t.Context(), "/")

		assert.ErrorIs(t, err, ErrNotRunning)
	})

	t.Run("fails as a container that does not run does", func(t *testing.T) {
		t.Parallel()

		refused := &failure{code: 1, stderr: "container c1 is not running"}
		runner := &scriptedRunner{answer: func([]string, io.Reader, io.Writer) error { return refused }}

		_, err := Container(runner, "c1").List(t.Context(), "/")

		assert.ErrorIs(t, err, refused)
		assert.Len(t, runner.all(), 1)
	})
}

func TestProgress(t *testing.T) {
	t.Parallel()
	needs(t, "sh", "tar")

	from, into := listed(t), t.TempDir()

	var told int64

	tell := func(done int64) {
		assert.Greater(t, done, told)
		told = done
	}

	copied, err := Upload(t.Context(), VM(&localRunner{}), filepath.Join(from, "Read me.md"), into, nil, Options{Progress: tell})
	require.NoError(t, err)
	assert.Equal(t, copied, told)

	told = 0

	copied, err = Download(t.Context(), VM(&localRunner{}), filepath.Join(into, "Read me.md"), t.TempDir(), nil, Options{Progress: tell})
	require.NoError(t, err)
	assert.Equal(t, copied, told)
}
