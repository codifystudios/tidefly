package dashboard

import (
	"context"
	"slices"
	"sync"

	"github.com/codifystudios/tidefly/internal/plane/access"
	"github.com/codifystudios/tidefly/internal/plane/auth"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/middleware"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/version"
	"github.com/codifystudios/tidefly/internal/plane/system"
)

type systemInfoSnapshot struct {
	TideflyVersion string `json:"tidefly_version"`
}

type overviewNetwork struct {
	ID     string            `json:"id"`
	Name   string            `json:"name"`
	Labels map[string]string `json:"labels,omitempty"`
}

type overviewOutput struct {
	Body overviewBody
}

type overviewBody struct {
	User          *auth.CurrentUserResponse `json:"user"`
	Projects      []models.Project          `json:"projects"`
	Notifications []models.Notification     `json:"notifications"`
	Containers    []runtime.Container       `json:"containers"`
	Unreachable   []string                  `json:"unreachable_servers,omitempty" doc:"Workers whose containers are missing"`
	Images        []runtime.Image           `json:"images"`
	Networks      []overviewNetwork         `json:"networks"`
	Volumes       []runtime.Volume          `json:"volumes"`
	Settings      *models.SystemSettings    `json:"settings,omitempty"`
	SystemInfo    *systemInfoSnapshot       `json:"system_info,omitempty"`
	Version       *system.VersionInfo       `json:"version,omitempty"`
}

// ── Fetch helpers ─────────────────────────────────────────────────────────────

func (h *Handler) fetchUser(ctx context.Context, userID string, mu *sync.Mutex, out **auth.CurrentUserResponse, setErr func(error)) {
	var u models.User
	if err := h.db.WithContext(ctx).Preload("ProjectMembers").Where("id = ?", userID).First(&u).Error; err != nil {
		setErr(err)
		return
	}
	mu.Lock()
	current := auth.ToCurrentUserResponse(&u)
	*out = &current
	mu.Unlock()
}

func (h *Handler) fetchProjects(ctx context.Context, isAdmin bool, userID string, mu *sync.Mutex, out *[]models.Project, setErr func(error)) {
	var p []models.Project
	q := h.db.WithContext(ctx)
	if !isAdmin {
		q = q.Joins("JOIN project_members pm ON pm.project_id = projects.id AND pm.user_id = ?", userID)
	}
	if err := q.Find(&p).Error; err != nil {
		setErr(err)
		return
	}
	mu.Lock()
	*out = p
	mu.Unlock()
}

func (h *Handler) fetchNotifications(ctx context.Context, mu *sync.Mutex, out *[]models.Notification, setErr func(error)) {
	ns, err := h.notifSvc.List(ctx)
	if err != nil {
		setErr(err)
		return
	}
	mu.Lock()
	*out = ns
	mu.Unlock()
}

func (h *Handler) fetchContainers(ctx context.Context, isAdmin bool, scope access.Scope, mu *sync.Mutex, out *[]runtime.Container, unreachable *[]string, setErr func(error)) {
	cs, missing, err := h.nodes.Containers(ctx, true)
	if err != nil {
		setErr(err)
		return
	}
	filtered := make([]runtime.Container, 0, len(cs))
	for _, c := range cs {
		if access.IsInternal(c.Labels) {
			continue
		}
		if scope.On(c.WorkerID).Container(c.Labels, c.Networks) {
			filtered = append(filtered, c)
		}
	}
	mu.Lock()
	*out = filtered
	// Names of servers are for administrators.
	if isAdmin {
		*unreachable = missing
	}
	mu.Unlock()
}

func (h *Handler) fetchImages(ctx context.Context, isAdmin bool, scope access.Scope, mu *sync.Mutex, out *[]runtime.Image, setErr func(error)) {
	cs, err := h.runtime.ListContainers(ctx, true)
	if err != nil {
		setErr(err)
		return
	}
	allowedTags := make(map[string]struct{})
	for _, c := range cs {
		if access.IsInternal(c.Labels) {
			continue
		}
		if (scope.Container(c.Labels, c.Networks)) && c.Image != "" {
			allowedTags[c.Image] = struct{}{}
		}
	}
	if len(allowedTags) == 0 {
		mu.Lock()
		*out = []runtime.Image{}
		mu.Unlock()
		return
	}
	imgs, err := h.runtime.ListImages(ctx)
	if err != nil {
		setErr(err)
		return
	}
	filtered := make([]runtime.Image, 0)
	for _, img := range imgs {
		for _, tag := range img.Tags {
			if _, ok := allowedTags[tag]; ok {
				filtered = append(filtered, img)
				break
			}
		}
	}
	mu.Lock()
	*out = filtered
	mu.Unlock()
}

