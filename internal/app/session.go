package app

import (
	"context"
	"slices"
	"time"

	"github.com/wailsapp/wails/v3/pkg/fluidui"

	accesspkg "github.com/Tarhche/cli/internal/access"
	"github.com/Tarhche/cli/internal/desktop"
)

const (
	// sessionPoll is how often what the session may do is read again: its
	// access token, and what that says, is renewed every few minutes.
	sessionPoll = time.Minute

	// frontPause is how long after a read the window coming to the front
	// reads it again.
	frontPause = 10 * time.Second

	// rulesPoll is how often what the roles say themselves is asked again,
	// while the token says the same: it may change unsaid by it, as what is
	// allowed on single things does.
	rulesPoll = 5 * time.Minute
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

	// again asks for the session to be read again, checks for only what it
	// may do to be, and refusals for that too, since the estate refused what
	// it was thought to allow.
	again    chan struct{}
	checks   chan struct{}
	refusals chan struct{}

	// ruled is when what the roles say was asked last, and doubted says the
	// estate refused something since.
	ruled   time.Time
	doubted bool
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
		refusals: make(chan struct{}, 1),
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
		case <-s.refusals:
			// What refuses may be asked every few seconds: what the roles say
			// is asked once a minute at most for it.
			if s.doubted = true; time.Since(s.ruled) >= sessionPoll {
				s.recheck(ctx)
			}
		}
	}
}

// refresh reads the session again.
func (s *session) refresh() {
	signal(s.again)
}

// fronted reads what the session may do again, as the window comes to the
// front.
func (s *session) fronted() {
	signal(s.checks)
}

// signal asks once for what to is heard for, however often it is asked
// before it is.
func signal(to chan<- struct{}) {
	select {
	case to <- struct{}{}:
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
	s.allow(ctx, nil)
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
// was. What its roles said, when it is known, goes on being so while they
// cannot be read.
func (s *session) allow(ctx context.Context, said []accesspkg.Statement) {
	may, err := s.sessions.Access(ctx)
	if may.Statements == nil {
		may.Statements = said
	}

	var definitions []desktop.ResourceDefinition
	if err == nil {
		definitions, err = s.resources.Definitions(may)
	}

	if err != nil {
		if !s.over(desktop.FailureOf(err)) {
			s.unread(err)
		}

		return
	}

	s.ruled, s.doubted = time.Now(), false
	s.failure.Set("")
	s.access.Set(access{may: may, definitions: definitions, abilities: desktop.NewAbilities(may)})
	s.stage.Set(stageApp)
}

// recheck reads what the session's token says it may do again, and what its
// roles say when that changed, when the estate refused something, or when
// they were not asked for a while.
func (s *session) recheck(ctx context.Context) {
	if !s.status.Get().LoggedIn {
		s.read(ctx)

		return
	}

	granted, err := s.sessions.Permissions(ctx)
	if err != nil {
		s.over(desktop.FailureOf(err))

		return
	}

	was := s.access.Get().may

	// A token that says something else is of roles that do too.
	if !slices.Equal(granted, was.Granted) {
		s.allow(ctx, nil)
	} else if s.doubted || time.Since(s.ruled) >= rulesPoll {
		s.allow(ctx, was.Statements)
	}
}

// over reports whether a failure is a session gone, which the login is
// shown for, saying why when that was told. One the roles do not allow has
// what they say read again.
func (s *session) over(failure desktop.Failure) bool {
	if !failure.LoggedOut {
		if failure.Denied {
			signal(s.refusals)
		}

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
