// Command tidefly-installer installs Tidefly on a Linux server.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/codifystudios/tidefly/internal/installer/setup"
)

func main() {
	if err := setup.NewCommand(setup.DefaultOptions()).ExecuteContext(context.Background()); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "tidefly-installer:", err)
		os.Exit(1)
	}
}
