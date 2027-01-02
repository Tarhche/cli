package app

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	testify "github.com/stretchr/testify/mock"

	"github.com/Tarhche/cli/internal/auth"
)

func TestLogin(t *testing.T) {
	t.Parallel()

	t.Run("a password signs in, and the app is what one may see", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{signedOut: true, permissions: granted})
		w.see("Sign in with browser")

		w.authenticator.On("LoginWithPassword", testify.Anything, testify.Anything, "ada", "secret").Run(func(testify.Arguments) {
			w.authenticator.ExpectedCalls = w.authenticator.ExpectedCalls[1:]
			w.authenticator.On("Status", testify.Anything, testify.Anything).Return(auth.Status{LoggedIn: true, Method: "password", Subject: "u-1"}, nil)
		}).Return(nil).Once()

		w.write("Username or email", "ada")
		w.write("Password", "secret")
		w.press("Sign in")

		w.see("Containers")
		w.see("Account: Ada Example")
	})

	t.Run("a phone's app is upgraded by its store", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{signedOut: true, handheld: true, size: phoneSize})
		w.see("Sign in with browser")
		assert.False(t, w.mentions("updates"))

		w = open(t, estate{handheld: true, size: phoneSize, permissions: granted})
		assert.NotContains(t, w.offers("Account: Ada Example"), "Check for updates…")
	})

	t.Run("why it is refused is said", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{signedOut: true})
		w.authenticator.On("LoginWithPassword", testify.Anything, testify.Anything, "ada", "wrong").Return(errors.New("identity or password is wrong"))

		w.write("Username or email", "ada")
		w.write("Password", "wrong")
		w.press("Sign in")

		w.see("Signing in failed: identity or password is wrong")
	})

	t.Run("waiting for the browser can be called off", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{signedOut: true})
		w.authenticator.On("LoginWithBrowser", testify.Anything, testify.Anything).Run(func(args testify.Arguments) {
			ctx, _ := args.Get(0).(context.Context)
			<-ctx.Done()
		}).Return(context.Canceled)

		w.press("Sign in with browser")
		w.see("Waiting for your browser…")
		w.press("Cancel")
		w.see("Sign in with browser")
	})
}
