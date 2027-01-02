// Package setup installs Tidefly on a Linux host and removes it again.
package setup

import (
	"io"
	"os"

	"github.com/spf13/cobra"
)

// Options connect the commands to their surroundings.
type Options struct {
	In  io.Reader
	Out io.Writer
	// Terminal says that somebody is there to answer questions.
	Terminal bool
	// Secret reads a line without showing it.
	Secret func() (string, error)
	// API is where a new plane answers on this host.
	API string
	// Root says that the installer may change the host itself.
	Root bool
	// Jail is the file Fail2ban reads its own settings from.
	Jail string
	// PortStart holds the first port a user may listen on; empty skips the check.
	PortStart string
}

type flags struct {
	runtime, socket, domain, acmeEmail string
	email, firstName, lastName         string
	dev, staging                       bool
	crowdSec, fail2ban, installRuntime bool
	skipAdmin, yes                     bool
}

// NewCommand returns the installer. Without a subcommand it installs.
func NewCommand(opts Options) *cobra.Command {
	var f flags
	cmd := &cobra.Command{
		Use:   "tidefly-installer",
		Short: "Install Tidefly on this server",
		Long: "Install Tidefly on this server.\n\n" +
			"In a terminal the installer asks for what the flags leave open.\n" +
			"Without one it needs the flags and changes nothing if one is missing.\n" +
			"The password of the administrator comes from " + passwordEnv + " or a prompt.",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return install(cmd.Context(), newPrompter(opts, f.yes), opts, f, cmd.Flags().Changed)
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&f.runtime, "runtime", "", "container runtime: docker or podman")
	fl.StringVar(&f.socket, "socket", "", "socket of the runtime (default: the usual one)")
	fl.BoolVar(&f.installRuntime, "install-runtime", false, "install the runtime if it does not answer")
	fl.BoolVar(&f.dev, "dev", false, "only start what local development needs")
	fl.StringVar(&f.domain, "domain", "", "base domain; the dashboard is served at dashboard.<domain>")
	fl.StringVar(&f.acmeEmail, "acme-email", "", "email address for Let's Encrypt")
	fl.BoolVar(&f.staging, "acme-staging", false, "use the test certificates of Let's Encrypt")
	fl.BoolVar(&f.crowdSec, "crowdsec", true, "block attackers with CrowdSec")
	fl.BoolVar(&f.fail2ban, "fail2ban", false, "install Fail2ban for SSH (needs root)")
	fl.StringVar(&f.email, "admin-email", "", "email address of the administrator")
	fl.StringVar(&f.firstName, "admin-first-name", "", "first name of the administrator")
	fl.StringVar(&f.lastName, "admin-last-name", "", "last name of the administrator")
	fl.BoolVar(&f.skipAdmin, "skip-admin", false, "create no administrator account")
	fl.BoolVarP(&f.yes, "yes", "y", false, "take the default for every question")

	cmd.AddCommand(uninstallCommand(opts))
	cmd.SetIn(opts.In)
	cmd.SetOut(opts.Out)
	cmd.SetErr(opts.Out)
	return cmd
}

// DefaultOptions are those of the process.
func DefaultOptions() Options {
	terminal, secret := stdin()
	return Options{
		In:        os.Stdin,
		Out:       os.Stdout,
		Terminal:  terminal,
		Secret:    secret,
		API:       "http://localhost:8181",
		Root:      os.Geteuid() == 0,
		Jail:      "/etc/fail2ban/jail.local",
		PortStart: "/proc/sys/net/ipv4/ip_unprivileged_port_start",
	}
}
