package access

import (
	"cmp"
	"context"
	"slices"

	"github.com/Tarhche/cli/internal/api"
	"github.com/Tarhche/cli/internal/auth"
	"github.com/Tarhche/cli/internal/workload"
)

// StatementsPath is where the API says what the roles of whoever is signed
// in allow and disallow together, every role in every language it is in.
const StatementsPath = "/api/dashboard/profile/roles"

const (
	// everything is what a statement names to speak of every action, or of
	// every record.
	everything = "*"

	// allow is the effect of a statement that allows; any other disallows.
	allow = "allow"
)

// Statement allows or disallows an action, or every one, on the records it
// names, or on every one.
type Statement struct {
	Effect    string   `json:"effect"`
	Action    string   `json:"action"`
	Resources []string `json:"resources"`
}

// speaksOf reports whether s speaks of permission.
func (s Statement) speaksOf(permission string) bool {
	return s.Action == everything || len(s.Action) > 0 && s.Action == permission
}

// covers reports whether s speaks of permission on record: on none, only
// when it speaks of every record.
func (s Statement) covers(permission, record string) bool {
	return s.speaksOf(permission) && (slices.Contains(s.Resources, everything) || len(record) > 0 && slices.Contains(s.Resources, record))
}

// Access is what a session may do: what its access token says its roles
// allow somewhere, and what they say themselves, which every request is
// decided by. Statements are nil while they could not be read, and the
// token says alone then.
type Access struct {
	// Subject is the uuid of whoever's the session is, empty when its token
	// does not say.
	Subject string

	Granted    Granted
	Statements []Statement
}

// Of is what the session of token may do, as far as the token says.
func Of(token string) Access {
	return Access{Subject: auth.SubjectOf(token), Granted: GrantedBy(token)}
}

// Owns reports whether what is of owner is the session's own.
func (a Access) Owns(owner string) bool {
	return len(owner) > 0 && a.Subject == owner
}

// StatementsOf are the statements of whoever client is signed in as, in an
// order that is the same each time they say the same.
func StatementsOf(ctx context.Context, client *api.Client) ([]Statement, error) {
	var roles struct {
		Statements []Statement `json:"statements"`
	}

	if err := client.Get(ctx, StatementsPath, nil, &roles); err != nil {
		return nil, err
	}

	statements := append([]Statement{}, roles.Statements...)
	slices.SortFunc(statements, func(a, b Statement) int {
		return cmp.Or(cmp.Compare(a.Action, b.Action), cmp.Compare(a.Effect, b.Effect), slices.Compare(a.Resources, b.Resources))
	})

	return statements, nil
}

// On reports whether the roles allow permission on record, as the API
// decides it: never when one statement disallows it, which outweighs every
// one that allows it, and otherwise when one allows it. What is done to no
// one record, a listing or a creation, is asked of the empty one, which only
// a statement on every record speaks of.
func (a Access) On(permission, record string) bool {
	if a.Statements == nil {
		return a.Granted.Has(permission)
	}

	allowed := false

	for _, s := range a.Statements {
		if !s.covers(permission, record) {
			continue
		}

		if s.Effect != allow {
			return false
		}

		allowed = true
	}

	return allowed
}

// Somewhere reports whether the roles allow permission on any record at all:
// one statement allows it, and none disallows it on every record.
func (a Access) Somewhere(permission string) bool {
	if a.Statements == nil {
		return a.Granted.Has(permission)
	}

	allowed := false

	for _, s := range a.Statements {
		switch {
		case !s.speaksOf(permission):
		case s.Effect == allow:
			allowed = true
		case slices.Contains(s.Resources, everything):
			return false
		}
	}

	return allowed
}

// Allows reports whether the API would let the session ask path with method
// and body: on the record the route is decided on, as the path or the body
// names it, and anywhere at all when neither does. A route no session is
// needed for is always allowed.
func (a Access) Allows(method, path string, body map[string]any) bool {
	required := Required(method, path)

	if len(required.Permission) == 0 {
		return true
	}

	record := required.Record
	if len(required.Field) > 0 {
		record, _ = body[required.Field].(string)
	}

	if required.OnRecord && len(record) == 0 {
		return a.Somewhere(required.Permission)
	}

	return a.On(required.Permission, record)
}

// AllowsStream reports whether the roles allow the stream action of the VM
// vm, or of any at all when it is empty, under the permission it is opened by
// as somebody's of audience. An action of no VM's, always.
func (a Access) AllowsStream(action string, audience workload.Audience, vm string) bool {
	permission := StreamPermission(action, audience)

	switch {
	case len(permission) == 0:
		return true
	case len(vm) == 0:
		return a.Somewhere(permission)
	default:
		return a.On(permission, vm)
	}
}
