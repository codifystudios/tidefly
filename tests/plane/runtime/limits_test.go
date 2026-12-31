package runtime_test

import (
	"slices"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

func TestUnenforceable(t *testing.T) {
	// Only memory is delegated, the default of some systemd hosts.
	missing := runtime.MissingLimits(true, false)
	have := runtime.ResourceConfig{CPUCores: 1, MemoryMB: 256}

	for name, c := range map[string]struct {
		missing []string
		want    runtime.ResourceConfig
		asked   []string
	}{
		"new cpu limit":          {missing, runtime.ResourceConfig{CPUCores: 2}, []string{runtime.LimitCPU}},
		"delegated memory":       {missing, runtime.ResourceConfig{MemoryMB: 512}, nil},
		"unchanged cpu limit":    {missing, runtime.ResourceConfig{CPUCores: 1}, nil},
		"cpu limit removed":      {missing, runtime.ResourceConfig{}, nil},
		"agent without the info": {nil, runtime.ResourceConfig{CPUCores: 2, MemoryMB: 512}, nil},
	} {
		if got := runtime.Unenforceable(c.missing, c.want, have); !slices.Equal(got, c.asked) {
			t.Errorf("%s: %v, want %v", name, got, c.asked)
		}
	}
}

func TestUnenforceableSwap(t *testing.T) {
	missing := []string{runtime.LimitMemory}
	for name, c := range map[string]struct {
		have, want int64
		asked      bool
	}{
		"changed":          {128, -1, true},
		"unchanged":        {128, 128, false},
		"disabled as read": {64, 64, false},
		"disabled":         {64, 0, false},
		"newly disabled":   {128, 0, true},
	} {
		have := runtime.ResourceConfig{MemoryMB: 64, MemorySwapMB: c.have}
		want := runtime.ResourceConfig{MemoryMB: 64, MemorySwapMB: c.want}
		if got := runtime.Unenforceable(missing, want, have); (len(got) > 0) != c.asked {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestKeepUnenforced(t *testing.T) {
	have := runtime.ResourceConfig{CPUCores: 1, MemoryMB: 64, MemorySwapMB: 128}
	want := have
	runtime.KeepUnenforced([]string{runtime.LimitMemory}, &want, have)
	if want.MemoryMB != -1 || want.MemorySwapMB != 0 || want.CPUCores != 1 {
		t.Errorf("unchanged memory: %+v", want)
	}
	want = runtime.ResourceConfig{}
	runtime.KeepUnenforced([]string{runtime.LimitMemory, runtime.LimitCPU}, &want, have)
	if want.MemoryMB != 0 || want.CPUCores != 0 {
		t.Errorf("removal: %+v", want)
	}
}
