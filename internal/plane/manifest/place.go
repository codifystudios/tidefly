package manifest

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/models"
)

// ProxyNetwork is where Traefik reaches exposed services.
const ProxyNetwork = "tidefly_proxy"

// Network returns the network the containers of a project start on, the proxy
// network outside a project. It makes sure that it and the proxy network exist.
// There is no fallback: a container of a project belongs on no other network.
func Network(ctx context.Context, db *gorm.DB, rt runtime.Runtime, projectID string) (string, error) {
	name := ProxyNetwork
	if projectID != "" {
		var project models.Project
		if err := db.WithContext(ctx).First(&project, "id = ?", projectID).Error; err != nil {
			return "", fmt.Errorf("project %q: %w", projectID, err)
		}
		if project.NetworkName != "" {
			name = project.NetworkName
		}
	}
	for _, n := range []string{ProxyNetwork, name} {
		err := rt.CreateNetwork(ctx, n)
		if err != nil && !strings.Contains(err.Error(), "already exists") && !strings.Contains(err.Error(), "409") {
			return "", fmt.Errorf("create network %q: %w", n, err)
		}
	}
	return name, nil
}

// Container describes a container of a service. Replicas and slots have names
// of their own, so each answers to the name of the service: on the given
// network and, when the service is exposed, on the proxy network.
func Container(
	svc *models.Service, r *ResolvedManifest, name, network string, isPodman bool,
) (runtime.ContainerSpec, error) {
	named := *r
	named.Name = name
	spec, err := toContainerSpec(&named, network, isPodman)
	if err != nil {
		return spec, err
	}
	spec.Alias = svc.Name
	// On a worker Traefik reaches the published port, and projects stay apart.
	if r.Exposed && network != ProxyNetwork && svc.WorkerID == "" {
		spec.Expose = &runtime.NetworkLink{Network: ProxyNetwork, Alias: svc.Name}
	}
	spec.Labels["tidefly.service-id"] = svc.ID.String()
	spec.Labels["tidefly.service"] = svc.Name
	spec.Labels["tidefly.project"] = svc.ProjectID
	if svc.ActiveSlotName != "" {
		spec.Labels[LabelSlot] = svc.ActiveSlotName
	}
	if svc.WorkerID != "" {
		publishOnWorker(&spec, r)
	}
	return spec, nil
}

// Others returns the containers of a service apart from those to keep.
func Others(containers []runtime.Container, serviceID string, keep ...string) []runtime.Container {
	var others []runtime.Container
	for _, c := range containers {
		if c.Labels["tidefly.service-id"] == serviceID && !slices.Contains(keep, c.Name) {
			others = append(others, c)
		}
	}
	return others
}
