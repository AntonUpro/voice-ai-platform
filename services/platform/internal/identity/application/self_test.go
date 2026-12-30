package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
)

type profileLookup func(context.Context, string) (application.Profile, error)

func (lookup profileLookup) ByUserID(ctx context.Context, id string) (application.Profile, error) {
	return lookup(ctx, id)
}

func TestSelfRequiresUser(t *testing.T) {
	profiles := profileLookup(func(context.Context, string) (application.Profile, error) {
		t.Fatal("looked up a profile without a user")
		return application.Profile{}, nil
	})
	if _, err := application.Self(t.Context(), profiles, ""); !errors.Is(err, application.ErrProfileNotFound) {
		t.Fatal(err)
	}
}

func TestSelfDiscardsPartialProfile(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	profiles := profileLookup(func(ctx context.Context, id string) (application.Profile, error) {
		if id != "user" {
			t.Fatalf("unexpected user %q", id)
		}
		return application.Profile{Name: "Solo"}, ctx.Err()
	})
	p, err := application.Self(ctx, profiles, "user")
	if !errors.Is(err, context.Canceled) || p.Name != "" {
		t.Fatalf("got %+v, %v", p, err)
	}
}
