package scheduler_test

import (
	"context"
	"errors"
	"testing"

	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/scheduler"
	"github.com/codifystudios/tidefly/tests/testkit"
)

func TestSpreadByFreeMemory(t *testing.T) {
	db := testkit.Start(t).DB
	for _, w := range []models.WorkerNode{
		{Name: "busy", Status: models.WorkerStatusConnected, CPUCores: 4, MemTotalMB: 8192, MemPercent: 75},
		{Name: "free", Status: models.WorkerStatusConnected, CPUCores: 2, MemTotalMB: 8192, MemPercent: 25},
		{Name: "gone", Status: models.WorkerStatusDisconnected, CPUCores: 64, MemTotalMB: 1 << 20},
	} {
		w.ID = w.Name
		if err := db.Create(&w).Error; err != nil {
			t.Fatal(err)
		}
	}
	s := scheduler.New(db)
	pick := func(req scheduler.ResourceRequest, want string) {
		t.Helper()
		got, err := s.SelectWorker(context.Background(), req)
		if want == "" {
			if !errors.Is(err, scheduler.ErrNoCapacity) {
				t.Errorf("%+v: %q, %v", req, got, err)
			}
			return
		}
		if err != nil || got != want {
			t.Errorf("%+v: %q, %v, want %s", req, got, err, want)
		}
	}
	// What is reserved counts as used until it is released.
	pick(scheduler.ResourceRequest{MemMB: 5000}, "free")
	pick(scheduler.ResourceRequest{MemMB: 5000}, "")
	pick(scheduler.ResourceRequest{MemMB: 1900}, "busy")
	s.Release("free")
	s.Release("unknown")
	pick(scheduler.ResourceRequest{MemMB: 5000}, "free")
	pick(scheduler.ResourceRequest{CPUCores: 8}, "")
}
