// Package mock holds test doubles of what the app's window is given: the
// computer it runs on.
package mock

import (
	testify "github.com/stretchr/testify/mock"

	"github.com/Tarhche/cli/internal/dragout"
)

// Host is a computer that does as a test expects.
type Host struct {
	testify.Mock
}

// OpenURL is called as a test expects.
func (m *Host) OpenURL(address string) error {
	return m.Called(address).Error(0)
}

// ChooseFiles is called as a test expects.
func (m *Host) ChooseFiles(title string) ([]string, error) {
	args := m.Called(title)

	paths, _ := args.Get(0).([]string)

	return paths, args.Error(1)
}

// ChooseFolder is called as a test expects.
func (m *Host) ChooseFolder(title string) (string, error) {
	args := m.Called(title)

	return args.String(0), args.Error(1)
}

// Copy is called as a test expects.
func (m *Host) Copy(text string) {
	m.Called(text)
}

// CanDragOut is called as a test expects.
func (m *Host) CanDragOut() bool {
	return m.Called().Bool(0)
}

// DragOut is called as a test expects.
func (m *Host) DragOut(item dragout.Item) {
	m.Called(item)
}

// Handheld is called as a test expects.
func (m *Host) Handheld() bool {
	return m.Called().Bool(0)
}
