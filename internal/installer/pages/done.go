package pages

import (
	"fmt"
	"os"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/codifystudios/tidefly/internal/installer/styles"
	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

type DoneModel struct {
	cfg     SetupConfig
	missing []string
}

func NewDone(cfg SetupConfig) *DoneModel {
	return &DoneModel{cfg: cfg}
}

func (m *DoneModel) Init() tea.Cmd { return checkLimits(m.cfg) }

func (m *DoneModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case missingLimits:
		m.missing = msg
	case tea.KeyMsg:
		if key.Matches(msg, keys.Quit) {
			return m, tea.Quit
		}
	}
	return m, nil
}

func dashboardURL(cfg SetupConfig) string {
	switch {
	case cfg.TraefikEnabled && cfg.TraefikDomain != "":
		return "https://dashboard." + cfg.TraefikDomain
	case cfg.Environment == EnvDevelopmentLocal:
		return "http://localhost:5173"
	default:
		return "http://localhost:3000"
	}
}

func (m *DoneModel) View() string {
	cfg := m.cfg

	backendPort := os.Getenv("APP_PORT")
	if backendPort == "" {
		backendPort = "8181"
	}

	header := lipgloss.JoinVertical(
		lipgloss.Left,
		styles.StatusOK.Render("✓ Tidefly is running!"),
		"",
	)

	primaryURL := dashboardURL(cfg)

	access := lipgloss.JoinVertical(
		lipgloss.Left,
		lipgloss.NewStyle().Foreground(styles.White).Bold(true).Render("Access Tidefly:"),
		"",
		styles.StatusOK.Render("  → "+primaryURL),
		"",
	)

	var links string
	switch {
	case cfg.Environment == EnvDevelopmentLocal:
		links = lipgloss.JoinVertical(
			lipgloss.Left,
			styles.InputLabel.Render("Start your dev environment:"),
			"",
			styles.Help.Render("  Terminal 1 →  cd "+cfg.DevPlanePath+" && air"),
			styles.Help.Render("  Terminal 2 →  cd "+cfg.DevUIPath+" && pnpm dev"),
			"",
			styles.Help.Render(fmt.Sprintf("  API     → http://localhost:%s", backendPort)),
			styles.Help.Render(fmt.Sprintf("  Docs    → http://localhost:%s/docs", backendPort)),
			styles.Help.Render("  UI      → http://localhost:5173"),
		)
	case cfg.TraefikEnabled && cfg.TraefikDomain != "":
		links = lipgloss.JoinVertical(
			lipgloss.Left,
			styles.InputLabel.Render("Services:"),
			styles.Help.Render(fmt.Sprintf("  Dashboard → https://dashboard.%s", cfg.TraefikDomain)),
			styles.Help.Render(fmt.Sprintf("  API Docs  → https://dashboard.%s/docs", cfg.TraefikDomain)),
		)
	default:
		links = lipgloss.JoinVertical(
			lipgloss.Left,
			styles.InputLabel.Render("Services:"),
			styles.Help.Render("  Dashboard → http://localhost:3000"),
			styles.Help.Render(fmt.Sprintf("  API       → http://localhost:%s", backendPort)),
			styles.Help.Render(fmt.Sprintf("  API Docs  → http://localhost:%s/docs", backendPort)),
		)
	}

	help := "\n" + styles.Help.Render("press q to exit")
	if len(m.missing) > 0 {
		help = "\n" + styles.StatusErr.Render("! "+runtime.LimitsWarning(m.missing)) + "\n" + help
	}

	return styles.Frame(
		termWidth, termHeight, lipgloss.JoinVertical(
			lipgloss.Left,
			header, access, links, help,
		),
	)
}
