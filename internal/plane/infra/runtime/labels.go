package runtime

import "time"

const (
	LabelInternal  = "tidefly.internal"
	LabelManaged   = "tidefly-plane.managed"
	LabelServiceID = "tidefly.service-id"
	LabelTrue      = "true"
)

// Owned reports whether Tidefly deployed the resource for a user.
func Owned(labels map[string]string) bool {
	if labels[LabelInternal] == LabelTrue {
		return false
	}
	return labels[LabelServiceID] != "" || labels[LabelManaged] == LabelTrue
}

// Prunable reports whether cleanup may remove the container.
func Prunable(c Container, cutoff time.Time) bool {
	if !Owned(c.Labels) || c.Created.After(cutoff) {
		return false
	}
	return c.Status == StatusExited || c.Status == StatusStopped
}
