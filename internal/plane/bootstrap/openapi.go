package bootstrap

import "github.com/danielgtaylor/huma/v2"

// HumaConfig returns the API metadata shared by the running plane and the
// OpenAPI document generator.
func HumaConfig() huma.Config {
	cfg := huma.DefaultConfig("Tidefly API", "0.0.1-alpha.1")
	cfg.Info.Description = "Container Management Platform"
	cfg.DocsRenderer = huma.DocsRendererScalar
	cfg.Tags = []*huma.Tag{
		{Name: "Admin", Description: "Admin operations"},
		{Name: "Agent", Description: "Worker agent management"},
		{Name: "Auth", Description: "Authentication & sessions"},
		{Name: "Backup", Description: "Backup management"},
		{Name: "Containers", Description: "Container lifecycle"},
		{Name: "Git", Description: "Git integrations"},
		{Name: "Images", Description: "Container images"},
		{Name: "Logs", Description: "Application & audit logs"},
		{Name: "Networks", Description: "Docker networks"},
		{Name: "Notifications", Description: "Notification management"},
		{Name: "Projects", Description: "Project management"},
		{Name: "System", Description: "System health & metrics"},
		{Name: "Templates", Description: "Service templates"},
		{Name: "Volumes", Description: "Docker volumes"},
		{Name: "Webhooks", Description: "Webhook configuration"},
		{Name: "Services", Description: "Manifest-based service management"},
	}
	return cfg
}
