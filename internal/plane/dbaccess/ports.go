package dbaccess

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/codifystudios/tidefly/internal/plane/models"
)

// The public ports of databases. They are outside the ports of workers, 20000
// to 29999, and those Linux takes for outgoing connections, from 32768.
const (
	FirstPort = 13300
	LastPort  = 13399
)

// portOf returns the port of the service and takes the lowest free one for a
// new one. taken holds ports something else on the host listens on.
func portOf(ctx context.Context, db *gorm.DB, id uuid.UUID, taken map[int]bool) (models.DatabasePort, error) {
	row := models.DatabasePort{ServiceID: id}
	err := db.WithContext(ctx).First(&row, "service_id = ?", id).Error
	if err == nil && !taken[row.Port] {
		return row, nil
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return row, err
	}
	var used []int
	if err := db.WithContext(ctx).Model(&models.DatabasePort{}).Pluck("port", &used).Error; err != nil {
		return row, err
	}
	busy := map[int]bool{}
	for _, p := range used {
		busy[p] = true
	}
	for port := FirstPort; port <= LastPort; port++ {
		if busy[port] || taken[port] {
			continue
		}
		row = models.DatabasePort{ServiceID: id, Port: port}
		// The unique port decides if somebody else was faster.
		err := db.WithContext(ctx).Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "service_id"}}, DoUpdates: clause.AssignmentColumns([]string{"port"}),
		}).Create(&row).Error
		return row, err
	}
	return row, fmt.Errorf("all ports from %d to %d are taken", FirstPort, LastPort)
}
