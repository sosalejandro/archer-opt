package macos

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/sosalejandro/archer-opt/internal/domain/wifi"
	"github.com/sosalejandro/archer-opt/internal/ports"
)

var (
	reChannel = regexp.MustCompile(`Channel:\s*(\d+)\s*\((2GHz|5GHz|6GHz)(?:,\s*(\d+)MHz)?\)`)
	reSignal  = regexp.MustCompile(`Signal / Noise:\s*(-?\d+)\s*dBm`)
)

// AirportScanner implements ports.WiFiScanner using macOS system_profiler SPAirPortDataType.
type AirportScanner struct {
	runCmd func(ctx context.Context) (string, error)
}

var _ ports.WiFiScanner = (*AirportScanner)(nil)

func NewAirportScanner() *AirportScanner {
	return &AirportScanner{
		runCmd: func(ctx context.Context) (string, error) {
			out, err := exec.CommandContext(ctx, "system_profiler", "SPAirPortDataType").Output()
			if err != nil {
				return "", fmt.Errorf("system_profiler SPAirPortDataType: %w", err)
			}
			return string(out), nil
		},
	}
}

func (s *AirportScanner) Scan(ctx context.Context) (*wifi.ScanResult, error) {
	out, err := s.runCmd(ctx)
	if err != nil {
		return nil, err
	}
	return ParseSystemProfiler(out), nil
}

// ParseSystemProfiler parses the text output of `system_profiler SPAirPortDataType`.
func ParseSystemProfiler(output string) *wifi.ScanResult {
	res := &wifi.ScanResult{}
	lines := strings.Split(output, "\n")

	section := ""
	var cur *wifi.Network

	flush := func() {
		if cur == nil || cur.Channel == 0 {
			cur = nil
			return
		}
		if cur.Current {
			c := *cur
			res.Current = &c
		} else {
			res.Neighbors = append(res.Neighbors, *cur)
		}
		cur = nil
	}

	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "Current Network Information:") {
			flush()
			section = "current"
			continue
		}
		if strings.HasPrefix(trimmed, "Other Local Wi-Fi Networks:") {
			flush()
			section = "other"
			continue
		}
		if section == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "awdl0:") || strings.HasPrefix(trimmed, "Software Versions:") {
			flush()
			section = ""
			continue
		}

		if strings.HasSuffix(trimmed, ":") &&
			!strings.HasPrefix(trimmed, "PHY Mode:") &&
			!strings.HasPrefix(trimmed, "Channel:") &&
			!strings.HasPrefix(trimmed, "Country Code:") &&
			!strings.HasPrefix(trimmed, "Network Type:") &&
			!strings.HasPrefix(trimmed, "Security:") &&
			!strings.HasPrefix(trimmed, "Signal / Noise:") &&
			!strings.HasPrefix(trimmed, "Transmit Rate:") &&
			!strings.HasPrefix(trimmed, "MCS Index:") {
			flush()
			cur = &wifi.Network{Current: section == "current"}
			continue
		}

		if cur == nil {
			continue
		}

		if m := reChannel.FindStringSubmatch(trimmed); m != nil {
			ch, _ := strconv.Atoi(m[1])
			cur.Channel = ch
			if m[2] == "2GHz" {
				cur.Band = wifi.Band2G
			} else if m[2] == "5GHz" {
				cur.Band = wifi.Band5G
			}
			if m[3] != "" {
				w, _ := strconv.Atoi(m[3])
				cur.Width = w
			} else if cur.Band == wifi.Band2G {
				cur.Width = 20
			}
		} else if m := reSignal.FindStringSubmatch(trimmed); m != nil {
			sig, _ := strconv.Atoi(m[1])
			cur.Signal = sig
		}
	}
	flush()

	// Exclude probable own-router secondary/guest BSSID on the same channel within ±5 dBm.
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
