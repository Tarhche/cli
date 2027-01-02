//go:build !nodesktop

package upgrade

import "fmt"

// supported is nil: a release's build upgrades itself, except on an iPhone,
// which installs nothing that an app hands it.
func supported(platform Platform) error {
	if platform.OS == "ios" {
		return fmt.Errorf("%w: iOS lets no app install one, so get the newest where you got this one", ErrUnsupported)
	}

	return nil
}
