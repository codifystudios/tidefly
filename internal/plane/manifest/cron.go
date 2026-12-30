package manifest

import (
	"fmt"
	"strings"

	"github.com/robfig/cron/v3"
)

// ParseCron reads the five fields of a restartCron, which names times in UTC.
// Shorthands like @every are not taken.
func ParseCron(expr string) (cron.Schedule, error) {
	if len(strings.Fields(expr)) != 5 || strings.HasPrefix(expr, "@") || strings.Contains(expr, "TZ=") {
		return nil, fmt.Errorf("manifest: maintenance.restartCron %q needs five fields, like \"0 4 * * *\"", expr)
	}
	schedule, err := cron.ParseStandard(expr)
	if err != nil {
		return nil, fmt.Errorf("manifest: maintenance.restartCron %q: %w", expr, err)
	}
	return schedule, nil
}
