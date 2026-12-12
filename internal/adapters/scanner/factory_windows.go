//go:build windows

package scanner

import (
	"github.com/sosalejandro/archer-opt/internal/adapters/windows"
	"github.com/sosalejandro/archer-opt/internal/ports"
)

func NewDefault() ports.WiFiScanner {
	return windows.NewNetshScanner()
}
