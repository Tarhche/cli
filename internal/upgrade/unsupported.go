//go:build nodesktop

package upgrade

import "fmt"

// supported is ErrUnsupported: the image's build is upgraded by pulling a
// newer image.
func supported(Platform) error {
	return fmt.Errorf("%w: pull a newer image of ghcr.io/tarhche/cli instead", ErrUnsupported)
}
