package app

import (
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	testify "github.com/stretchr/testify/mock"
	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/Tarhche/cli/internal/desktop"
	desktopmock "github.com/Tarhche/cli/internal/desktop/mock"
	"github.com/Tarhche/cli/internal/workload"
	"github.com/Tarhche/cli/internal/workload/workloadtest"
)

// openVM opens the page of a VM that runs, at one of its tabs.
func openVM(t *testing.T, tab string, api *workloadtest.API) *viewer {
	t.Helper()

	vm := workloadtest.VM("v-1", "shop", true, "running")
	w := open(t, estate{permissions: granted, api: api.On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page(vm)).On(http.MethodGet, vmsPath+"/v-1", http.StatusOK, vm)})
	w.press("VMs")
	w.press("shop")
	w.press(tab, fluidui.AccessibilityTab)

	return w
}

func TestLogsPanel(t *testing.T) {
	t.Parallel()

	const logsPath = vmsPath + "/v-1/logs"

	t.Run("the last page is read, and the one before it when it is asked for", func(t *testing.T) {
		t.Parallel()

		w := openVM(t, "Logs", workloadtest.New().
			On(http.MethodGet, logsPath, http.StatusOK, workloadtest.Object{"items": logLines(3, 2), "next": "before-3"}).
			On(http.MethodGet, logsPath, http.StatusOK, workloadtest.Object{"items": logLines(1, 2), "next": ""}))
		w.reads("line 4")
		assert.Empty(t, w.sent(http.MethodGet, logsPath).Query.Get("before"))

		w.press("Read older lines")
		w.reads("line 1")
		assert.Equal(t, "before-3", w.sent(http.MethodGet, logsPath).Query.Get("before"))
		w.gone("Read older lines")

		var copied string

		w.device.On("Copy", testify.Anything).Run(func(args testify.Arguments) { copied = args.String(0) }).Once()
		w.press("Copy the lines read")
		assert.Regexp(t, `(?s)line 1.*line 2.*line 3.*line 4`, copied)
	})

	t.Run("what was written since is read from the last line on", func(t *testing.T) {
		t.Parallel()

		w := openVM(t, "Logs", workloadtest.New().
			On(http.MethodGet, logsPath, http.StatusOK, workloadtest.Object{"items": logLines(1, 2)}).
			On(http.MethodGet, logsPath, http.StatusOK, workloadtest.Object{"items": logLines(2, 2)}))
		w.reads("line 2")
		w.press("Read on")
		w.reads("line 3")
		assert.NotEmpty(t, w.sent(http.MethodGet, logsPath).Query.Get("from"))
	})

	t.Run("nothing written is said", func(t *testing.T) {
		t.Parallel()

		w := openVM(t, "Logs", workloadtest.New().On(http.MethodGet, logsPath, http.StatusOK, workloadtest.Object{"items": []workload.LogLine{}}))
		w.see("Nothing was written yet.")
	})

	t.Run("why it could not be read is said", func(t *testing.T) {
		t.Parallel()

		w := openVM(t, "Logs", workloadtest.New().On(http.MethodGet, logsPath, http.StatusInternalServerError, nil))
		w.reads("The log could not be read")
	})
}

func TestTerminal(t *testing.T) {
	t.Parallel()

	t.Run("what is typed is heard, and it is opened again once it ended", func(t *testing.T) {
		t.Parallel()

		w := openVM(t, "Overview", workloadtest.New())
		shell, again := desktopmock.NewTerminal(), desktopmock.NewTerminal()
		w.terminals.On("Open", testify.Anything, testify.Anything, testify.MatchedBy(func(r desktop.TerminalRequest) bool {
			return r.Target == desktop.Target{VM: "v-1", Way: desktop.OwnWay} && r.Size.Cols > 40 && r.Size.Rows > 10
		})).Return(shell, nil).Once()
		w.terminals.On("Open", testify.Anything, testify.Anything, testify.Anything).Return(again, nil).Once()

		w.press("Terminal", fluidui.AccessibilityTab)
		w.see("Connected.")
		shell.Say([]byte("welcome"))
		w.until("typing", func() bool {
			w.ui.TextInput("l")

			return len(shell.Input()) > 0
		})

		shell.End(io.EOF)
		w.see("The terminal ended.")
		w.press("Reconnect")
		w.see("Connected.")
		assert.True(t, shell.IsClosed())
	})

	t.Run("a phone types a line and the keys its keyboard has not", func(t *testing.T) {
		t.Parallel()

		vm := workloadtest.VM("v-1", "shop", true, "running")
		w := open(t, estate{handheld: true, size: phoneSize, permissions: granted, api: workloadtest.New().
			On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page(vm)).On(http.MethodGet, vmsPath+"/v-1", http.StatusOK, vm)})
		shell := desktopmock.NewTerminal()
		w.terminals.On("Open", testify.Anything, testify.Anything, testify.Anything).Return(shell, nil)

		w.press("Navigation")
		w.press("VMs")
		w.press("shop")
		w.press("Terminal", fluidui.AccessibilityTab)
		w.see("Connected.")
		w.write("What to type", "uname")
		w.press("Enter")
		w.write("What to type", "ls /et")
		w.press("Tab", fluidui.AccessibilityButton)
		w.press("Control C")
		w.until("everything typed", func() bool { return shell.Input() == "uname\rls /et\t\x03" })
	})

	t.Run("why it could not be opened is said", func(t *testing.T) {
		t.Parallel()

		w := openVM(t, "Overview", workloadtest.New())
		w.terminals.On("Open", testify.Anything, testify.Anything, testify.Anything).Return(nil, errors.New("the node is unreachable"))
		w.press("Terminal", fluidui.AccessibilityTab)
		w.see("The terminal could not be opened: The node is unreachable")
	})
}

func TestEndText(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "ended", endText(io.EOF))
	assert.Contains(t, endText(errors.New("the connection was lost")), "the connection was lost")

	kept := newChunks()
	kept.push("a")
	kept.push("b")
	assert.Equal(t, "ab", string(kept.take()))
	assert.Empty(t, kept.take())
}

func TestVMStats(t *testing.T) {
	t.Parallel()

	w := openVM(t, "Stats", workloadtest.New().On(http.MethodGet, vmsPath+"/v-1/usage", http.StatusOK, workloadtest.Object{
		"step": 60, "points": []workloadtest.Object{{"at": time.Now().UTC(), "cpu_percent": 30, "memory_used": 256 << 20, "memory_limit": 512 << 20}},
	}))
	w.see("The last hour")
	w.reads("at most 30.0%")
}
