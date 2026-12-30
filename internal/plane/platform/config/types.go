package config

import "time"

type Config struct {
	App        AppConfig
	Database   DatabaseConfig
	Auth       AuthConfig
	SMTP       SMTPConfig
	Runtime    RuntimeConfig
	Templates  TemplatesConfig
	Logger     LoggerConfig
	LogWatcher LogWatcherConfig
	Jobs       JobsConfig
	Traefik    TraefikConfig
	Prometheus PrometheusConfig
}

type AppConfig struct {
	Env           string
	Port          string
	SecretKey     string
	DocsEnabled   bool
	EncryptionKey string
	AgentGRPCPort string
	InstanceURL   string
}

type DatabaseConfig struct {
	URL string
}

type AuthConfig struct {
	JWTSecret string
}

type SMTPConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	From     string
	TLS      string
}

type RuntimeConfig struct {
	Type       string
	SocketPath string
}

type TemplatesConfig struct {
	Dir     string
	RepoURL string
}

type TraefikConfig struct {
	Enabled          bool
	BaseDomain       string
	ACMEEmail        string
	ACMEStaging      bool
	DashboardEnabled bool
	// CrowdSec adds the bouncer to every route. The key is the one the CrowdSec
	// container registered for Traefik.
	CrowdSecEnabled bool
	CrowdSecAPIKey  string
	// ProviderToken is what Traefik sends to read the routes. Empty on
	// installations older than the token.
	ProviderToken string
}

type LoggerConfig struct {
	Level       string
	DBLevel     string
	SlowQueryMS int64
}

type LogWatcherConfig struct {
	Enabled       bool
	PollInterval  time.Duration
	TailLines     string
	MaxMessageLen int
	DedupWindow   time.Duration
}

type JobsConfig struct {
	CleanupCron               string
	CleanupOlderThan          time.Duration
	CleanupStoppedContainers  bool
	CleanupDanglingImages     bool
	CleanupUnusedVolumes      bool
	CleanupUnusedImages       bool
	LogRetentionCron          string
	AuditRetentionDays        int
	NotificationRetentionDays int
	HealthCheckCron           string
	Concurrency               int
}

type PrometheusConfig struct {
	URL string
}
