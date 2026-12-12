package linux

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"

	"github.com/sosalejandro/archer-opt/internal/domain/wifi"
	"github.com/sosalejandro/archer-opt/internal/ports"
)

// NMCLIScanner implements ports.WiFiScanner on Linux using NetworkManager's `nmcli`.
type NMCLIScanner struct {
	runCmd func(ctx context.Context) (string, error)
}

var _ ports.WiFiScanner = (*NMCLIScanner)(nil)

func NewNMCLIScanner() *NMCLIScanner {
	return &NMCLIScanner{
		runCmd: func(ctx context.Context) (string, error) {
			out, err := exec.CommandContext(
				ctx, "nmcli", "-t", "-f", "IN-USE,CHAN,FREQ,SIGNAL", "dev", "wifi", "list", "--rescan", "auto",
			).Output()
			if err != nil {
				return "", fmt.Errorf("nmcli dev wifi list: %w", err)
			}
			return string(out), nil
		},
	}
}

func (s *NMCLIScanner) Scan(ctx context.Context) (*wifi.ScanResult, error) {
	out, err := s.runCmd(ctx)
	if err != nil {
		return nil, err
	}
	return ParseNMCLI(out), nil
}

// ParseNMCLI parses terse nmcli output lines of the form:
// `*:157:5785 MHz:88` or ` :44:5220 MHz:62`
func ParseNMCLI(output string) *wifi.ScanResult {
	res := &wifi.ScanResult{}
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		parts := strings.Split(line, ":")
		if len(parts) < 4 {
			continue
		}
		inUse := strings.TrimSpace(parts[0]) == "*"
		ch, err := strconv.Atoi(strings.TrimSpace(parts[1]))
		if err != nil || ch <= 0 {
			continue
		}
		freqStr := strings.Fields(strings.TrimSpace(parts[2]))
		freqMHz := 0
		if len(freqStr) > 0 {
			freqMHz, _ = strconv.Atoi(freqStr[0])
		}
		sigPct, _ := strconv.Atoi(strings.TrimSpace(parts[3]))
		rssi := percentToRSSI(sigPct)

		var band wifi.Band
		width := 20
		if freqMHz >= 5000 || ch > 14 {
			band = wifi.Band5G
			width = 80
		} else {
			band = wifi.Band2G
			width = 20
		}

		net := wifi.Network{
			Band:    band,
			Channel: ch,
			Width:   width,
			Signal:  rssi,
			Current: inUse,
		}
		if inUse {
			c := net
			res.Current = &c
		} else {
			res.Neighbors = append(res.Neighbors, net)
		}
	}

	// Exclude probable own-router secondary BSSID on the same channel within ±5 dBm.
	if res.Current != nil && res.Current.Signal != 0 {
		filtered := res.Neighbors[:0]
		for _, n := range res.Neighbors {
			if n.Band == res.Current.Band &&
				n.Channel == res.Current.Channel &&
				n.Signal != 0 &&
				math.Abs(float64(n.Signal-res.Current.Signal)) <= 5 {
				continue
			}
			filtered = append(filtered, n)
		}
		res.Neighbors = filtered
	}
	return res
}

func percentToRSSI(pct int) int {
	if pct <= 0 {
		return 0
	}
	if pct > 100 {
		pct = 100
	}
	// Approximate 0% -> -100 dBm, 100% -> -40 dBm
	return -100 + (pct*60)/100
}
