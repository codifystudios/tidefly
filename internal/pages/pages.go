// Package pages contains the TUI pages for the Tidefly installer.
package pages

import tea "github.com/charmbracelet/bubbletea"

const (
	EnvDevelopmentLocal = "development-local"
	EnvProduction       = "production"
	OSLinux             = "linux"
	PodmanSocket        = "/run/user/1000/podman/podman.sock"
	runtimePodman       = "podman"
)

type Model interface {
	Init() tea.Cmd
	Update(tea.Msg) (tea.Model, tea.Cmd)
	View() string
}

type Page int

const (
	PageHome Page = iota
	PageRuntime
	PageEnvironment
	PageDevPaths
	PageTraefik
	PageExtras
	PageStart
	PageAdmin
	PageDone
)

type NavigateTo struct {
	Page   Page
	Data   string
	Config SetupConfig
}

type SetupConfig struct {
	Runtime        string
	SocketPath     string
	Environment    string
	DevPlanePath   string
	DevUIPath      string
	TraefikEnabled bool
	TraefikLater   bool
	TraefikDomain  string
	TraefikEmail   string
	TraefikStaging bool
	// Security hardening
	HardenCrowdSec bool
	HardenFail2ban bool
	HardenCoraza   bool
}

var (
	termWidth  = 80
	termHeight = 24
)

func SetSize(w, h int) {
	termWidth = w
	termHeight = h
}
