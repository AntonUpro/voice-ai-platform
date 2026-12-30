// Package application defines Identity operations in Platform.
package application

import (
	"context"
	"errors"
)

var ErrProfileNotFound = errors.New("profile not found")

type Membership struct {
	OrganizationID string
	Role           string
}

type Profile struct {
	Name        string
	Email       string
	Memberships []Membership
}

type ProfileRepository interface {
	// ByUserID includes all memberships ordered by organization ID.
	// An existing user with no memberships still has a profile.
	ByUserID(ctx context.Context, userID string) (Profile, error)
}

// Self takes the verified user ID from Platform, never an ID supplied by a client.
func Self(ctx context.Context, profiles ProfileRepository, userID string) (Profile, error) {
	if userID == "" {
		return Profile{}, ErrProfileNotFound
	}
	profile, err := profiles.ByUserID(ctx, userID)
	if err != nil {
		return Profile{}, err
	}
	return profile, nil
}
