package app

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	testify "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/Tarhche/cli/internal/desktop"
	"github.com/Tarhche/cli/internal/dragout"
	"github.com/Tarhche/cli/internal/transfer"
	"github.com/Tarhche/cli/internal/workload/workloadtest"
)

func TestExplorer(t *testing.T) {
	t.Parallel()

	target := desktop.Target{VM: "v-1", Way: desktop.OwnWay}
	modified := time.Now().Add(-2 * time.Hour)

	browse := func(t *testing.T) *viewer {
		t.Helper()

		vm := workloadtest.VM("v-1", "web", false, "running")
		w := open(t, estate{permissions: granted, api: workloadtest.New().
			On(http.MethodGet, "/api/dashboard/my/workload/vms", http.StatusOK, workloadtest.Page(vm)).
			On(http.MethodGet, "/api/dashboard/my/workload/vms/v-1", http.StatusOK, vm)})

		w.copier.On("List", testify.Anything, testify.Anything, target, "/").Return([]transfer.Entry{{Name: "etc", Dir: true, Modified: modified}, {Name: "hosts", Size: 120, Modified: modified}}, nil)
		w.copier.On("List", testify.Anything, testify.Anything, target, "/etc").Return([]transfer.Entry{{Name: "passwd", Size: 900, Modified: modified}}, nil).Once()
		w.copier.On("List", testify.Anything, testify.Anything, target, "/etc").Return([]transfer.Entry{{Name: "notes.txt", Size: 5, Modified: modified}, {Name: "passwd", Size: 900, Modified: modified}}, nil)

		w.press("VMs")
		w.press("web")
		w.press("Files", fluidui.AccessibilityTab)
		w.see("hosts")

		return w
	}

	t.Run("a file is dragged out of the window, and not pressed", func(t *testing.T) {
		t.Parallel()

		w := browse(t)

		var dragged dragout.Item

		w.device.On("DragOut", testify.Anything).Run(func(args testify.Arguments) { dragged, _ = args.Get(0).(dragout.Item) }).Once()
		w.drag("hosts", 200, 40)

		assert.Equal(t, "hosts", dragged.Name)
		assert.False(t, dragged.Dir)
	})

	t.Run("a folder is gone into and out of", func(t *testing.T) {
		t.Parallel()

		w := browse(t)
		w.press("etc")
		w.see("passwd")
		w.press("The folder above")
		w.see("hosts")
	})

	t.Run("files added are copied into the folder shown, which is read again", func(t *testing.T) {
		t.Parallel()

		local := filepath.Join(t.TempDir(), "notes.txt")
		require.NoError(t, os.WriteFile(local, []byte("hello"), 0o600))

		w := browse(t)
		w.press("etc")
		w.see("passwd")
		w.device.On("ChooseFiles", "Copy into /etc").Return([]string{local}, nil).Once()
		w.copier.On("CopyIn", testify.Anything, testify.Anything, testify.MatchedBy(func(r desktop.CopyRequest) bool {
			return r.Target == target && r.Path == "/etc/" && r.LocalPath == local
		})).Run(func(args testify.Arguments) {
			r, _ := args.Get(2).(desktop.CopyRequest)
			r.Progress(5)
		}).Return(nil).Once()
		w.press("Add files")
		w.see("to web:/etc · done")
		w.see("What to do with notes.txt")
	})

	t.Run("nothing is replaced before it is asked about", func(t *testing.T) {
		t.Parallel()

		w := browse(t)
		e := &explorer{s: scope{app: w.app, ctx: w.ctx}, target: target, name: "web", dir: fluidui.NewProperty("/"), entries: func() []transfer.Entry { return []transfer.Entry{{Name: "hosts"}} }, reload: func() {}}

		w.copier.On("CopyIn", testify.Anything, testify.Anything, testify.Anything).Return(nil)

		require.NoError(t, e.dropped("/")([]string{"/home/ada/hosts"}))
		w.see("hosts is in / already, and would be replaced.")
		w.copier.AssertNotCalled(t, "CopyIn", testify.Anything, testify.Anything, testify.Anything)
		w.press("Replace", fluidui.AccessibilityButton)
		w.see("to web:/ · done")
	})

	t.Run("a file chosen is saved under a name nothing has", func(t *testing.T) {
		t.Parallel()

		folder := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(folder, "hosts"), nil, 0o600))

		w := browse(t)
		saved := filepath.Join(folder, "hosts (2)")
		w.device.On("ChooseFolder", "Save hosts to").Return(folder, nil).Once()
		w.copier.On("CopyOut", testify.Anything, testify.Anything, testify.MatchedBy(func(r desktop.CopyRequest) bool { return r.Path == "/hosts" && r.LocalPath == saved })).Return(nil).Once()
		w.press("hosts")
		w.press("Save to this device…")
		w.did()
	})

	t.Run("why something could not be copied is said until it is put away", func(t *testing.T) {
		t.Parallel()

		w := browse(t)
		w.device.On("ChooseFolder", testify.Anything).Return(t.TempDir(), nil)
		w.copier.On("CopyOut", testify.Anything, testify.Anything, testify.Anything).Return(errors.New("the disk is full"))
		w.choose("What to do with etc", "Save to this device…")
		w.see("The disk is full")
		w.press("Cancel")
		w.gone("The disk is full")
	})

	t.Run("where nothing can be dragged nothing speaks of it", func(t *testing.T) {
		t.Parallel()

		vm := workloadtest.VM("v-1", "web", false, "running")
		w := open(t, estate{handheld: true, size: phoneSize, permissions: granted, api: workloadtest.New().
			On(http.MethodGet, vmsPath, http.StatusOK, workloadtest.Page(vm)).On(http.MethodGet, vmsPath+"/v-1", http.StatusOK, vm)})
		w.copier.On("List", testify.Anything, testify.Anything, target, "/").Return([]transfer.Entry{}, nil)
		w.press("Navigation")
		w.press("VMs")
		w.press("web")
		w.press("Files", fluidui.AccessibilityTab)
		w.see("This folder is empty")
		assert.False(t, w.mentions("Drop"))
		assert.False(t, w.mentions("drag"))
	})
}

func TestStepsOf(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []fluidui.PathStep{{ID: "/", Text: "/"}}, stepsOf("/"))
	assert.Equal(t, []fluidui.PathStep{{ID: "/", Text: "/"}, {ID: "/etc", Text: "etc"}, {ID: "/etc/ssh", Text: "ssh"}}, stepsOf("/etc/ssh"))
}

func TestFreePath(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()
	assert.Equal(t, filepath.Join(folder, "a.txt"), freePath(folder, "a.txt"))

	for _, name := range []string{"a.txt", "a (2).txt"} {
		require.NoError(t, os.WriteFile(filepath.Join(folder, name), nil, 0o600))
	}

	assert.Equal(t, filepath.Join(folder, "a (3).txt"), freePath(folder, "a.txt"))
}
