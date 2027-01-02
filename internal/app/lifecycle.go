package app

import (
	"context"
	"fmt"

	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"

	"github.com/Tarhche/cli/internal/desktop"
)

// interruption is what stopping and restarting a kind does, as it is asked
// about.
type interruption struct {
	kind          string
	stop, restart string
}

// What stopping and restarting each kind does.
var (
	interruptsVM = interruption{kind: "VM",
		stop:    "Stop %q? Everything running in it stops with it.",
		restart: "Restart %q? Everything running in it is stopped and started again.",
	}
	interruptsContainer = interruption{kind: "container",
		stop:    "Stop %q? Whatever it is doing is interrupted.",
		restart: "Restart %q? Whatever it is doing is interrupted.",
	}
	interruptsStack = interruption{kind: "stack",
		stop:    "Stop %q? Every container in it is stopped.",
		restart: "Restart %q? Every container in it is restarted.",
	}
)

// lifecycle is how something of the workload is started, stopped and
// restarted.
type lifecycle struct {
	interruption

	name  string
	state string
	may   desktop.KindAbilities

	start, stop, restart func(ctx context.Context) error

	// then follows once one of them was done.
	then func()
}

// actions are what may be asked of it in the state it is in: what
// interrupts it is asked about first.
func (l lifecycle) actions(s scope) []action {
	interrupt := func(verb, question string, do func(ctx context.Context) error) func() {
		return func() {
			s.ask(interrupting(verb, l, question, do))
		}
	}

	return offered(
		action{title: "Start", icon: lucide.Play, do: when(l.may.Start.Open() && canStart(l.state), func() {
			s.act("Starting "+l.name, l.start, l.then)
		})},
		action{title: "Stop", icon: lucide.Square, do: when(l.may.Stop.Open() && canStop(l.state), interrupt("Stop", l.interruption.stop, l.stop))},
		action{title: "Restart", icon: lucide.RotateCw, do: when(l.may.Restart.Open() && canStop(l.state), interrupt("Restart", l.interruption.restart, l.restart))},
	)
}

// interrupting is the question an interruption is asked about with.
func interrupting(verb string, l lifecycle, text string, do func(ctx context.Context) error) question {
	return question{title: verb + " " + l.kind, text: fmt.Sprintf(text, l.name), yes: verb, do: do, then: l.then}
}
