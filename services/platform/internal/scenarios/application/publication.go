package application

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"time"

	"github.com/AntonUpro/voice-ai-platform/internal/dialogue"
	"github.com/AntonUpro/voice-ai-platform/internal/organization"
	identity "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	roles "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/scenarios/domain"
)

// Language is the only one the platform supports so far. A version fixes it so
// that adding languages later cannot change a published scenario.
const Language = "ru"

// Configuration is everything a call needs from a scenario. Titles and editor
// metadata stay outside, so renaming never requires a release.
type Configuration struct {
	Mode, Language string
	Graph          json.RawMessage
	Variables      []dialogue.Variable
	Results        map[string]dialogue.Result
}

type Version struct {
	Configuration
	Number          int32
	GraphID         string
	Author, Comment string
	PublishedAt     time.Time
}

// Configuration returns what a release of this draft would fix. It is false
// while the draft cannot pass validation.
func (d Draft) Configuration() (Configuration, bool) {
	t, _, problem := d.Validate()
	if problem != nil {
		return Configuration{}, false
	}
	variables := d.Variables
	if variables == nil {
		variables = []dialogue.Variable{}
	}
	return Configuration{t.Mode(), Language, d.Graph, variables, t.Results()}, true
}

// HasUnpublishedChanges compares with the current version. Unfinished editor
// text always counts as a change, because the graph behind it is stale.
func (d Draft) HasUnpublishedChanges() bool {
	if d.Published == nil || d.Source != nil {
		return true
	}
	c, ok := d.Configuration()
	if !ok {
		return true
	}
	return !sameJSON(c, d.Published.Configuration)
}

// sameJSON ignores key order and spacing: jsonb reorders keys, while a draft
// that was just saved still has the order it was written in.
func sameJSON(a, b Configuration) bool {
	var x, y any
	da, _ := json.Marshal(a)
	db, _ := json.Marshal(b)
	return json.Unmarshal(da, &x) == nil && json.Unmarshal(db, &y) == nil && reflect.DeepEqual(x, y)
}

// Publish releases the reviewed revision as the next immutable version. A
// repeated confirmation finds nothing new and returns the current version. The
// organization lock held by WithOrganization serializes it with saves.
func (s Service) Publish(ctx context.Context, token, org, id string, revision int32, comment string) (Draft, error) {
	var out Draft
	err := s.Repository.WithOrganization(ctx, token, org, true, func(role roles.Role, d Drafts) error {
		if !role.Allows(roles.EditAgentsAndScenarios) {
			return identity.ErrForbidden
		}
		if !organization.ValidID(id) {
			return ErrNotFound
		}
		comment = strings.TrimSpace(comment)
		if revision <= 0 || !domain.ValidPublicationComment(comment) {
			return ErrInvalid
		}
		draft, err := d.Get(ctx, id)
		if err != nil {
			return err
		}
		if draft.Archived {
			return ErrState
		}
		if draft.Revision != revision {
			return ErrConflict
		}
		if !draft.HasUnpublishedChanges() {
			out = draft
			return nil
		}
		config, ok := draft.Configuration()
		if !ok {
			return ErrInvalid
		}
		out, err = d.PublishWithAudit(ctx, draft, config, comment)
		return err
	})
	return out, err
}

func (s Service) Version(ctx context.Context, token, org, id string, number int32) (Version, error) {
	var out Version
	err := s.Repository.WithOrganization(ctx, token, org, false, func(role roles.Role, d Drafts) error {
		if !role.Allows(roles.ViewDrafts) {
			return identity.ErrForbidden
		}
		if !organization.ValidID(id) || number < 1 {
			return ErrNotFound
		}
		var err error
		out, err = d.Version(ctx, id, number)
		return err
	})
	return out, err
}

func (s Service) Restore(ctx context.Context, token, org, id string, number, revision int32) (Draft, error) {
	var out Draft
	err := s.Repository.WithOrganization(ctx, token, org, true, func(role roles.Role, d Drafts) error {
		if !role.Allows(roles.EditAgentsAndScenarios) {
			return identity.ErrForbidden
		}
		if !organization.ValidID(id) || number < 1 {
			return ErrNotFound
		}
		if revision < 1 {
			return ErrInvalid
		}
		draft, err := d.Get(ctx, id)
		if err != nil {
			return err
		}
		if draft.Archived {
			return ErrState
		}
		if draft.Revision != revision {
			return ErrConflict
		}
		v, err := d.Version(ctx, id, number)
		if err != nil {
			return err
		}
		draft.Graph, draft.Variables, draft.Mode = v.Graph, v.Variables, v.Mode
		// Unfinished text and layout belong to the replaced graph.
		draft.Source, draft.Editor = nil, []byte("{}")
		out, err = d.RestoreWithAudit(ctx, draft, number)
		return err
	})
	return out, err
}
