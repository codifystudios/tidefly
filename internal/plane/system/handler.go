package system

import (
	"context"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
	"github.com/codifystudios/tidefly/internal/plane/platform/eventbus"
	applogger "github.com/codifystudios/tidefly/internal/plane/platform/logger"
	"github.com/codifystudios/tidefly/internal/plane/platform/metrics"
)

type Handler struct {
	runtime runtime.Runtime
	log     *applogger.Logger
	metrics *metrics.Registry
	bus     *eventbus.Bus
	// domain gives the base domain of services, empty without a proxy.
	domain func(context.Context) string
}

func NewHandler(rt runtime.Runtime, log *applogger.Logger, metricsReg *metrics.Registry, bus *eventbus.Bus,
	domain func(context.Context) string,
) *Handler {
	return &Handler{runtime: rt, log: log, metrics: metricsReg, bus: bus, domain: domain}
}
