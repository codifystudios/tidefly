package runtime

import (
	"slices"
	"strings"
)

// Limit names a resource limit a runtime may be unable to enforce.
const (
	LimitMemory = "memory"
	LimitCPU    = "cpu"
)

// MissingLimits lists what a runtime without the cgroup delegation accepts and
// then ignores.
func MissingLimits(memory, cpu bool) []string {
	var missing []string
	if !memory {
		missing = append(missing, LimitMemory)
	}
	if !cpu {
		missing = append(missing, LimitCPU)
	}
	return missing
}

// LimitsWarning tells the operator about missing limits.
func LimitsWarning(missing []string) string {
	return "the runtime does not enforce " + strings.Join(missing, " and ") +
		" limits, cgroups are not delegated; see docs/operations.md"
}

// Unenforceable returns the missing limits that want would newly rely on.
func Unenforceable(missing []string, want, have ResourceConfig) []string {
	var asked []string
	for _, limit := range missing {
		switch {
		case limit == LimitMemory && want.MemoryMB > 0 && (want.MemoryMB != have.MemoryMB || swapChanged(want, have)),
			limit == LimitCPU && want.CPUCores > 0 && want.CPUCores != have.CPUCores:
			asked = append(asked, limit)
		}
	}
	return asked
}

// swapChanged treats 0 as no swap, which the runtime reports as swap == memory.
func swapChanged(want, have ResourceConfig) bool {
	disabled := want.MemorySwapMB == 0 && have.MemorySwapMB == have.MemoryMB
	return want.MemorySwapMB != have.MemorySwapMB && !disabled
}

// KeepUnenforced leaves an unchanged limit out of an update: without the cgroup
// the runtime fails when it is sent again. A negative value means not to touch it.
func KeepUnenforced(missing []string, want *ResourceConfig, have ResourceConfig) {
	if slices.Contains(missing, LimitMemory) && want.MemoryMB > 0 && want.MemoryMB == have.MemoryMB {
		want.MemoryMB, want.MemorySwapMB = -1, 0
	}
	if slices.Contains(missing, LimitCPU) && want.CPUCores > 0 && want.CPUCores == have.CPUCores {
		want.CPUCores = -1
	}
}