func (h *Handler) fetchNetworks(ctx context.Context, isAdmin bool, scope access.Scope, mu *sync.Mutex, out *[]overviewNetwork, setErr func(error)) {
	nets, err := h.runtime.ListNetworks(ctx)
	if err != nil {
		setErr(err)
		return
	}
	filtered := make([]overviewNetwork, 0, len(nets))
	for _, n := range nets {
		if !access.IsManaged(n.Labels) || n.Name == access.NetworkProxy {
			continue
		}
		if !scope.Network(n.Name) {
			continue
		}
		filtered = append(filtered, overviewNetwork{ID: n.ID, Name: n.Name, Labels: n.Labels})
	}
	mu.Lock()
	*out = filtered
	mu.Unlock()
}

func (h *Handler) fetchVolumes(ctx context.Context, isAdmin bool, scope access.Scope, mu *sync.Mutex, out *[]runtime.Volume, setErr func(error)) {
	vols, err := h.runtime.ListVolumes(ctx)
	if err != nil {
		setErr(err)
		return
	}
	managed := slices.DeleteFunc(vols, func(v runtime.Volume) bool { return !access.IsManaged(v.Labels) })
	visible, err := access.NewStore(h.db).VisibleVolumes(ctx, h.runtime, scope, managed)
	if err != nil {
		setErr(err)
		return
	}
	mu.Lock()
	*out = visible
	mu.Unlock()
}

func (h *Handler) fetchSettings(ctx context.Context, mu *sync.Mutex, out **models.SystemSettings) {
	var s models.SystemSettings
	if err := h.db.WithContext(ctx).First(&s).Error; err != nil {
		return
	}
	mu.Lock()
	*out = &s
	mu.Unlock()
}

// ── Overview ──────────────────────────────────────────────────────────────────

func (h *Handler) overview(ctx context.Context, _ *struct{}) (*overviewOutput, error) {
	claims := middleware.UserFromHumaCtx(ctx)
	if claims == nil {
		return nil, huma401("unauthorized")
	}

	isAdmin := claims.Role == string(models.RoleAdmin)

	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		firstErr error

		user          *auth.CurrentUserResponse
		projects      []models.Project
		notifications []models.Notification
		containers    []runtime.Container
		unreachable   []string
		images        []runtime.Image
		networks      []overviewNetwork
		volumes       []runtime.Volume
		settings      *models.SystemSettings
		versionInfo   *system.VersionInfo
	)

	setErr := func(err error) {
		mu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		mu.Unlock()
	}

	scope, err := access.NewStore(h.db).Scope(ctx)
	if err != nil {
		return nil, huma500("failed to load access data")
	}

	wg.Add(1)
	go func() { defer wg.Done(); h.fetchUser(ctx, claims.UserID, &mu, &user, setErr) }()

	wg.Add(1)
	go func() { defer wg.Done(); h.fetchProjects(ctx, isAdmin, claims.UserID, &mu, &projects, setErr) }()

	if isAdmin {
		wg.Add(1)
		go func() { defer wg.Done(); h.fetchNotifications(ctx, &mu, &notifications, setErr) }()
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		h.fetchContainers(ctx, isAdmin, scope, &mu, &containers, &unreachable, setErr)
	}()

	wg.Add(1)
	go func() { defer wg.Done(); h.fetchImages(ctx, isAdmin, scope, &mu, &images, setErr) }()

	wg.Add(1)
	go func() { defer wg.Done(); h.fetchNetworks(ctx, isAdmin, scope, &mu, &networks, setErr) }()

	wg.Add(1)
	go func() { defer wg.Done(); h.fetchVolumes(ctx, isAdmin, scope, &mu, &volumes, setErr) }()

	if isAdmin {
		wg.Add(1)
		go func() { defer wg.Done(); h.fetchSettings(ctx, &mu, &settings) }()
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		v := system.GetCachedVersion()
		if v != nil {
			mu.Lock()
			versionInfo = v
			mu.Unlock()
		}
	}()

	wg.Wait()

	if firstErr != nil {
		h.log.Error("dashboard", "overview aggregation failed", firstErr)
		return nil, huma500("failed to load dashboard data")
	}

	return &overviewOutput{
		Body: overviewBody{
			User:          user,
			Projects:      projects,
			Notifications: notifications,
			Containers:    containers,
			Unreachable:   unreachable,
			Images:        images,
			Networks:      networks,
			Volumes:       volumes,
			Settings:      settings,
			SystemInfo:    &systemInfoSnapshot{TideflyVersion: version.Version},
			Version:       versionInfo,
		},
	}, nil
}
