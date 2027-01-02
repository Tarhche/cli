// Package mock holds testify mocks of the interfaces package apk uses.
package mock

import (
	testify "github.com/stretchr/testify/mock"

	"github.com/Tarhche/cli/internal/apk"
)

var _ apk.Device = (*Device)(nil)

// Device is a phone as a test expects it.
type Device struct {
	testify.Mock
}

// Cache is called as a test expects.
func (m *Device) Cache() (string, error) {
	args := m.Called()

	return args.String(0), args.Error(1)
}

// Identifier is called as a test expects.
func (m *Device) Identifier() (string, error) {
	args := m.Called()

	return args.String(0), args.Error(1)
}

// Open is called as a test expects.
func (m *Device) Open(address string) error {
	return m.Called(address).Error(0)
}
