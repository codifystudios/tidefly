package jobs_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime/docker"
	"github.com/codifystudios/tidefly/internal/plane/jobs"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// listed only lists containers.
type listed struct {
	runtime.Runtime
	containers []runtime.Container
}

func (l listed) ListContainers(context.Context, bool) ([]runtime.Container, error) {
	return l.containers, nil
}

// The methods of listed that change containers are not implemented, so a health
// check that touched one would panic.
func TestHealthCheckOnlySetsTheStatus(t *testing.T) {
	db := open(t)
	svc := &models.Service{
		ID: uuid.New(), Name: "h" + uuid.NewString(), ManifestService: true,
		Status: models.ServiceStatusFailed, ManifestJSON: `{}`, LastError: "update failed",
	}
	create(t, db, svc)
	t.Cleanup(func() { db.Unscoped().Delete(svc) })
	label := map[string]string{"tidefly.service": svc.Name}
	rt := listed{containers: []runtime.Container{
		{Name: svc.Name, Status: runtime.StatusRunning, Labels: label},
		{Name: svc.Name + "-2", Status: runtime.StatusExited, Labels: label}, // listed last
	}}
	if _, err := jobs.CheckServices(context.Background(), db, rt); err != nil {
		t.Fatal(err)
	}
	var got models.Service
	db.First(&got, "id = ?", svc.ID)
	if got.Status != models.ServiceStatusRunning || got.LastError != "update failed" {
		t.Errorf("status = %s, error = %q", got.Status, got.LastError)
	}
}

func TestAutoscalingByMetric(t *testing.T) {
	for metric, c := range map[string]struct {
		want float64
		ok   bool
	}{"cpu": {10, true}, "memory": {90, true}, "requests": {0, false}} {
		if got, ok := jobs.Load(metric, 10, 90); got != c.want || ok != c.ok {
			t.Errorf("%s: %v %v", metric, got, ok)
		}
	}
}

func TestStatsCompareTwoSamples(t *testing.T) {
	// The first sample of a Docker stream has no predecessor.
	stream := `{"cpu_stats":{"cpu_usage":{"total_usage":900},"system_cpu_usage":1000,"online_cpus":2},
		"memory_stats":{"usage":30,"limit":100}}
	{"cpu_stats":{"cpu_usage":{"total_usage":950},"system_cpu_usage":1200,"online_cpus":2},
		"precpu_stats":{"cpu_usage":{"total_usage":900},"system_cpu_usage":1000},
		"memory_stats":{"usage":40,"limit":100}}`
	s, err := docker.ReadStats(strings.NewReader(stream))
	if err != nil || s.CPUPercent != 50 || s.MemPercent != 40 {
		t.Errorf("stats = %+v, err = %v", s, err)
	}
}

func TestNoReplicaBesideADeploy(t *testing.T) {
	db := open(t)
	ctx := context.Background()
	svc := &models.Service{
		ID: uuid.New(), Name: "u" + uuid.NewString(), Status: models.ServiceStatusRunning, ManifestJSON: `{"v":1}`,
	}
	create(t, db, svc)
	t.Cleanup(func() { db.Unscoped().Delete(svc) })
	read := *svc
	if same, err := jobs.Unchanged(ctx, db, &read); err != nil || !same {
		t.Errorf("unchanged: %v %v", same, err)
	}
	db.Model(svc).Update("manifest_json", `{"v":2}`)
	if same, err := jobs.Unchanged(ctx, db, &read); err != nil || same {
		t.Errorf("changed: %v %v", same, err)
	}

	// A redeploy may change nothing but the version of a secret.
	read.ManifestJSON = `{"v":2}`
	db.Model(svc).Select("SecretVersions").Updates(&models.Service{SecretVersions: map[string]int{"db": 2}})
	if same, err := jobs.Unchanged(ctx, db, &read); err != nil || same {
		t.Errorf("new secret version: %v %v", same, err)
	}
}

// Finished jobs stay for a day and must not stand in for the next tick.
func TestFinishedTicksDoNotBlock(t *testing.T) {
	ctx := context.Background()
	open(t)
	pool, err := pgxpool.New(ctx, testDSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	migrator, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		t.Fatal(err)
	}
	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{})
	if err != nil {
		t.Fatal(err)
	}
	queue := "q" + uuid.NewString()[:8]
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DELETE FROM river_job WHERE queue = $1", queue) })
	insert := func(opts *river.InsertOpts) (skipped bool) {
		res, err := client.Insert(ctx, jobs.HealthCheckArgs{}, opts)
		if err != nil {
			t.Fatal(err)
		}
		return res.UniqueSkippedAsDuplicate
	}
	finish := func() {
		_, err := pool.Exec(ctx, "UPDATE river_job SET state = 'completed', finalized_at = $2 WHERE queue = $1",
			queue, time.Now())
		if err != nil {
			t.Fatal(err)
		}
	}
	// As inserted by earlier versions.
	insert(&river.InsertOpts{Queue: queue, UniqueOpts: river.UniqueOpts{ByArgs: true}})
	finish()
	if insert(jobs.TickOpts(queue)) {
		t.Error("a job with the former options blocks")
	}
	if !insert(jobs.TickOpts(queue)) {
		t.Error("a second tick was queued beside a waiting one")
	}
	finish()
	if insert(jobs.TickOpts(queue)) {
		t.Error("a finished tick blocks")
	}
}

func TestReplicaRange(t *testing.T) {
	auto := func(lowest, highest int) manifest.ResolvedScaling {
		return manifest.ResolvedScaling{
			Replicas:    3,
			Autoscaling: manifest.ResolvedAutoscaling{Enabled: true, Min: lowest, Max: highest},
		}
	}
	for name, c := range map[string]struct {
		scaling         manifest.ResolvedScaling
		lowest, highest int
	}{
		"fixed":                {scaling: manifest.ResolvedScaling{Replicas: 3}, lowest: 3, highest: 3},
		"nothing declared":     {lowest: 1, highest: 1},
		"autoscaled":           {scaling: auto(2, 5), lowest: 2, highest: 5},
		"highest below lowest": {scaling: auto(4, 2), lowest: 4, highest: 4},
	} {
		if lowest, highest := manifest.ReplicaRange(c.scaling); lowest != c.lowest || highest != c.highest {
			t.Errorf("%s: %d to %d", name, lowest, highest)
		}
	}
}

func TestStatsLeaveOutTheFileCache(t *testing.T) {
	// cgroup v2, after reading a large file.
	const stats = `{"cpu_stats":{"system_cpu_usage":2000},"precpu_stats":{"system_cpu_usage":1000},
		"memory_stats":{"usage":168,"limit":256,"stats":{"inactive_file":157}}}`
	if s, err := docker.ReadStats(strings.NewReader(stats)); err != nil || s.MemPercent != 11.0/256*100 {
		t.Errorf("stats = %+v, err = %v", s, err)
	}
	const stopped = `{"name":"/x","cpu_stats":{"cpu_usage":{"total_usage":0}},"memory_stats":{}}`
	if _, err := docker.ReadStats(strings.NewReader(stopped)); err == nil {
		t.Error("a stopped container counts as idle")
	}
}
