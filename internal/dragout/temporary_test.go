//go:build windows || (linux && !android)

package dragout

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTemporary(t *testing.T) {
	t.Parallel()

	first, err := temporary("notes.txt")
	require.NoError(t, err)

	second, err := temporary("notes.txt")
	require.NoError(t, err)

	assert.Equal(t, "notes.txt", filepath.Base(first))
	assert.NotEqual(t, first, second, "two of a name do not meet")
	require.NoError(t, os.WriteFile(first, []byte("hello"), 0o600))

	assert.True(t, Fetched(first), "it is known by whoever it is dropped back on")
	assert.False(t, Fetched(filepath.Join(t.TempDir(), "notes.txt")))

	Clean()

	assert.NoDirExists(t, filepath.Dir(first))
	assert.NoDirExists(t, filepath.Dir(second))
}
