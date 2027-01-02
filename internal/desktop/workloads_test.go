package desktop_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Tarhche/cli/internal/desktop"
)

func TestWorkloads(t *testing.T) {
	t.Parallel()

	t.Run("its client reads the workload the way it is asked, signed in", func(t *testing.T) {
		t.Parallel()

		for way, path := range map[desktop.Way]string{
			own:      "/api/dashboard/my/workload/vms/v-1",
			anybodys: "/api/dashboard/workload/vms/v-1",
		} {
			asked := newRecorder(http.StatusOK, `{"kind":"vm","metadata":{"uuid":"v-1"}}`)
			w, _ := newWorkspace(t, asked)

			client, err := desktop.NewWorkloads(w).Client(t.Context(), way)
			require.NoError(t, err)

			vm, err := client.VM(t.Context(), "v-1")

			require.NoError(t, err)
			assert.Equal(t, "v-1", vm.Metadata.UUID)
			assert.Equal(t, path, asked.last(t).Path)
			assert.NotEmpty(t, asked.last(t).Token)
		}
	})

	t.Run("there is none of a context that cannot be read", func(t *testing.T) {
		t.Parallel()

		_, err := desktop.NewWorkloads(brokenWorkspace(t)).Client(t.Context(), own)

		assert.Error(t, err)
	})
}
