package desktop

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/Tarhche/cli/internal/workload"
)

// The roots of the workload's routes: one's own things are read and acted
// on under the one, and anybody's under the other, where things are created
// too.
const (
	mineRoot     = "/api/dashboard/my/workload"
	everyoneRoot = "/api/dashboard/workload"
)

// route is one of the workload's routes, which there are two of, one's own
// and anybody's: its method, and the segments of its path under either
// root. The last it holds in braces is what it is asked of, as package
// access matches it.
type route struct {
	method   string
	segments []string
}

func routed(method string, segments ...string) route {
	return route{method: method, segments: segments}
}

// path is where the route is served the way w, asked of the thing of id, or
// of none when it is empty.
func (r route) path(w Way, id string) string {
	root, segments := mineRoot, slices.Clone(r.segments)
	if w == AnybodysWay {
		root = everyoneRoot
	}

	if len(id) > 0 {
		for i, segment := range slices.Backward(segments) {
			if strings.HasPrefix(segment, "{") {
				segments[i] = id

				break
			}
		}
	}

	return root + "/" + strings.Join(segments, "/")
}

// The routes package workload asks, which what the session may do is read
// off.
var (
	listVMs      = routed(http.MethodGet, "vms")
	readVM       = routed(http.MethodGet, "vms", "{uuid}")
	createVM     = routed(http.MethodPost, "vms")
	startVM      = routed(http.MethodPost, "vms", "{uuid}", "start")
	stopVM       = routed(http.MethodPost, "vms", "{uuid}", "stop")
	restartVM    = routed(http.MethodPost, "vms", "{uuid}", "restart")
	restoreVM    = routed(http.MethodPost, "vms", "{uuid}", "restore")
	deleteVM     = routed(http.MethodDelete, "vms", "{uuid}")
	vmDependents = routed(http.MethodGet, "vms", "{uuid}", "dependents")
	vmLogs       = routed(http.MethodGet, "vms", "{uuid}", "logs")
	vmUsage      = routed(http.MethodGet, "vms", "{uuid}", "usage")

	listSnapshots   = routed(http.MethodGet, "snapshots")
	createSnapshot  = routed(http.MethodPost, "vms", "{uuid}", "snapshots")
	restoreSnapshot = routed(http.MethodPost, "snapshots", "{uuid}", "vms")
	renameSnapshot  = routed(http.MethodPatch, "snapshots", "{uuid}")
	deleteSnapshot  = routed(http.MethodDelete, "snapshots", "{uuid}")

	listContainers   = routed(http.MethodGet, "containers")
	readContainer    = routed(http.MethodGet, "vms", "{uuid}", "containers", "{id}")
	runContainer     = routed(http.MethodPost, "containers")
	startContainer   = routed(http.MethodPost, "vms", "{uuid}", "containers", "{id}", "start")
	stopContainer    = routed(http.MethodPost, "vms", "{uuid}", "containers", "{id}", "stop")
	restartContainer = routed(http.MethodPost, "vms", "{uuid}", "containers", "{id}", "restart")
	deleteContainer  = routed(http.MethodDelete, "vms", "{uuid}", "containers", "{id}")
	containerLogs    = routed(http.MethodGet, "vms", "{uuid}", "containers", "{id}", "logs")
	containerStats   = routed(http.MethodGet, "vms", "{uuid}", "containers", "{id}", "stats")
	containerUsage   = routed(http.MethodGet, "vms", "{uuid}", "containers", "{id}", "usage")

	listImages  = routed(http.MethodGet, "vms", "{uuid}", "images")
	pullImage   = routed(http.MethodPost, "vms", "{uuid}", "images")
	deleteImage = routed(http.MethodDelete, "vms", "{uuid}", "images", "{id}")

	listNetworks      = routed(http.MethodGet, "vms", "{uuid}", "networks")
	createNetwork     = routed(http.MethodPost, "vms", "{uuid}", "networks")
	deleteNetwork     = routed(http.MethodDelete, "vms", "{uuid}", "networks", "{id}")
	networkDependents = routed(http.MethodGet, "vms", "{uuid}", "networks", "{id}", "dependents")

	listVolumes      = routed(http.MethodGet, "vms", "{uuid}", "volumes")
	createVolume     = routed(http.MethodPost, "vms", "{uuid}", "volumes")
	deleteVolume     = routed(http.MethodDelete, "vms", "{uuid}", "volumes", "{name}")
	volumeDependents = routed(http.MethodGet, "vms", "{uuid}", "volumes", "{name}", "dependents")

	listStacks   = routed(http.MethodGet, "stacks")
	readStack    = routed(http.MethodGet, "stacks", "{uuid}")
	deployStack  = routed(http.MethodPost, "stacks")
	startStack   = routed(http.MethodPost, "stacks", "{uuid}", "start")
	stopStack    = routed(http.MethodPost, "stacks", "{uuid}", "stop")
	restartStack = routed(http.MethodPost, "stacks", "{uuid}", "restart")
	deleteStack  = routed(http.MethodDelete, "stacks", "{uuid}")
)

// Workloads is how the app reaches the workload, one's own and everybody's:
// VMs and their snapshots, and the containers, images, networks, volumes
// and stacks of Docker VMs.
type Workloads struct {
	workspace *Workspace
}

// NewWorkloads is the workload service of workspace.
func NewWorkloads(workspace *Workspace) *Workloads {
	return &Workloads{workspace: workspace}
}

// Client is a client of the workload in the context the app talks to,
// signed in, asking the way w.
func (w *Workloads) Client(ctx context.Context, way Way) (*workload.Client, error) {
	client, err := w.workspace.Client(ctx)
	if err != nil {
		return nil, err
	}

	return workload.NewClient(client, way.audience()), nil
}
