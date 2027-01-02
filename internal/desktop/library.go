package desktop

import (
	"context"
	"errors"
	"io"
	"net/url"

	"github.com/Tarhche/cli/internal/api"
	"github.com/Tarhche/cli/internal/file"
)

// The library's routes: one's own files, and everybody's, where files are
// uploaded too.
const (
	myFilesPath       = "/api/dashboard/my/files"
	everyonesFilePath = "/api/dashboard/files"

	// subscriptionPath is where the API says what one's subscription allows,
	// and how much of it is used.
	subscriptionPath = "/api/dashboard/profile/subscription"
)

// largestPicture bounds how much of a file is read to show its picture.
const largestPicture = 20 << 20

// ErrTooLarge is a picture too large to be shown.
var ErrTooLarge = errors.New("too large to be shown")

// LibraryFile is a file uploaded to the estate, to be linked to.
type LibraryFile struct {
	UUID     string `json:"uuid"`
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	MimeType string `json:"mimetype"`
}

// UploadLimits are how many files one's subscription lets one keep and how
// large each may be, 0 where it does not say, and how many are kept now.
type UploadLimits struct {
	Held    int
	Max     int
	Largest int64
}

// Full reports whether no more files may be uploaded.
func (l UploadLimits) Full() bool {
	return l.Max > 0 && l.Held >= l.Max
}

// Library is how the app reaches the files uploaded to the estate.
type Library struct {
	workspace *Workspace
}

// NewLibrary is the library of workspace.
func NewLibrary(workspace *Workspace) *Library {
	return &Library{workspace: workspace}
}

// List is a page of one's own files, or of everybody's; the first is 1.
func (l *Library) List(ctx context.Context, everyone bool, page uint) (api.Page[LibraryFile], error) {
	client, err := l.workspace.Client(ctx)
	if err != nil {
		return api.Page[LibraryFile]{}, err
	}

	return api.List[LibraryFile](ctx, client, filesPath(everyone), nil, page)
}

// Delete deletes the file of uuid, one's own or anybody's.
func (l *Library) Delete(ctx context.Context, everyone bool, uuid string) error {
	client, err := l.workspace.Client(ctx)
	if err != nil {
		return err
	}

	return client.Delete(ctx, filesPath(everyone)+"/"+uuid, nil, nil)
}

// Upload uploads the file at path, for as long as ctx lets it, telling
// progress how much of it was sent.
func (l *Library) Upload(ctx context.Context, path string, progress file.Progress) error {
	client, err := l.workspace.Client(ctx)
	if err != nil {
		return err
	}

	_, err = file.Upload(ctx, client.WithTimeout(0), path, progress)

	return err
}

// Download writes f to path, for as long as ctx lets it, telling progress
// how much of it arrived.
func (l *Library) Download(ctx context.Context, f LibraryFile, path string, progress file.Progress) error {
	client, err := l.workspace.Client(ctx)
	if err != nil {
		return err
	}

	content, err := file.Open(ctx, client.WithTimeout(0), f.UUID)
	if err != nil {
		return err
	}

	defer func() { _ = content.Close() }()

	total := f.Size
	if file.IsVideo(f.MimeType) {
		total = 0
	}

	return file.Save(path, content, total, progress)
}

// Picture are the bytes of the file of uuid, to be shown as a picture.
func (l *Library) Picture(ctx context.Context, uuid string) ([]byte, error) {
	client, err := l.workspace.Client(ctx)
	if err != nil {
		return nil, err
	}

	content, err := file.Open(ctx, client, uuid)
	if err != nil {
		return nil, err
	}

	defer func() { _ = content.Close() }()

	read, err := io.ReadAll(io.LimitReader(content, largestPicture+1))

	switch {
	case err != nil:
		return nil, err
	case len(read) > largestPicture:
		return nil, ErrTooLarge
	}

	return read, nil
}

// Address is where the file of uuid is served, to anybody.
func (l *Library) Address(uuid string) (string, error) {
	c, err := l.workspace.Context()
	if err != nil {
		return "", err
	}

	return url.JoinPath(c.API, "files", url.PathEscape(uuid))
}

// Limits are what one's subscription lets one upload.
func (l *Library) Limits(ctx context.Context) (UploadLimits, error) {
	client, err := l.workspace.Client(ctx)
	if err != nil {
		return UploadLimits{}, err
	}

	var mine struct {
		Subscription *struct {
			Quotas struct {
				Uploads struct {
					Max     int   `json:"max"`
					MaxSize int64 `json:"max_size"`
				} `json:"uploads"`
			} `json:"quotas"`
		} `json:"subscription"`
		Usage struct {
			Files int `json:"files"`
		} `json:"usage"`
	}

	if err := client.Get(ctx, subscriptionPath, nil, &mine); err != nil {
		return UploadLimits{}, err
	}

	limits := UploadLimits{Held: mine.Usage.Files}
	if mine.Subscription != nil {
		limits.Max = mine.Subscription.Quotas.Uploads.Max
		limits.Largest = mine.Subscription.Quotas.Uploads.MaxSize
	}

	return limits, nil
}

func filesPath(everyone bool) string {
	if everyone {
		return everyonesFilePath
	}

	return myFilesPath
}
