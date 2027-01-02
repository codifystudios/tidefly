package version

import "strings"

// Offered returns the highest of the released tags that a server on current is
// offered, empty when there is none. Only a pre-release is led on to others.
func Offered(tags []string, current string) string {
	_, _, early := splitVersion(current)
	best := ""
	for _, tag := range tags {
		if _, _, pre := splitVersion(tag); pre && !early {
			continue
		}
		if best == "" || Greater(strings.TrimPrefix(tag, "v"), strings.TrimPrefix(best, "v")) {
			best = tag
		}
	}
	return best
}
