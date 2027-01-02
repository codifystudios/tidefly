package jobs_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/jobs"
	"github.com/codifystudios/tidefly/internal/plane/manifest"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// mounted behaves like the runtimes: the list has no mounts or networks, only
// inspecting a container shows them.
type mounted struct {
	runtime.Runtime
	containers map[string]*runtime.ContainerDetails
	volumes    []runtime.Volume
}

func (m mounted) ListAllContainers(context.Context) ([]runtime.Container, error) {
	var list []runtime.Container
	for id := range m.containers {
		list = append(list, runtime.Container{ID: id})
	}
	return list, nil
}

func (m mounted) GetContainer(_ context.Context, id string) (*runtime.ContainerDetails, error) {
	if d := m.containers[id]; d != nil {
		return d, nil
	}
	return nil, errors.New("cannot inspect")
}

func (m mounted) ListVolumes(context.Context) ([]runtime.Volume, error) { return m.volumes, nil }

func container(projectID, volume string) *runtime.ContainerDetails {
	d := &runtime.ContainerDetails{Mounts: []runtime.Mount{{Volume: volume, Source: "/var/lib/x/_data"}}}
	d.Labels = map[string]string{"tidefly.project": projectID, "tidefly-plane.managed": "true"}
	return d
}

func TestCheckVolumes(t *testing.T) {
	db := open(t)
	mine, other := project(t, db), project(t, db)
	attached, own, orphan := uuid.NewString(), uuid.NewString(), uuid.NewString()
	recorded, fresh := uuid.NewString(), uuid.NewString()
	create(t, db, &models.VolumeOwner{Name: recorded, ProjectID: other})
	rt := mounted{
		containers: map[string]*runtime.ContainerDetails{
			"a": container(other, attached),
			"b": container(mine, own),
		},
		volumes: []runtime.Volume{{Name: attached}, {Name: own}, {Name: orphan}},
	}

	for _, c := range []struct {
		name, project, volume string
		ok                    bool
	}{
		{name: "new", project: mine, volume: fresh, ok: true},
		{name: "claimed by the first", project: other, volume: fresh},
		{name: "mounted by my container", project: mine, volume: own, ok: true},
		{name: "mounted elsewhere", project: mine, volume: attached},
		{name: "recorded for another", project: mine, volume: recorded},
		{name: "left over", project: mine, volume: orphan},
		{name: "reserved", project: mine, volume: "tidefly_postgres_data"},
		{name: "outside a project", project: "", volume: recorded, ok: true},
	} {
		volumes := []manifest.VolumeSpec{{Name: c.volume}}
		err := jobs.CheckVolumes(context.Background(), db, rt, c.project, volumes)
		if err == nil {
			err = jobs.ClaimVolumes(context.Background(), db, c.project, volumes)
		} else if !errors.Is(err, jobs.ErrVolumeRefused) {
			t.Errorf("%s: a retry is not worth it, but the error says otherwise: %v", c.name, err)
		}
		if (err == nil) != c.ok {
			t.Errorf("%s: err = %v", c.name, err)
		}
	}
}

// flaky lists a container that cannot be inspected: gone, or still there.
type flaky struct {
	mounted
	lists *int
	stays bool
}

func (f flaky) ListAllContainers(context.Context) ([]runtime.Container, error) {
	*f.lists++
	if *f.lists > 1 && !f.stays {
		return nil, nil
	}
	return []runtime.Container{{ID: "broken"}}, nil
}

func TestCheckVolumesWithAFailingInspect(t *testing.T) {
	db := open(t)
	mine := project(t, db)
	for _, stays := range []bool{false, true} {
		rt := flaky{lists: new(int), stays: stays}
		err := jobs.CheckVolumes(context.Background(), db, rt, mine, []manifest.VolumeSpec{{Name: uuid.NewString()}})
		if (err != nil) != stays || errors.Is(err, jobs.ErrVolumeRefused) {
			t.Errorf("container still there = %v: err = %v", stays, err)
		}
	}
}

func TestRefusedStackClaimsNothing(t *testing.T) {
	db := open(t)
	mine := project(t, db)
	taken := models.Service{ID: uuid.New(), Name: uuid.NewString()}
	create(t, db, &taken)
	first := models.Service{ID: uuid.New(), Name: uuid.NewString(), ProjectID: mine, ManifestService: true}
	create(t, db, &first)
	volume := uuid.NewString()
	withVolume := stackManifest(uuid.NewString())
	withVolume.Spec.Container.Volumes = []manifest.VolumeSpec{{Name: volume, MountPath: "/data"}}

	_, err := jobs.StackServices(context.Background(), db, mounted{}, first,
		[]*manifest.ServiceManifest{withVolume, stackManifest(taken.Name)})
	var canceled *river.JobCancelError
	if !errors.As(err, &canceled) {
		t.Fatalf("a refused stack must not be retried: %v", err)
	}
	err = db.First(&models.VolumeOwner{}, "name = ?", volume).Error
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Errorf("a refused stack claimed its volume: %v", err)
	}
}

func TestStackClaimsAndRetries(t *testing.T) {
	db := open(t)
	mine := project(t, db)
	first := models.Service{ID: uuid.New(), Name: uuid.NewString(), ProjectID: mine, ManifestService: true}
	create(t, db, &first)
	volume := uuid.NewString()
	withVolume := stackManifest(uuid.NewString())
	withVolume.Spec.Container.Volumes = []manifest.VolumeSpec{{Name: volume, MountPath: "/data"}}
	stack := []*manifest.ServiceManifest{withVolume, stackManifest(uuid.NewString())}

	_, err := jobs.StackServices(context.Background(), db, flaky{lists: new(int), stays: true}, first, stack)
	var canceled *river.JobCancelError
	if err == nil || errors.As(err, &canceled) {
		t.Fatalf("a failing runtime must be retried: %v", err)
	}
	if _, err := jobs.StackServices(context.Background(), db, mounted{}, first, stack); err != nil {
		t.Fatal(err)
	}
	var owner models.VolumeOwner
	if err := db.First(&owner, "name = ?", volume).Error; err != nil || owner.ProjectID != mine {
		t.Errorf("owner = %q, %v", owner.ProjectID, err)
	}
}
