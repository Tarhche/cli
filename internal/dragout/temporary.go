//go:build windows || (linux && !android)

package dragout

import (
	"os"
	"path/filepath"
	"slices"
	"sync"
)

// Supported says whether something can be dragged out of a window here.
const Supported = true

// temporaries are the folders what was dropped was fetched to, for the app
// it was dropped on to copy it from: nothing says when it is done.
var temporaries struct {
	sync.Mutex
	folders []string
}

// temporary is where what is called name is fetched to, in a folder of its
// own.
func temporary(name string) (string, error) {
	folder, err := os.MkdirTemp("", "tarhche-drag-*")
	if err != nil {
		return "", err
	}

	temporaries.Lock()
	defer temporaries.Unlock()

	temporaries.folders = append(temporaries.folders, folder)

	return filepath.Join(folder, filepath.Base(name)), nil
}

// Fetched says whether what is at path was fetched for a drop: it was
// dropped back on the window it came from.
func Fetched(path string) bool {
	temporaries.Lock()
	defer temporaries.Unlock()

	return slices.Contains(temporaries.folders, filepath.Dir(path))
}

// Clean removes what was fetched for a drop. It is called as the app quits.
func Clean() {
	temporaries.Lock()
	defer temporaries.Unlock()

	for _, folder := range temporaries.folders {
		_ = os.RemoveAll(folder)
	}

	temporaries.folders = nil
}
