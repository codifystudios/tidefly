package hosts

import (
	"context"
	"strings"

	"gorm.io/gorm"

	"github.com/codifystudios/tidefly/internal/plane/models"
)

// Base is the domain under which services get their names: the one of the
// settings, else the fallback of the installation. Tidefly itself stays under
// the fallback, so that a typo in the settings cannot lock anyone out.
func Base(ctx context.Context, db *gorm.DB, fallback string) string {
	var s models.SystemSettings
	if db.WithContext(ctx).First(&s).Error == nil && s.TraefikBaseDomain != "" {
		return strings.ToLower(s.TraefikBaseDomain)
	}
	return strings.ToLower(fallback)
}
