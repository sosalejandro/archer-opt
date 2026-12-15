package ports

import (
	"context"

	"github.com/sosalejandro/archer-opt/internal/domain/router"
)

// TelemetryGateway is the outbound port for reading a router's runtime counters.
type TelemetryGateway interface {
	Login(ctx context.Context, password string) error
	Logout(ctx context.Context)
	ReadTelemetry(ctx context.Context) (*router.Telemetry, error)
}
