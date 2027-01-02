package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
)

func TestActions(t *testing.T) {
	t.Parallel()

	done := ""
	actions := offered(
		action{title: "Open", do: func() { done += "opened" }},
		action{title: "Start", do: when(false, func() { done += "started" })},
		action{title: "Delete", severe: true, do: when(true, func() { done += "deleted" })},
	)

	assert.Len(t, actions, 2, "what may not be done is not offered")

	options := optionsOf(actions)
	assert.Equal(t, []string{"Open", "Delete"}, []string{options[0].Label, options[1].Label})
	assert.Equal(t, fluidui.Destructive, options[1].Variant)

	doing(actions)("Delete")
	doing(actions)("Start")
	assert.Equal(t, "deleted", done)
}
