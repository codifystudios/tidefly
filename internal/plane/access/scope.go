package access

import (
	"context"
	"fmt"
	"slices"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// projectLabels name the project of a container; the plane, the agent and older
// releases each set their own.
var projectLabels = []string{LabelProject, LabelProjectID, "tidefly.project_id"}

// Scope is what one user may reach.
type Scope struct {
	Admin    bool
	projects map[string]bool
	networks map[string]bool
	services map[string]bool
	// remote is the reach on each worker, only of the projects that run there.
	remote map[string]Scope
}

// On narrows the reach to one server. A member sees on a worker only what
// belongs to a project that runs there, whatever its labels claim.
func (s Scope) On(workerID string) Scope {
	if s.Admin || workerID == "" {
		return s
	}
	return s.remote[workerID]
}

// Scope returns the reach of the signed-in user. Without a user it is empty.
func (s *Store) Scope(ctx context.Context) (Scope, error) {
	user := CurrentUser(ctx)
	if user == nil {
		return Scope{}, nil
	}
	if user.Role == string(models.RoleAdmin) {
		return Scope{Admin: true}, nil
	}
	var ids []string
	if err := s.db.WithContext(ctx).Model(&models.ProjectMember{}).
		Where("user_id = ?", user.UserID).Pluck("project_id", &ids).Error; err != nil {
		return Scope{}, fmt.Errorf("load memberships: %w", err)
	}
	return s.ScopeOf(ctx, ids...)
}

// ScopeOf returns the reach of the given projects.
func (s *Store) ScopeOf(ctx context.Context, ids ...string) (Scope, error) {
	var projects []models.Project
	if len(ids) > 0 {
		if err := s.db.WithContext(ctx).Where("id IN ?", ids).Find(&projects).Error; err != nil {
			return Scope{}, fmt.Errorf("load projects: %w", err)
		}
	}
	var services []models.Service
	if len(ids) > 0 {
		if err := s.db.WithContext(ctx).Select("id", "project_id").
			Where("project_id IN ?", ids).Find(&services).Error; err != nil {
			return Scope{}, fmt.Errorf("load services: %w", err)
		}
	}
	scope := reach(projects, services)
	workers := map[string][]models.Project{}
	for _, p := range projects {
		if p.WorkerID != nil && *p.WorkerID != "" {
			workers[*p.WorkerID] = append(workers[*p.WorkerID], p)
		}
	}
	scope.remote = map[string]Scope{}
	for id, there := range workers {
		scope.remote[id] = reach(there, services)
	}
	return scope, nil
}

// reach is what belongs to the projects.
func reach(projects []models.Project, services []models.Service) Scope {
	scope := Scope{projects: map[string]bool{}, networks: map[string]bool{}, services: map[string]bool{}}
	for _, p := range projects {
		scope.projects[p.ID] = true
		if p.NetworkName != "" {
			scope.networks[p.NetworkName] = true
		}
	}
	for _, svc := range services {
		if scope.projects[svc.ProjectID] {
			scope.services[svc.ID.String()] = true
		}
	}
	return scope
}

// Any reports whether there is anything at all in reach.
func (s Scope) Any() bool {
	return s.Admin || len(s.projects) > 0
}

// Project reports whether the user may reach the project.
func (s Scope) Project(id string) bool {
	return s.Admin || s.projects[id]
}

// Network reports whether the user may reach the network.
func (s Scope) Network(name string) bool {
	return s.Admin || s.networks[name]
}

// Container reports whether the user may reach a container. Only what Tidefly
// deployed is in reach: not what else runs on the server, nor Tidefly itself.
func (s Scope) Container(labels map[string]string, networks []string) bool {
	if !runtime.Owned(labels) {
		return false
	}
	if s.Admin {
		return true
	}
	for _, key := range projectLabels {
		if id := labels[key]; id != "" {
			return s.projects[id]
		}
	}
	// Deployments that set no project label are known by their service.
	if id := labels[LabelServiceID]; id != "" {
		return s.services[id]
	}
	return slices.ContainsFunc(networks, s.Network)
}
