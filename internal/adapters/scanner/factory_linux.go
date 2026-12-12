//go:build linux

package scanner

import (
	"github.com/sosalejandro/archer-opt/internal/adapters/linux"
	"github.com/sosalejandro/archer-opt/internal/ports"
)

func NewDefault() ports.WiFiScanner {
	return linux.NewNMCLIScanner()
}
