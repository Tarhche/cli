package desktop

import (
	"context"
	"net/http"
	"strings"

	"github.com/Tarhche/cli/internal/file"
	"github.com/Tarhche/cli/internal/workload"
)

// The roots of the workload's routes: one's own things are read and acted
// on under mine, and created under everyone's.
const (
	mineRoot     = "/api/dashboard/my/workload"
	everyoneRoot = "/api/dashboard/workload"
)

// route is one of the workload's routes: its method, and its path, which
// names what it is asked of in braces, as package access matches it.
type route struct {
	method string
	path   string
}

// The routes package workload asks, which what the session may do is read
// off.
var (
	vmsRoute          = route{http.MethodGet, mine("vms")}
	vmRoute           = route{http.MethodGet, mine("vms", "{uuid}")}
	createVMRoute     = route{http.MethodPost, everyone("vms")}
	startVMRoute      = route{http.MethodPost, mine("vms", "{uuid}", "start")}
	stopVMRoute       = route{http.MethodPost, mine("vms", "{uuid}", "stop")}
	restartVMRoute    = route{http.MethodPost, mine("vms", "{uuid}", "restart")}
	restoreVMRoute    = route{http.MethodPost, mine("vms", "{uuid}", "restore")}
	deleteVMRoute     = route{http.MethodDelete, mine("vms", "{uuid}")}
	vmDependentsRoute = route{http.MethodGet, mine("vms", "{uuid}", "dependents")}
	vmLogsRoute       = route{http.MethodGet, mine("vms", "{uuid}", "logs")}
	vmUsageRoute      = route{http.MethodGet, mine("vms", "{uuid}", "usage")}

	snapshotsRoute       = route{http.MethodGet, mine("snapshots")}
	snapshotRoute        = route{http.MethodGet, mine("snapshots", "{uuid}")}
	createSnapshotRoute  = route{http.MethodPost, mine("vms", "{uuid}", "snapshots")}
	restoreSnapshotRoute = route{http.MethodPost, mine("snapshots", "{uuid}", "vms")}
	renameSnapshotRoute  = route{http.MethodPatch, mine("snapshots", "{uuid}")}
	deleteSnapshotRoute  = route{http.MethodDelete, mine("snapshots", "{uuid}")}

	containersRoute       = route{http.MethodGet, mine("containers")}
	containerRoute        = route{http.MethodGet, mine("vms", "{uuid}", "containers", "{id}")}
	runContainerRoute     = route{http.MethodPost, everyone("containers")}
	startContainerRoute   = route{http.MethodPost, mine("vms", "{uuid}", "containers", "{id}", "start")}
	stopContainerRoute    = route{http.MethodPost, mine("vms", "{uuid}", "containers", "{id}", "stop")}
	restartContainerRoute = route{http.MethodPost, mine("vms", "{uuid}", "containers", "{id}", "restart")}
	deleteContainerRoute  = route{http.MethodDelete, mine("vms", "{uuid}", "containers", "{id}")}
	containerLogsRoute    = route{http.MethodGet, mine("vms", "{uuid}", "containers", "{id}", "logs")}
	containerStatsRoute   = route{http.MethodGet, mine("vms", "{uuid}", "containers", "{id}", "stats")}
	containerUsageRoute   = route{http.MethodGet, mine("vms", "{uuid}", "containers", "{id}", "usage")}

	imagesRoute      = route{http.MethodGet, mine("vms", "{uuid}", "images")}
	pullImageRoute   = route{http.MethodPost, mine("vms", "{uuid}", "images")}
	deleteImageRoute = route{http.MethodDelete, mine("vms", "{uuid}", "images", "{id}")}

	networksRoute          = route{http.MethodGet, mine("vms", "{uuid}", "networks")}
	createNetworkRoute     = route{http.MethodPost, mine("vms", "{uuid}", "networks")}
	deleteNetworkRoute     = route{http.MethodDelete, mine("vms", "{uuid}", "networks", "{id}")}
	networkDependentsRoute = route{http.MethodGet, mine("vms", "{uuid}", "networks", "{id}", "dependents")}

	volumesRoute          = route{http.MethodGet, mine("vms", "{uuid}", "volumes")}
	createVolumeRoute     = route{http.MethodPost, mine("vms", "{uuid}", "volumes")}
	deleteVolumeRoute     = route{http.MethodDelete, mine("vms", "{uuid}", "volumes", "{name}")}
	volumeDependentsRoute = route{http.MethodGet, mine("vms", "{uuid}", "volumes", "{name}", "dependents")}

	stacksRoute       = route{http.MethodGet, mine("stacks")}
	stackRoute        = route{http.MethodGet, mine("stacks", "{uuid}")}
	deployStackRoute  = route{http.MethodPost, everyone("stacks")}
	startStackRoute   = route{http.MethodPost, mine("stacks", "{uuid}", "start")}
	stopStackRoute    = route{http.MethodPost, mine("stacks", "{uuid}", "stop")}
	restartStackRoute = route{http.MethodPost, mine("stacks", "{uuid}", "restart")}
	deleteStackRoute  = route{http.MethodDelete, mine("stacks", "{uuid}")}

	myFilesRoute             = route{http.MethodGet, myFilesPath}
	deleteMyFileRoute        = route{http.MethodDelete, myFilesPath + "/{uuid}"}
	everyonesFilesRoute      = route{http.MethodGet, everyonesFilePath}
	deleteEveryonesFileRoute = route{http.MethodDelete, everyonesFilePath + "/{uuid}"}
	uploadRoute              = route{http.MethodPost, file.UploadRoute}
)

// Workloads is how the app reaches one's own workload: VMs and their
// snapshots, and the containers, images, networks, volumes and stacks of
// Docker VMs.
type Workloads struct {
	workspace *Workspace
}

// NewWorkloads is the workload service of workspace.
func NewWorkloads(workspace *Workspace) *Workloads {
	return &Workloads{workspace: workspace}
}

// Client is a client of one's own workload in the context the app talks to,
// signed in.
func (w *Workloads) Client(ctx context.Context) (*workload.Client, error) {
	client, err := w.workspace.Client(ctx)
	if err != nil {
		return nil, err
	}

	return workload.NewClient(client, workload.Mine), nil
}

// mine is the route of one's own under the workload's.
func mine(segments ...string) string {
	return mineRoot + "/" + strings.Join(segments, "/")
}

// everyone is the route of anybody's under the workload's, which is where
// one's own things are created.
func everyone(segments ...string) string {
	return everyoneRoot + "/" + strings.Join(segments, "/")
}
