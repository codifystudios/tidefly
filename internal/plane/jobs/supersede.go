package jobs

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/riverqueue/river/rivertype"
	"gorm.io/gorm"
)

// Supersede drops from p what a job queued after jobID sets as well: jobs of one
// service do not run in any order, and the last change asked for has to stay.
func Supersede(ctx context.Context, db *gorm.DB, jobID int64, p *UpdateArgs) error {
	var newer []struct {
		Kind string
		Args string
	}
	err := db.WithContext(ctx).Table("river_job").Select("kind, args").
		Where("id > ? AND kind IN ? AND state NOT IN ? AND args->>'service_id' = ?", jobID,
			[]string{UpdateArgs{}.Kind(), RedeployArgs{}.Kind()},
			[]rivertype.JobState{rivertype.JobStateCancelled, rivertype.JobStateDiscarded}, p.ServiceID).
		Scan(&newer).Error
	if err != nil {
		return fmt.Errorf("look for newer jobs: %w", err)
	}
	for _, job := range newer {
		var later struct {
			UpdateArgs
			ImageOverride string `json:"image_override"`
		}
		if err := json.Unmarshal([]byte(job.Args), &later); err != nil {
			return fmt.Errorf("read a newer %s job: %w", job.Kind, err)
		}
		if later.Image != "" || later.ImageOverride != "" {
			p.Image = ""
		}
		if later.Env != nil {
			p.Env = nil
		}
		if later.Domain != "" {
			p.Domain = ""
		}
		if later.Expose != nil {
			p.Domain, p.Expose = "", nil
		}
		if later.Domain != "" {
			p.Expose = nil
		}
		if later.Replicas > 0 {
			p.Replicas = 0
		}
	}
	return nil
}
