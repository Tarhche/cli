// Package file is how a file's bytes reach the API and come back from it:
// uploaded as a form streamed from the disk, and downloaded whole, a video
// the API converted as its largest resolution.
package file

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"

	"github.com/Tarhche/cli/internal/api"
)

// UploadRoute is where files are uploaded, a multipart form whose file is
// its "file" field.
const UploadRoute = "/api/dashboard/files"

// Progress is told how many bytes of something arrived, of how many: 0 while
// how many there are is not known.
type Progress func(done, total int64)

// Upload uploads the file at path, telling progress, which may be nil, how
// much of it was sent, and is the uuid it was given.
func Upload(ctx context.Context, client *api.Client, path string, progress Progress) (string, error) {
	form, err := newForm(path, progress)
	if err != nil {
		return "", err
	}

	body, err := form.open()
	if err != nil {
		return "", err
	}

	defer func() { _ = body.Close() }()

	request, err := client.NewRequest(ctx, http.MethodPost, UploadRoute, nil, body, form.contentType)
	if err != nil {
		return "", err
	}

	request.ContentLength = form.length
	request.GetBody = form.open

	response, err := client.Send(request)
	if err != nil {
		return "", err
	}

	defer func() { _ = response.Body.Close() }()

	var uploaded struct {
		UUID string `json:"uuid"`
	}

	if err := json.NewDecoder(response.Body).Decode(&uploaded); err != nil {
		return "", fmt.Errorf("reading the answer: %w", err)
	}

	return uploaded.UUID, nil
}

// form is a multipart form of one file, read from its file each time it is
// sent, so that it is sent again, as it was, once a token is renewed.
type form struct {
	path        string
	head        []byte
	tail        []byte
	contentType string
	length      int64
	progress    Progress
}

// newForm is the form of the file at path, named after its base name.
func newForm(path string, progress Progress) (*form, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}

	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}

	var head bytes.Buffer

	writer := multipart.NewWriter(&head)
	if _, err := writer.CreateFormFile("file", filepath.Base(path)); err != nil {
		return nil, err
	}

	tail := []byte("\r\n--" + writer.Boundary() + "--\r\n")

	return &form{
		path:        path,
		head:        head.Bytes(),
		tail:        tail,
		contentType: writer.FormDataContentType(),
		length:      int64(head.Len()) + info.Size() + int64(len(tail)),
		progress:    progress,
	}, nil
}

// open is the form, from its first byte, its file opened afresh.
func (f *form) open() (io.ReadCloser, error) {
	file, err := os.Open(f.path)
	if err != nil {
		return nil, err
	}

	content := io.MultiReader(bytes.NewReader(f.head), file, bytes.NewReader(f.tail))

	return readCloser{Reader: &told{reader: content, total: f.length, progress: f.progress}, Closer: file}, nil
}

// told reads from reader, telling progress how much it read.
type told struct {
	reader   io.Reader
	done     int64
	total    int64
	progress Progress
}

func (t *told) Read(p []byte) (int, error) {
	n, err := t.reader.Read(p)
	t.done += int64(n)

	if t.progress != nil && n > 0 {
		t.progress(t.done, t.total)
	}

	return n, err
}
