package version

import (
	"strconv"
	"strings"
)

// Greater reports whether semantic version a has higher precedence than b.
// Core versions are compared as numbers and pre-release identifiers are
// compared part by part, as described in semver section 11.
func Greater(a, b string) bool {
	return compare(a, b) > 0
}

func compare(a, b string) int {
	aCore, aPre, aHasPre := splitVersion(a)
	bCore, bPre, bHasPre := splitVersion(b)
	aParts := strings.Split(aCore, ".")
	bParts := strings.Split(bCore, ".")
	for i := 0; i < 3; i++ {
		av := coreSegment(aParts, i)
		bv := coreSegment(bParts, i)
		if av != bv {
			if av < bv {
				return -1
			}
			return 1
		}
	}
	if !aHasPre && !bHasPre {
		return 0
	}
	if !aHasPre {
		return 1
	}
	if !bHasPre {
		return -1
	}
	return comparePrerelease(aPre, bPre)
}

func splitVersion(v string) (core, prerelease string, hasPrerelease bool) {
	v = strings.SplitN(v, "+", 2)[0]
	return strings.Cut(v, "-")
}

func coreSegment(parts []string, i int) int {
	if i >= len(parts) {
		return 0
	}
	n, _ := strconv.Atoi(parts[i])
	return n
}

func comparePrerelease(a, b string) int {
	aParts := strings.Split(a, ".")
	bParts := strings.Split(b, ".")
	for i := 0; i < len(aParts) && i < len(bParts); i++ {
		an, aErr := strconv.Atoi(aParts[i])
		bn, bErr := strconv.Atoi(bParts[i])
		switch {
		case aErr == nil && bErr == nil:
			if an != bn {
				if an < bn {
					return -1
				}
				return 1
			}
		case aErr == nil:
			return -1
		case bErr == nil:
			return 1
		default:
			if aParts[i] != bParts[i] {
				if aParts[i] < bParts[i] {
					return -1
				}
				return 1
			}
		}
	}
	if len(aParts) < len(bParts) {
		return -1
	}
	if len(aParts) > len(bParts) {
		return 1
	}
	return 0
}
