package file

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/Tarhche/cli/internal/api"
)

// downloadRoute is where a file's bytes are served, to anybody.
const downloadRoute = "/files/"

// Open opens the file of uuid whole, a video the API converted as an MPEG
// transport stream of its largest resolution.
func Open(ctx context.Context, client *api.Client, uuid string) (io.ReadCloser, error) {
	return openWhole(uuid, func(query url.Values) (io.ReadCloser, error) {
		return serve(ctx, client, uuid, query)
	})
}

// serve opens the file of uuid as it is served for query.
func serve(ctx context.Context, client *api.Client, uuid string, query url.Values) (io.ReadCloser, error) {
	request, err := client.NewRequest(ctx, http.MethodGet, downloadRoute+uuid, query, nil, "")
	if err != nil {
		return nil, err
	}

	request.Header.Set("Accept", "*/*")

	response, err := client.Send(request)
	if err != nil {
		return nil, err
	}

	return response.Body, nil
}

// Save writes content, of total bytes when that is known, to the file at
// path, telling progress, which may be nil, how much of it was written, and
// leaves no file behind when it cannot write all of it.
func Save(path string, content io.Reader, total int64, progress Progress) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}

	if _, err := io.Copy(file, &told{reader: content, total: total, progress: progress}); err != nil {
		return errors.Join(fmt.Errorf("writing %s: %w", path, err), file.Close(), os.Remove(path))
	}

	return file.Close()
}

// IsVideo reports whether a file of mimeType is one the API converts, which
// is downloaded as an MPEG transport stream whatever it was uploaded as.
func IsVideo(mimeType string) bool {
	return strings.HasPrefix(mimeType, "video/")
}
