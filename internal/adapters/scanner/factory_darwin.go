//go:build darwin

package scanner

import (
	"github.com/sosalejandro/archer-opt/internal/adapters/macos"
	"github.com/sosalejandro/archer-opt/internal/ports"
)

func NewDefault() ports.WiFiScanner {
	return macos.NewAirportScanner()
}
