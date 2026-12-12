//go:build !darwin && !linux && !windows

package scanner

import "github.com/sosalejandro/archer-opt/internal/ports"

func NewDefault() ports.WiFiScanner {
	return nil
}
