package app

import (
	"context"
	"slices"
	"time"

	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/Tarhche/cli/internal/desktop"
	"github.com/Tarhche/cli/internal/workload"
)

// guestOwner is whose what the code runner runs for somebody who is not
// signed in is.
const guestOwner = "guest"

// lastWidth is how wide the last column of a listing of the workload is.
const lastWidth = 110

// whose is whose things a listing of the workload shows: one's own, or
// everybody's, and the way they are read.
type whose struct {
	everyone bool
	way      desktop.Way
}

// listedBy is whose things the listing of a view shows: those it asks for,
// one's own when it asks for none, and the others when the session may not
// list them.
func listedBy(v view, may desktop.Listings) whose {
	if may.Everyone && (v.audience == audienceEveryone || !may.Mine) {
		return whose{everyone: true, way: desktop.AnybodysWay}
	}

	return whose{way: desktop.OwnWay}
}

// own reports whether what is of owner is the session's own, as everything
// listed as its own is.
func (w whose) own(s scope, owner string) bool {
	return !w.everyone || s.session.access.Get().abilities.Owns(owner)
}

// said is whose something is, where that is not always oneself.
func (w whose) said(s scope, uuid string, owner *workload.Owner) string {
	if !w.everyone {
		return ""
	}

	return ownerName(s, uuid, owner)
}

// unread titles why the things could not be read.
func (w whose) unread(things string) string {
	if w.everyone {
		return "The " + things + " could not be read"
	}

	return "Your " + things + " could not be read"
}

// none is why there may be nothing, which said says of one's own.
func (w whose) none(said string) string {
	if w.everyone {
		return "Nobody has one."
	}

	return said
}

// headed is the head of a listing's page: its header, and, when the session
// may list both, whether it is of one's own or of everybody's.
func (w whose) headed(s scope, v view, may desktop.Listings, title, description string, actions ...fluidui.Element) []fluidui.Element {
	parts := []fluidui.Element{header(title, description, actions...)}

	if !may.Mine || !may.Everyone {
		return parts
	}

	at := audienceMine
	if w.everyone {
		at = audienceEveryone
	}

	chosen := fluidui.NewProperty(at)
	s.ends(chosen.Watch(func(audience string) {
		v.audience = audience
		s.post(func() { s.replace(v) })
	}))

	return append(parts, choice(chosen,
		option{value: audienceMine, text: listings[audienceMine]},
		option{value: audienceEveryone, text: listings[audienceEveryone]},
	).Padding(0, 0, 12, 0))
}

// last is the last column of a listing: when each thing was made, and whose
// it is instead where they are everybody's, which there is no room for
// beside it. titled names the first.
func (w whose) last(titled string) string {
	if w.everyone {
		return "Owner"
	}

	return titled
}

// lastText is what the last column of a listing says of a thing made at
// created, whose owner is known by uuid, and by more when the estate said it.
func (w whose) lastText(s scope, created time.Time, uuid string, owner *workload.Owner) string {
	if w.everyone {
		return ownerName(s, uuid, owner)
	}

	return ago(created)
}

// ownerName is who something belongs to: oneself, somebody by the name they
// go by, or by as much of their uuid as tells them from another.
func ownerName(s scope, uuid string, owner *workload.Owner) string {
	switch {
	case uuid == guestOwner:
		return "A guest"
	case s.session.access.Get().abilities.Owns(uuid):
		return "You"
	case owner != nil:
		return firstOf(owner.Name, owner.Username, shortUUID(firstOf(owner.UUID, uuid)))
	default:
		return shortUUID(uuid)
	}
}

// ownerText is whose something is where it is somebody else's, after
// prefix.
func ownerText(s scope, uuid string, owner *workload.Owner, prefix string) string {
	if len(uuid) == 0 || s.session.access.Get().abilities.Owns(uuid) {
		return ""
	}

	return prefixed(prefix, ownerName(s, uuid, owner))
}

// shortUUID is as much of a uuid as tells it from another.
func shortUUID(uuid string) string {
	return uuid[:min(len(uuid), 8)]
}

// vmsOf reads the VMs to choose one among, one's own or everybody's, Docker
// VMs alone when docker says so. One's own are read as anybody's, and the
// others left out, by whoever may list those alone.
func vmsOf(s scope, everyone, docker bool) func(ctx context.Context) ([]workload.VMManifest, error) {
	may := s.session.access.Get().abilities
	way := may.VMs.Of(everyone)

	return ask(s.app, way, func(ctx context.Context, c *workload.Client) ([]workload.VMManifest, error) {
		list := c.VMs
		if docker {
			list = c.DockerVMs
		}

		all, err := list(ctx)
		if everyone || way == desktop.OwnWay {
			return all, err
		}

		return slices.DeleteFunc(all, func(vm workload.VMManifest) bool { return !may.Owns(vm.Metadata.OwnerUUID) }), err
	})
}
