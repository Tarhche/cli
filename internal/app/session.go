package app

import (
	"context"
	"reflect"
	"time"

	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/Tarhche/cli/internal/desktop"
)

const (
	// sessionPoll is how often what the session may do is read again: its
	// access token, and what that says, is renewed every few minutes.
	sessionPoll = time.Minute

	// frontPause is how long after a read the window coming to the front
	// reads it again.
	frontPause = 10 * time.Second
)

// ending is why the last session of a context ended, as far as was said.
type ending struct {
	context string

	// expired says it ran out, or was signed out of elsewhere, and blocked
	// that the estate refuses the account itself, for reason when it said
	// why.
	expired bool
	blocked bool
	reason  string
}

// stage is what the whole window shows.
type stage int

const (
	// stageReading is before the session was read.
	stageReading stage = iota

	// stageUnread is a session that could not be read.
	stageUnread

	// stageLogin is a context with no session.
	stageLogin

	// stageApp is a session, and what it may do.
	stageApp
)

// session is the session the app has in the context it talks to, what that
// may do, and the contexts there are.
type session struct {
	*app

	status   *fluidui.Property[desktop.Status]
	contexts *fluidui.Property[[]desktop.ContextInfo]
	access   *fluidui.Property[access]
	ended    *fluidui.Property[ending]
	failure  *fluidui.Property[string]
	stage    *fluidui.Property[stage]

	// again asks for the session to be read again, and checks for only what
	// it may do to be.
	again  chan struct{}
	checks chan struct{}
}

func newSession(a *app) *session {
	return &session{
		app:      a,
		status:   fluidui.NewProperty(desktop.Status{}),
		contexts: fluidui.NewProperty([]desktop.ContextInfo(nil)),
		access:   fluidui.NewProperty(access{}),
		ended:    fluidui.NewProperty(ending{}),
		failure:  fluidui.NewProperty(""),
		stage:    fluidui.NewProperty(stageReading),
		again:    make(chan struct{}, 1),
		checks:   make(chan struct{}, 1),
	}
}

// follow reads the session now, again whenever it is asked to, and what it
// may do every so often, until ctx is done.
func (s *session) follow(ctx context.Context) {
	var last time.Time

	s.read(ctx)

	for {
		last = time.Now()

		select {
		case <-ctx.Done():
			return
		case <-s.again:
			s.read(ctx)
		case <-time.After(sessionPoll):
			s.recheck(ctx)
		case <-s.checks:
			if time.Since(last) >= frontPause {
				s.recheck(ctx)
			}
		}
	}
}

// refresh reads the session again.
func (s *session) refresh() {
	select {
	case s.again <- struct{}{}:
	default:
	}
}

// fronted reads what the session may do again, as the window comes to the
// front.
func (s *session) fronted() {
	select {
	case s.checks <- struct{}{}:
	default:
	}
}

// read reads the session, the contexts, and what the session may do.
func (s *session) read(ctx context.Context) {
	contexts, err := s.sessions.Contexts()
	if err != nil {
		s.unread(err)

		return
	}

	s.contexts.Set(contexts)

	status, err := s.sessions.Status(ctx)
	if err != nil {
		s.unread(err)

		return
	}

	if status.Ended || status.Blocked {
		s.ended.Set(ending{context: status.Context.Name, expired: status.Ended, blocked: status.Blocked, reason: status.Reason})
	}

	s.status.Set(status)

	if !status.LoggedIn {
		s.leave()

		return
	}

	s.ended.Set(ending{})
	s.allow(ctx)
}

// unread says why the session could not be read, unless there is one shown
// already.
func (s *session) unread(err error) {
	s.failure.Set(sentence(err.Error()))

	if s.stage.Get() != stageApp {
		s.stage.Set(stageUnread)
	}
}

// allow reads what the session may see and do, and shows the app once it
// was.
func (s *session) allow(ctx context.Context) {
	definitions, err := s.resources.Definitions(ctx)

	var abilities desktop.Abilities
	if err == nil {
		abilities, err = s.workloads.Abilities(ctx)
	}

	if err != nil {
		if !s.over(desktop.FailureOf(err)) {
			s.unread(err)
		}

		return
	}

	s.failure.Set("")
	s.access.Set(access{definitions: definitions, abilities: abilities})
	s.stage.Set(stageApp)
}

// recheck reads what the session's token says it may do again, and what that
// allows when it changed.
func (s *session) recheck(ctx context.Context) {
	status := s.status.Get()
	if !status.LoggedIn {
		s.read(ctx)

		return
	}

	permissions, err := s.sessions.Permissions(ctx)
	if err != nil {
		s.over(desktop.FailureOf(err))

		return
	}

	if reflect.DeepEqual(permissions, status.Permissions) {
		return
	}

	status.Permissions = permissions
	s.status.Set(status)
	s.allow(ctx)
}

// over reports whether a failure is a session gone, which the login is
// shown for, saying why when that was told.
func (s *session) over(failure desktop.Failure) bool {
	if !failure.LoggedOut {
		return false
	}

	if failure.Ended || failure.Blocked {
		s.ended.Set(ending{context: s.status.Get().Context.Name, expired: failure.Ended, blocked: failure.Blocked, reason: failure.Reason})
	}

	s.refresh()

	return true
}

// leave shows the login, and forgets where the app was.
func (s *session) leave() {
	s.stage.Set(stageLogin)
	s.ui.Post(s.places.clear)
}
