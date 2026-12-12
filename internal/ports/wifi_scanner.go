package ports

import (
	"context"

	"github.com/sosalejandro/archer-opt/internal/domain/wifi"
)

// WiFiScanner is the outbound port for scanning neighboring Wi-Fi networks.
type WiFiScanner interface {
	Scan(ctx context.Context) (*wifi.ScanResult, error)
}
