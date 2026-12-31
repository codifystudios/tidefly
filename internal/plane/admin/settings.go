package admin

import (
	"context"
	"net"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/codifystudios/tidefly/internal/plane/hosts"
	"github.com/codifystudios/tidefly/internal/plane/models"
	"github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/danielgtaylor/huma/v2"
)

type getSettingsOutput struct {
	Body models.SystemSettings
}

func (h *Handler) getSettings(_ context.Context, _ *struct{}) (*getSettingsOutput, error) {
	s, err := h.settings.Get()
	if err != nil {
		return nil, err
	}
	return &getSettingsOutput{Body: s}, nil
}

type updateSettingsInput struct {
	Body struct {
		InstanceName                 *string `json:"instance_name,omitempty"`
		InstanceURL                  *string `json:"instance_url,omitempty"`
		RegistrationMode             *string `json:"registration_mode,omitempty"`
		TraefikBaseDomain            *string `json:"traefik_base_domain,omitempty"`
		SMTPHost                     *string `json:"smtp_host,omitempty"`
		SMTPPort                     *int    `json:"smtp_port,omitempty"`
		SMTPUsername                 *string `json:"smtp_username,omitempty"`
		SMTPPassword                 *string `json:"smtp_password,omitempty"`
		SMTPFrom                     *string `json:"smtp_from,omitempty"`
		SMTPTLSEnabled               *bool   `json:"smtp_tls_enabled,omitempty"`
		NotificationsEnabled         *bool   `json:"notifications_enabled,omitempty"`
		ExternalNotificationsEnabled *bool   `json:"external_notifications_enabled,omitempty"`
		SlackWebhookURL              *string `json:"slack_webhook_url,omitempty"`
		DiscordWebhookURL            *string `json:"discord_webhook_url,omitempty"`
		NotifyOnDeploy               *bool   `json:"notify_on_deploy,omitempty"`
		NotifyOnContainerDown        *bool   `json:"notify_on_container_down,omitempty"`
		NotifyOnWebhookFail          *bool   `json:"notify_on_webhook_fail,omitempty"`
		APIDocsEnabled               *bool   `json:"api_docs_enabled,omitempty"`
		TraefikDashboardEnabled      *bool   `json:"traefik_dashboard_enabled,omitempty"`
	}
}

type updateSettingsOutput struct {
	Body models.SystemSettings
}

func (h *Handler) updateSettings(ctx context.Context, input *updateSettingsInput) (*updateSettingsOutput, error) {
	if d := input.Body.TraefikBaseDomain; d != nil && *d != "" && !hosts.Valid(*d) {
		return nil, huma.Error400BadRequest("the base domain is not a host name")
	}
	s, err := h.settings.Update(SettingsUpdateInput{
		InstanceName:                 input.Body.InstanceName,
		InstanceURL:                  input.Body.InstanceURL,
		RegistrationMode:             input.Body.RegistrationMode,
		TraefikBaseDomain:            input.Body.TraefikBaseDomain,
		SMTPHost:                     input.Body.SMTPHost,
		SMTPPort:                     input.Body.SMTPPort,
		SMTPUsername:                 input.Body.SMTPUsername,
		SMTPPassword:                 input.Body.SMTPPassword,
		SMTPFrom:                     input.Body.SMTPFrom,
		SMTPTLSEnabled:               input.Body.SMTPTLSEnabled,
		NotificationsEnabled:         input.Body.NotificationsEnabled,
		ExternalNotificationsEnabled: input.Body.ExternalNotificationsEnabled,
		SlackWebhookURL:              input.Body.SlackWebhookURL,
		DiscordWebhookURL:            input.Body.DiscordWebhookURL,
		NotifyOnDeploy:               input.Body.NotifyOnDeploy,
		NotifyOnContainerDown:        input.Body.NotifyOnContainerDown,
		NotifyOnWebhookFail:          input.Body.NotifyOnWebhookFail,
		APIDocsEnabled:               input.Body.APIDocsEnabled,
		TraefikDashboardEnabled:      input.Body.TraefikDashboardEnabled,
	})
	h.log.Audit(ctx, logger.AuditEntry{
		Action:  logger.AuditAdminSettingsUpdate,
		Success: err == nil,
	})
	if err != nil {
		return nil, err
	}
	return &updateSettingsOutput{Body: s}, nil
}

type testNotificationInput struct {
	Channel string `path:"channel" doc:"Channel to test: slack, discord, email"`
}

func (h *Handler) testNotification(ctx context.Context, input *testNotificationInput) (*struct{}, error) {
	if err := h.notifier.Test(ctx, input.Channel); err != nil {
		return nil, huma.Error400BadRequest(err.Error())
	}
	return nil, nil
}

// ── Domain check ──────────────────────────────────────────────────────────────

type checkDomainInput struct {
	Body struct {
		Domain string `json:"domain" minLength:"1" maxLength:"200"`
	}
}

type checkDomainOutput struct {
	Body struct {
		// Addresses are what a name under the domain resolves to.
		Addresses []string `json:"addresses"`
		// Expected are the addresses of the dashboard, if it has a domain.
		Expected []string `json:"expected"`
		// Ok says that names under the domain point to this server, as far as
		// that can be told.
		Ok bool `json:"ok"`
	}
}

// checkDomain resolves a name under the domain that nobody can have entered, so
// that only a wildcard record answers.
func (h *Handler) checkDomain(ctx context.Context, input *checkDomainInput) (*checkDomainOutput, error) {
	if !hosts.Valid(input.Body.Domain) {
		return nil, huma.Error400BadRequest("not a host name")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out := &checkDomainOutput{}
	out.Body.Addresses = resolve(ctx, "tidefly-check-"+uuid.NewString()[:8]+"."+input.Body.Domain)
	out.Body.Expected = []string{}
	if h.baseDomain != "" {
		out.Body.Expected = resolve(ctx, "dashboard."+h.baseDomain)
	}
	out.Body.Ok = len(out.Body.Addresses) > 0 && (len(out.Body.Expected) == 0 ||
		slices.ContainsFunc(out.Body.Addresses, func(a string) bool {
			return slices.Contains(out.Body.Expected, a)
		}))
	return out, nil
}

func resolve(ctx context.Context, name string) []string {
	addresses, err := net.DefaultResolver.LookupHost(ctx, name)
	if err != nil {
		return []string{}
	}
	return addresses
}
