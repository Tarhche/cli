package resource

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tarhche/cli/internal/formatter"
)

// written is what a template writes of a row.
func written(t *testing.T, format string, row map[string]any) string {
	t.Helper()

	parsed, err := formatter.Parse(format)
	require.NoError(t, err)

	var out strings.Builder
	require.NoError(t, parsed.Execute(&out, row))

	return out.String()
}

// pathOf is where the link of that name of a resource leads for a row.
func pathOf(t *testing.T, resource, link string, row map[string]any) string {
	t.Helper()

	d, found := Lookup(resource)
	require.True(t, found)

	for _, l := range d.App.Links {
		if l.Name == link {
			return written(t, l.Path, row)
		}
	}

	require.Fail(t, "no such link", link)

	return ""
}

func TestOpenThePage(t *testing.T) {
	t.Parallel()

	now := time.Now()
	yesterday, tomorrow := now.Add(-24*time.Hour).Format(time.RFC3339), now.Add(24*time.Hour).Format(time.RFC3339)

	tests := []struct {
		name        string
		pattern     string
		publishedAt string
		want        string
	}{
		{name: "a published page", pattern: "/blog/hello", publishedAt: yesterday, want: "/en/blog/hello"},
		{name: "a page published just now", pattern: "/about", publishedAt: now.Format(time.RFC3339), want: "/en/about"},
		{name: "the home page", pattern: "/", publishedAt: yesterday, want: "/en"},
		{name: "a page published later", pattern: "/blog/hello", publishedAt: tomorrow},
		{name: "a draft", pattern: "/blog/hello"},
		{name: "a page of any segment", pattern: "/blog/*", publishedAt: yesterday},
		{name: "a page of any path", pattern: "/blog/**", publishedAt: yesterday},
		{name: "a page of any character", pattern: "/blog/v?", publishedAt: yesterday},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.want, pathOf(t, "page", "Open the page", map[string]any{
				"pattern": test.pattern, "published_at": test.publishedAt, "language": map[string]any{"code": "en"},
			}))
		})
	}
}

func TestViewBookmark(t *testing.T) {
	t.Parallel()

	for path, want := range map[string]string{"/blog/hello": "/fa/blog/hello", "/": "/fa", "": ""} {
		t.Run("of a page at "+path, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, want, pathOf(t, "bookmark", "View bookmark", map[string]any{"path": path, "language_code": "fa"}))
		})
	}
}

func TestLastDefault(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		row  map[string]any
		want string
	}{
		{name: "the default in its one language", row: map[string]any{"is_default": true, "versions": 1}, want: "true"},
		{name: "the default in one of its languages", row: map[string]any{"is_default": true, "versions": 2}},
		{name: "another in its one language", row: map[string]any{"is_default": false, "versions": 1}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, test.want, written(t, lastDefault, test.row))
		})
	}
}

func TestSpamActions(t *testing.T) {
	t.Parallel()

	actions := spamActions("comments", "/comments/{uuid}")
	require.Len(t, actions, 2)

	spam, notSpam := actions[0], actions[1]

	assert.Equal(t, "/comments/{uuid}/spam", spam.Path)
	assert.Equal(t, "true", written(t, spam.When, map[string]any{}))
	assert.Empty(t, written(t, spam.When, map[string]any{"spam": true}))

	assert.Equal(t, "/comments/{uuid}/not-spam", notSpam.Path)
	assert.Empty(t, written(t, notSpam.When, map[string]any{}))
	assert.Equal(t, "true", written(t, notSpam.When, map[string]any{"spam": true}))
}
