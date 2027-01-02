package app

import (
	"context"
	"errors"
	"testing"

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
			w.authenticator.On("Status", testify.Anything, testify.Anything).Return(auth.Status{LoggedIn: true, Method: "password", Subject: me}, nil)
		}).Return(nil).Once()

		w.write("Username or email", "ada")
		w.write("Password", "secret")
		w.press("Sign in")

		w.see("Containers")
		w.see("Account: Ada Example")
	})

	t.Run("a newer release is offered before signing in", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{signedOut: true, version: "0.8.0", upgrader: finding("0.8.0", "0.9.0", "/usr/local/bin/tarhche")})
		w.see("Version 0.8.0")
		w.press("Update to 0.9.0")
		w.see("Tarhche 0.9.0 is available. You have 0.8.0.")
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
