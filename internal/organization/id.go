// Package organization defines the organization ID shared by Platform and Voice Gateway.
package organization

import "regexp"

var canonicalUUID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// ValidID requires PostgreSQL's canonical spelling for exact comparisons across RPCs.
func ValidID(id string) bool {
	return canonicalUUID.MatchString(id)
}
