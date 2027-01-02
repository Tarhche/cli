package desktop

import (
	"bytes"
	"encoding/json"
	"maps"
	"net/http"

	"github.com/Tarhche/cli/internal/access"
	"github.com/Tarhche/cli/internal/resource"
)

// operation is one of the things a resource may be asked.
type operation = resource.Operation

const (
	operationList      = resource.OperationList
	operationGet       = resource.OperationGet
	operationCreate    = resource.OperationCreate
	operationUpdate    = resource.OperationUpdate
	operationDelete    = resource.OperationDelete
	operationRevisions = resource.OperationRevisions
)

// methods are what each operation is asked with.
var methods = map[operation]string{
	operationList:      http.MethodGet,
	operationGet:       http.MethodGet,
	operationCreate:    http.MethodPost,
	operationUpdate:    http.MethodPut,
	operationDelete:    http.MethodDelete,
	operationRevisions: http.MethodGet,
}

// methodOf is what an action is asked with: its method, POST when it names
// none.
func methodOf(a resource.Action) string {
	if len(a.Method) == 0 {
		return http.MethodPost
	}

	return a.Method
}

// routeOf is the path op is served at: for one's own things unless
// everybody's are asked for or one's own are not served, for everybody's
// otherwise; empty when op is not served that way.
func routeOf(d resource.Definition, op operation, everyone bool) string {
	path, _, _ := d.Route(op, everyone)

	return path
}

// audiencesOf are the audiences of a resource the app lists that a session
// may list, one's own first.
func audiencesOf(d resource.Definition, may access.Access) []string {
	audiences := []string{}

	for _, audience := range d.AppAudiences() {
		if list := d.PathsOf(audience).List; len(list) > 0 && may.Allows(methods[operationList], list, nil) {
			audiences = append(audiences, string(audience))
		}
	}

	return audiences
}

// listsSpam reports whether a session may list what was taken for spam of a
// resource.
func listsSpam(d resource.Definition, may access.Access) bool {
	return len(d.Spam) > 0 && may.Allows(methods[operationList], d.Spam, nil)
}

// keyed reports whether an action is asked of one thing of its resource,
// which its route names the key of, rather than of the resource.
func keyed(d resource.Definition, a resource.Action) bool {
	return len(d.BodyKey(a.Path, d.Key)) < len(d.Key)
}

// filtersOf are the filters the listings of a resource take, as the app
// offers them.
func filtersOf(d resource.Definition) []ResourceFilter {
	filters := make([]ResourceFilter, len(d.Filters))

	for i, filter := range d.Filters {
		audiences := make([]string, len(filter.Audiences))
		for j, audience := range filter.Audiences {
			audiences[j] = string(audience)
		}

		filters[i] = ResourceFilter{
			Name:        filter.Name,
			Description: filter.Description,
			Values:      append([]string{}, filter.Values...),
			Moment:      filter.Moment,
			Audiences:   audiences,
		}
	}

	return filters
}

// chosenAction is the action of that name asked of everybody's things, or of
// one's own: what is only asked of one's own is not of anybody else's.
func chosenAction(d resource.Definition, name string, everyone bool) (resource.Action, bool) {
	for _, a := range d.Actions {
		if a.Name == name && a.Mine != everyone {
			return a, true
		}
	}

	return resource.Action{}, false
}

// permits reports whether a session that may do what may says holds what p
// takes on what row is of: nothing, when there is no p.
func permits(p *resource.Permit, may access.Access, row any) bool {
	if p == nil {
		return true
	}

	said, _ := row.(map[string]any)
	record, _ := said[p.Record].(string)
	owner, _ := said[p.Owner].(string)

	return may.On(p.Permission, record) || may.Owns(owner) && may.On(p.Own(), record)
}

// permitsSome reports whether the session holds what p takes on anything at
// all.
func permitsSome(p *resource.Permit, may access.Access) bool {
	return p == nil || may.Somewhere(p.Permission) || may.Somewhere(p.Own())
}

// withDefaults is body with the defaults it does not say itself.
func withDefaults(body, defaults map[string]any) map[string]any {
	for field, value := range defaults {
		if _, said := body[field]; !said {
			body[field] = value
		}
	}

	return body
}

// requestBody is what a request carries of fields: nothing for none.
func requestBody(fields map[string]any) any {
	if len(fields) == 0 {
		return nil
	}

	return fields
}

// decodeJSON is JSON content as a value, its numbers as they were written,
// so that a template writes 31536000 rather than 3.1536e+07; nothing at
// all is null.
func decodeJSON(content []byte) (any, error) {
	if len(bytes.TrimSpace(content)) == 0 {
		return nil, nil
	}

	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()

	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}

	return value, nil
}

// decodeItems are the items of a page as decodeJSON reads each: they are
// JSON, since the page they are on was read whole.
func decodeItems(raws []json.RawMessage) []any {
	items := make([]any, len(raws))
	for i, raw := range raws {
		items[i], _ = decodeJSON(raw)
	}

	return items
}

// cloned is fields, which may be nil, as a map of its own.
func cloned(fields map[string]any) map[string]any {
	if fields == nil {
		return make(map[string]any)
	}

	return maps.Clone(fields)
}
