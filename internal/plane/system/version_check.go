package system

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/platform/version"
)

const (
	githubAPIBase          = "https://api.github.com/repos/codifystudios/%s/releases?per_page=50"
	versionRefreshInterval = 20 * time.Minute

	componentPlane   = "plane"
	componentAgent   = "agent"
	componentTraefik = "traefik"
	versionUnknown   = "unknown"
)

type ComponentVersion struct {
	Name            string `json:"name"`
	Current         string `json:"current"`
	Latest          string `json:"latest"`
	UpdateAvailable bool   `json:"update_available"`
	Changelog       string `json:"changelog"`
	ReleaseURL      string `json:"release_url"`
	Prerelease      bool   `json:"prerelease"`
}

type versionInfo struct {
	Components         []ComponentVersion `json:"components"`
	AnyUpdateAvailable bool               `json:"any_update_available"`
}

type versionCache struct {
	mu   sync.RWMutex
	info *versionInfo
}

var globalVersionCache = &versionCache{}

func (c *versionCache) get() *versionInfo {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.info
}

func (c *versionCache) set(info *versionInfo) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.info = info
}

type githubRelease struct {
	TagName    string `json:"tag_name"`
	Body       string `json:"body"`
	HTMLURL    string `json:"html_url"`
	Prerelease bool   `json:"prerelease"`
	Draft      bool   `json:"draft"`
}

// fetchGitHubRelease returns the release a server on current is offered. The
// "latest" release of GitHub would leave out every pre-release. There may be
// none to offer.
func fetchGitHubRelease(ctx context.Context, repo, current string) (*githubRelease, error) {
	url := fmt.Sprintf(githubAPIBase, repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "tidefly-plane/"+version.Version)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func(Body io.ReadCloser) { _ = Body.Close() }(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github API returned %d for %s", resp.StatusCode, repo)
	}

	var releases []githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&releases); err != nil {
		return nil, err
	}
	releases = slices.DeleteFunc(releases, func(r githubRelease) bool { return r.Draft })
	tags := make([]string, len(releases))
	for i, r := range releases {
		tags[i] = r.TagName
	}
	offered := version.Offered(tags, current)
	for _, release := range releases {
		if offered != "" && release.TagName == offered {
			release.Body = cleanChangelog(release.Body)
			return &release, nil
		}
	}
	return nil, nil
}

func cleanChangelog(body string) string {
	for _, marker := range []string{"## Docker", "## Platforms", "## Checksums", "## Installation"} {
		if idx := strings.Index(body, marker); idx != -1 {
			body = strings.TrimSpace(body[:idx])
		}
	}
	return body
}

func (h *Handler) getContainerVersion(ctx context.Context, containerName string) string {
	details, err := h.runtime.GetContainer(ctx, containerName)
	if err != nil {
		return versionUnknown
	}
	if v, ok := details.Labels["org.opencontainers.image.version"]; ok && v != "" {
		return v
	}
	parts := strings.SplitN(details.Image, ":", 2)
	if len(parts) == 2 && parts[1] != "latest" {
		return parts[1]
	}
	return versionUnknown
}

func (h *Handler) fetchVersionInfo(ctx context.Context) (*versionInfo, error) {
	type componentDef struct {
		name      string
		repo      string
		currentFn func() string
	}
	components := []componentDef{
		{name: componentPlane, repo: "tidefly", currentFn: currentVersion},
		{name: componentAgent, repo: "tidefly", currentFn: func() string {
			return h.getContainerVersion(ctx, "tidefly_agent")
		}},
		// Traefik ist official image, version check überspringen
	}
	results := make([]ComponentVersion, len(components))
	var wg sync.WaitGroup
	var mu sync.Mutex
	var failed []error
	for i, c := range components {
		wg.Add(1)
		go func(idx int, def componentDef) {
			defer wg.Done()
			current := def.currentFn()
			comp := ComponentVersion{Name: def.name, Current: current, Latest: versionUnknown}
			release, err := fetchGitHubRelease(ctx, def.repo, current)
			if err == nil && release != nil {
				comp.Latest = release.TagName
				comp.UpdateAvailable = isNewerVersion(release.TagName, current)
				comp.Changelog = release.Body
				comp.ReleaseURL = release.HTMLURL
				comp.Prerelease = release.Prerelease
			}
			mu.Lock()
			results[idx] = comp
			if err != nil {
				failed = append(failed, err)
			}
			mu.Unlock()
		}(i, c)
	}
	wg.Wait()
	// Knowing nothing is not the same as being up to date.
	if len(failed) == len(components) {
		return nil, fmt.Errorf("read releases: %w", failed[0])
	}
	anyUpdate := false
	for _, c := range results {
		if c.UpdateAvailable {
			anyUpdate = true
			break
		}
	}
	info := &versionInfo{Components: results, AnyUpdateAvailable: anyUpdate}
	globalVersionCache.set(info)
	return info, nil
}

func (h *Handler) StartVersionRefresh(ctx context.Context) {
	refresh := func() {
		fetchCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		if _, err := h.fetchVersionInfo(fetchCtx); err != nil {
			h.log.Warnw("version", "version refresh failed", "error", err)
		}
	}

	go refresh()

	go func() {
		ticker := time.NewTicker(versionRefreshInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				refresh()
			}
		}
	}()
}

func isNewerVersion(latest, current string) bool {
	if current == versionUnknown || current == "" {
		return false
	}
	l := strings.TrimPrefix(latest, "v")
	c := strings.TrimPrefix(current, "v")
	return l != c && version.Greater(l, c)
}

func currentVersion() string { return version.Version }

type VersionInput struct{}
type VersionOutput struct {
	Body versionInfo
}

func (h *Handler) version(ctx context.Context, _ *VersionInput) (*VersionOutput, error) {
	info := globalVersionCache.get()
	if info == nil {
		var err error
		info, err = h.fetchVersionInfo(ctx)
		if err != nil {
			h.log.Warnw("version_check", "failed to fetch version info", "error", err.Error())
			return &VersionOutput{Body: versionInfo{
				Components: []ComponentVersion{{
					Name:    componentPlane,
					Current: currentVersion(),
					Latest:  versionUnknown,
				}},
				AnyUpdateAvailable: false,
			}}, nil
		}
	}
	return &VersionOutput{Body: *info}, nil
}
