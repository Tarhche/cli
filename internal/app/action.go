package app

import (
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/lucide"
)

// action is something to do with what a row or a page shows.
type action struct {
	title string
	icon  lucide.Icon

	// severe says it takes something away.
	severe bool

	do func()
}

// offered are the actions there are: what has nothing to do is left out.
func offered(actions ...action) []action {
	var kept []action

	for _, a := range actions {
		if a.do != nil {
			kept = append(kept, a)
		}
	}

	return kept
}

// when is do while it is allowed, nothing otherwise.
func when(allowed bool, do func()) func() {
	if !allowed {
		return nil
	}

	return do
}

// optionsOf are actions as a menu offers them.
func optionsOf(actions []action) []fluidui.SelectOption {
	options := make([]fluidui.SelectOption, len(actions))

	for i, a := range actions {
		options[i] = fluidui.SelectOption{Value: a.title, Label: a.title, Icons: fluidui.IconSlots{Leading: a.icon}}
		if a.severe {
			options[i].Variant = fluidui.Destructive
		}
	}

	return options
}

// menuLine is a line of a menu that only says something. FluidUI makes a menu
// as wide as its widest line is in letters thinner than it draws these in, and
// would cut that one short: a shortcut of no width makes up for it, which it
// leaves more room for than it takes.
func menuLine(text string) fluidui.SelectOption {
	return fluidui.SelectOption{Label: text, Kind: fluidui.MenuLabel, Shortcut: "\u200b"}
}

// doing does the action of a menu that was chosen.
func doing(actions []action) func(string) {
	return func(chosen string) {
		for _, a := range actions {
			if a.title == chosen {
				a.do()

				return
			}
		}
	}
}

// menu is a button that opens what there is to do, nothing when there is
// nothing.
func menu(name string, actions []action) fluidui.Element {
	button := fluidui.NewDropdownMenu("", fluidui.DropdownMenuProps{Variant: fluidui.Ghost, Options: optionsOf(actions), OnAction: doing(actions)}).
		Icon("ellipsis").AccessibleName(name).Size(32, 32).NoShrink()

	if len(actions) == 0 {
		return fluidui.FlexRow().Size(32, 32).NoShrink()
	}

	return button
}
