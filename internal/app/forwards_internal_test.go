package app

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	testify "github.com/stretchr/testify/mock"
	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/Tarhche/cli/internal/desktop"
	desktopmock "github.com/Tarhche/cli/internal/desktop/mock"
	"github.com/Tarhche/cli/internal/workload/workloadtest"
)

func TestForwards(t *testing.T) {
	t.Parallel()

	t.Run("a port of a VM is forwarded from its page, and no more", func(t *testing.T) {
		t.Parallel()

		w := openVM(t, "Ports", workloadtest.New())
		forward := desktopmock.NewPortForward("127.0.0.1:50080")
		w.forwarder.On("Forward", testify.Anything, testify.Anything, desktop.ForwardRequest{Target: desktop.Target{VM: "v-1", Way: desktop.OwnWay}, Port: 8080, LocalPort: 9000}).Return(forward, nil).Once()

		w.write("Port on this device", "9000")
		w.press("Forward", fluidui.AccessibilityButton)
		w.see("Port 8080 is forwarded to 127.0.0.1:50080")

		assert.Equal(t, []string{"Open in the browser", "Copy the address", "Stop"}, w.offers("What to do with 127.0.0.1:50080"))
		w.press("Stop", fluidui.AccessibilityMenuItem)
		w.until("the forward stopped", forward.IsStopped)
		w.gone("What to do with 127.0.0.1:50080")
	})

	t.Run("a port of a container is forwarded from their page", func(t *testing.T) {
		t.Parallel()

		w := open(t, estate{permissions: granted, api: workloadtest.New().
			On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page(workloadtest.VM("v-1", "shop", true, "running"))).
			On(http.MethodGet, containersPath, http.StatusOK, workloadtest.Items(workloadtest.Container("c-1", "abc", "proxy", "running", "v-1", "shop")))})
		w.press("Port forwards")
		w.see("Nothing is forwarded")
		w.press("Forward", fluidui.AccessibilityButton)
		w.reads("Choose what to forward a port of.")

		w.press("Of a container")
		w.choose("Container", "proxy in shop")
		w.forwarder.On("Forward", testify.Anything, testify.Anything, desktop.ForwardRequest{Target: desktop.Target{VM: "v-1", Container: "c-1", Way: desktop.OwnWay}, Port: 80}).
			Return(nil, errors.New("nothing listens on it")).Once()
		w.press("Forward", fluidui.AccessibilityButton)
		w.reads("nothing listens on it")
	})

	t.Run("one that stops by itself is told of", func(t *testing.T) {
		t.Parallel()

		w := openVM(t, "Ports", workloadtest.New())
		forward := desktopmock.NewPortForward("127.0.0.1:50080")
		w.forwarder.On("Forward", testify.Anything, testify.Anything, testify.Anything).Return(forward, nil).Once()
		w.press("Forward", fluidui.AccessibilityButton)
		w.see("What to do with 127.0.0.1:50080")
		forward.Fail(errors.New("the VM stopped"))
		w.reads("The forward to 127.0.0.1:50080 stopped")
	})
}

func TestForwardKinds(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []string{forwardVM, forwardContainer}, forwardKinds(allowing("self.workload.vms.index", "self.workload.vms.exec", "self.workload.containers.index").abilities))
	assert.Equal(t, []string{forwardVM}, forwardKinds(allowing("self.workload.vms.index", "self.workload.vms.forward", "self.workload.containers.index").abilities))
	assert.Empty(t, forwardKinds(allowing("self.workload.vms.index").abilities))
	assert.Equal(t, uint16(80), portOf(" 80 "))
	assert.Zero(t, portOf("99999"))
}
