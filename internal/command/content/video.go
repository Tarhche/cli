package content

import (
	"bufio"
	"bytes"
	"io"
	"net/url"
	"strings"
)

// playlistHead is what a playlist starts with.
const playlistHead = "#EXTM3U\n"

// opener opens a file as query asks for it: as it is served when it asks for
// nothing, and a resolution of a video, or a segment of one, otherwise.
type opener func(query url.Values) (io.ReadCloser, error)

// openWhole opens the file of uuid whole. A video the API converted is served
// as a playlist of its resolutions, the smallest first, each a playlist of
// its segments: it is opened as the segments of its largest one after
// another, which is what a player plays, an MPEG transport stream.
func openWhole(uuid string, open opener) (io.ReadCloser, error) {
	served, err := open(nil)
	if err != nil {
		return nil, err
	}

	buffered := bufio.NewReader(served)
	if head, _ := buffered.Peek(len(playlistHead)); string(head) != playlistHead {
		return readCloser{Reader: buffered, Closer: served}, nil
	}

	playlist, err := readAll(readCloser{Reader: buffered, Closer: served})
	if err != nil {
		return nil, err
	}

	resolutions := listedIn(playlist, uuid)
	if len(resolutions) == 0 {
		return io.NopCloser(bytes.NewReader(playlist)), nil
	}

	largest, err := open(resolutions[len(resolutions)-1])
	if err != nil {
		return nil, err
	}

	playlist, err = readAll(largest)
	if err != nil {
		return nil, err
	}

	return &segments{open: open, left: listedIn(playlist, uuid)}, nil
}

// listedIn are what a playlist of the file of uuid lists, each as the query
// the file is asked for it by; none for a playlist of anything else, such as
// one that was uploaded.
func listedIn(playlist []byte, uuid string) []url.Values {
	var listed []url.Values

	for line := range strings.Lines(string(playlist)) {
		query, ofFile := strings.CutPrefix(strings.TrimSpace(line), uuid+"?")
		if !ofFile {
			continue
		}

		if values, err := url.ParseQuery(query); err == nil {
			listed = append(listed, values)
		}
	}

	return listed
}

// segments are the segments of a video read one after another, each opened
// once the one before it was read.
type segments struct {
	open    opener
	left    []url.Values
	current io.ReadCloser
}

func (s *segments) Read(p []byte) (int, error) {
	for {
		if s.current == nil {
			if len(s.left) == 0 {
				return 0, io.EOF
			}

			current, err := s.open(s.left[0])
			if err != nil {
				return 0, err
			}

			s.current, s.left = current, s.left[1:]
		}

		n, err := s.current.Read(p)
		if err != io.EOF {
			return n, err
		}

		if err := s.Close(); err != nil || n > 0 {
			return n, err
		}
	}
}

// Close closes the segment being read, if any is.
func (s *segments) Close() error {
	if s.current == nil {
		return nil
	}

	current := s.current
	s.current = nil

	return current.Close()
}

// readCloser reads from one and closes another.
type readCloser struct {
	io.Reader
	io.Closer
}

// readAll is all of content, which it closes.
func readAll(content io.ReadCloser) ([]byte, error) {
	defer func() { _ = content.Close() }()

	return io.ReadAll(content)
}
