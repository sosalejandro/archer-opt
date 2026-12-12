package windows_test

import (
	"testing"

	"github.com/sosalejandro/archer-opt/internal/adapters/windows"
	"github.com/sosalejandro/archer-opt/internal/domain/wifi"
)

const sampleNetshInterfaces = `
    Name                   : Wi-Fi
    State                  : connected
    Channel                : 157
    Signal                 : 90%
`

const sampleNetshNetworks = `
SSID 1 : Home5G
    BSSID 1                 : e4:fa:c4:0e:d7:94
         Signal             : 90%
         Channel            : 157

SSID 2 : Neighbor5G
    BSSID 1                 : aa:bb:cc:dd:ee:01
         Signal             : 64%
         Channel            : 44

SSID 3 : Vecino2G
    BSSID 1                 : aa:bb:cc:dd:ee:02
         Señal              : 72%
         Canal              : 7
`

func TestParseNetsh_EnglishAndSpanishLocales(t *testing.T) {
	res := windows.ParseNetsh(sampleNetshInterfaces, sampleNetshNetworks)
	if res.Current == nil {
		t.Fatal("expected current network")
	}
	if res.Current.Band != wifi.Band5G || res.Current.Channel != 157 {
		t.Errorf("unexpected current: %+v", res.Current)
	}
	// Own ch157 BSSID (90% == 90%) is filtered out; 2 real neighbors remain.
	if len(res.Neighbors) != 2 {
		t.Fatalf("expected 2 neighbors, got %d: %+v", len(res.Neighbors), res.Neighbors)
	}
	if res.Neighbors[0].Band != wifi.Band5G || res.Neighbors[0].Channel != 44 {
		t.Errorf("unexpected neighbor[0]: %+v", res.Neighbors[0])
	}
	if res.Neighbors[1].Band != wifi.Band2G || res.Neighbors[1].Channel != 7 {
		t.Errorf("unexpected neighbor[1]: %+v", res.Neighbors[1])
	}
}
