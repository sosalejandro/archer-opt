package windows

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
	reChannel = regexp.MustCompile(`(?i)^\s*(?:Channel|Canal)\s*:\s*(\d+)`)
	reSignal  = regexp.MustCompile(`(?i)^\s*(?:Signal|Se(?:ñ|n)al)\s*:\s*(\d+)%`)
	reBSSID   = regexp.MustCompile(`(?i)^\s*BSSID\s+\d+\s*:`)
)

// NetshScanner implements ports.WiFiScanner on Windows using `netsh wlan`.
type NetshScanner struct {
	runInterfaces func(ctx context.Context) (string, error)
	runNetworks   func(ctx context.Context) (string, error)
}

var _ ports.WiFiScanner = (*NetshScanner)(nil)

func NewNetshScanner() *NetshScanner {
	return &NetshScanner{
		runInterfaces: func(ctx context.Context) (string, error) {
			out, err := exec.CommandContext(ctx, "netsh", "wlan", "show", "interfaces").Output()
			if err != nil {
				return "", fmt.Errorf("netsh wlan show interfaces: %w", err)
			}
			return string(out), nil
		},
		runNetworks: func(ctx context.Context) (string, error) {
			out, err := exec.CommandContext(ctx, "netsh", "wlan", "show", "networks", "mode=bssid").Output()
			if err != nil {
				return "", fmt.Errorf("netsh wlan show networks: %w", err)
			}
			return string(out), nil
		},
	}
}

func (s *NetshScanner) Scan(ctx context.Context) (*wifi.ScanResult, error) {
	ifaceOut, _ := s.runInterfaces(ctx)
	netOut, err := s.runNetworks(ctx)
	if err != nil {
		return nil, err
	}
	return ParseNetsh(ifaceOut, netOut), nil
}

// ParseNetsh parses Windows `netsh wlan show interfaces` and `netsh wlan show networks mode=bssid`.
// Supports both English and Spanish Windows locales.
func ParseNetsh(interfacesOut, networksOut string) *wifi.ScanResult {
	res := &wifi.ScanResult{}

	// 1. Parse current connected interface channel & signal
	var curCh, curSig int
	for _, line := range strings.Split(interfacesOut, "\n") {
		if m := reChannel.FindStringSubmatch(line); m != nil && curCh == 0 {
			curCh, _ = strconv.Atoi(m[1])
		} else if m := reSignal.FindStringSubmatch(line); m != nil && curSig == 0 {
			pct, _ := strconv.Atoi(m[1])
			curSig = percentToRSSI(pct)
		}
	}
	if curCh > 0 {
		res.Current = &wifi.Network{
			Band:    channelToBand(curCh),
			Channel: curCh,
			Width:   defaultWidth(curCh),
			Signal:  curSig,
			Current: true,
		}
	}

	// 2. Parse BSSID entries from `show networks mode=bssid`
	var cur *wifi.Network
	flush := func() {
		if cur == nil || cur.Channel <= 0 {
			cur = nil
			return
		}
		cur.Band = channelToBand(cur.Channel)
		cur.Width = defaultWidth(cur.Channel)
		res.Neighbors = append(res.Neighbors, *cur)
		cur = nil
	}

	for _, line := range strings.Split(networksOut, "\n") {
		if reBSSID.MatchString(line) {
			flush()
			cur = &wifi.Network{}
			continue
		}
		if cur == nil {
			continue
		}
		if m := reChannel.FindStringSubmatch(line); m != nil {
			cur.Channel, _ = strconv.Atoi(m[1])
		} else if m := reSignal.FindStringSubmatch(line); m != nil {
			pct, _ := strconv.Atoi(m[1])
			cur.Signal = percentToRSSI(pct)
		}
	}
	flush()

	// Filter out own current BSSID(s) on same channel within ±5 dBm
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

func channelToBand(ch int) wifi.Band {
	if ch > 14 {
		return wifi.Band5G
	}
	return wifi.Band2G
}

func defaultWidth(ch int) int {
	if ch > 14 {
		return 80
	}
	return 20
}

func percentToRSSI(pct int) int {
	if pct <= 0 {
		return 0
	}
	if pct > 100 {
		pct = 100
	}
	return -100 + (pct*60)/100
}
