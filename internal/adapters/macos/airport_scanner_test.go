package macos_test

import (
	"testing"

	"github.com/sosalejandro/archer-opt/internal/adapters/macos"
	"github.com/sosalejandro/archer-opt/internal/domain/wifi"
)

const sampleAirportOutput = `
          Current Network Information:
            <redacted>:
              PHY Mode: 802.11ac
              Channel: 157 (5GHz, 80MHz)
              Country Code: VE
              Network Type: Infrastructure
              Security: WPA2 Personal
              Signal / Noise: -49 dBm / -98 dBm
              Transmit Rate: 650
              MCS Index: 7
          Other Local Wi-Fi Networks:
            <redacted>:
              PHY Mode: 802.11a/n/ac
              Channel: 157 (5GHz, 80MHz)
              Network Type: Infrastructure
              Security: WPA2 Personal
              Signal / Noise: -52 dBm / -99 dBm
            <redacted>:
              PHY Mode: 802.11a/n/ac/ax
              Channel: 44 (5GHz, 80MHz)
              Network Type: Infrastructure
              Security: WPA2 Personal
            <redacted>:
              PHY Mode: 802.11b/g/n/ac
              Channel: 7 (2GHz, 20MHz)
              Network Type: Infrastructure
              Security: WPA2 Personal
        awdl0:
          Current Network Information:
              Network Type: Infrastructure
`

func TestParseSystemProfiler_ExtractsCurrentAndFiltersOwnSecondaryBSSID(t *testing.T) {
	res := macos.ParseSystemProfiler(sampleAirportOutput)
	if res.Current == nil {
		t.Fatal("expected current network to be parsed")
	}
	if res.Current.Band != wifi.Band5G || res.Current.Channel != 157 || res.Current.Width != 80 || res.Current.Signal != -49 {
		t.Errorf("unexpected current network: %+v", res.Current)
	}
	// The -52 dBm ch 157 BSSID is within ±5 dBm of -49 dBm -> filtered as own secondary BSSID.
	if len(res.Neighbors) != 2 {
		t.Fatalf("expected 2 real neighbors (ch44 5GHz + ch7 2GHz), got %d: %+v", len(res.Neighbors), res.Neighbors)
	}
	if res.Neighbors[0].Band != wifi.Band5G || res.Neighbors[0].Channel != 44 {
		t.Errorf("unexpected neighbor[0]: %+v", res.Neighbors[0])
	}
	if res.Neighbors[1].Band != wifi.Band2G || res.Neighbors[1].Channel != 7 {
		t.Errorf("unexpected neighbor[1]: %+v", res.Neighbors[1])
	}
}
