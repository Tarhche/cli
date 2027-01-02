package content

import (
	"net/http"
	"testing"

	"github.com/danceable/console"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDownloadVideo(t *testing.T) {
	t.Parallel()

	// served is an API a file is served by, as what it is asked for by.
	served := func(answers map[string]string) http.Handler {
		return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
			content, found := answers[r.URL.RequestURI()]
			if !found {
				rw.WriteHeader(http.StatusNotFound)

				return
			}

			_, _ = rw.Write([]byte(content))
		})
	}

	resolutions := "#EXTM3U\n" +
		"#EXT-X-STREAM-INF:BANDWIDTH=800000,RESOLUTION=640x360\nf1?resolution=640x360\n" +
		"#EXT-X-STREAM-INF:BANDWIDTH=2800000,RESOLUTION=1280x720\nf1?resolution=1280x720\n"

	largest := "#EXTM3U\n#EXT-X-TARGETDURATION:6\n" +
		"#EXTINF:6.0,\nf1?resolution=1280x720&segment=0\n" +
		"#EXTINF:0.5,\nf1?resolution=1280x720&segment=1\n" +
		"#EXTINF:2.5,\nf1?resolution=1280x720&segment=2\n#EXT-X-ENDLIST\n"

	t.Run("is the segments of its largest resolution, one after another", func(t *testing.T) {
		t.Parallel()

		h := harness(t, served(map[string]string{
			"/files/f1":                               resolutions,
			"/files/f1?resolution=1280x720":           largest,
			"/files/f1?resolution=1280x720&segment=0": "first,",
			"/files/f1?resolution=1280x720&segment=1": "",
			"/files/f1?resolution=1280x720&segment=2": "last",
		}))

		status := h.Run(newDownloadCommand(h.Cli, "tarhche file"), "f1")

		require.Equal(t, console.ExitSuccess, status, h.Err.String())
		assert.Equal(t, "first,last", h.Out.String())
	})

	t.Run("fails when a playlist or a segment of it is not there", func(t *testing.T) {
		t.Parallel()

		for _, answers := range []map[string]string{
			{"/files/f1": resolutions},
			{"/files/f1": resolutions, "/files/f1?resolution=1280x720": largest, "/files/f1?resolution=1280x720&segment=0": "first,"},
		} {
			h := harness(t, served(answers))

			assert.Equal(t, console.ExitFailure, h.Run(newDownloadCommand(h.Cli, "tarhche file"), "f1"))
			assert.NotEmpty(t, h.Err.String())
		}
	})

	t.Run("a playlist that was uploaded is a file as any other", func(t *testing.T) {
		t.Parallel()

		uploaded := "#EXTM3U\n#EXTINF:3,\nsong.mp3\n"
		h := harness(t, served(map[string]string{"/files/f1": uploaded}))

		require.Equal(t, console.ExitSuccess, h.Run(newDownloadCommand(h.Cli, "tarhche file"), "f1"), h.Err.String())
		assert.Equal(t, uploaded, h.Out.String())
	})
}
