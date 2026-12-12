package linux_test

import (
	"testing"

	"github.com/sosalejandro/archer-opt/internal/adapters/linux"
	"github.com/sosalejandro/archer-opt/internal/domain/wifi"
)

const sampleNMCLIOutput = `
*:157:5785 MHz:88
 :157:5785 MHz:85
 :44:5220 MHz:62
 :7:2442 MHz:70
`

func TestParseNMCLI_ExtractsCurrentAndNeighbors(t *testing.T) {
	res := linux.ParseNMCLI(sampleNMCLIOutput)
	if res.Current == nil {
		t.Fatal("expected current network")
	}
	if res.Current.Band != wifi.Band5G || res.Current.Channel != 157 {
		t.Errorf("unexpected current: %+v", res.Current)
	}
	// Secondary ch157 BSSID (85% vs 88% -> within 2 dBm) should be filtered out.
	if len(res.Neighbors) != 2 {
		t.Fatalf("expected 2 neighbors (ch44 + ch7), got %d: %+v", len(res.Neighbors), res.Neighbors)
	}
	if res.Neighbors[0].Band != wifi.Band5G || res.Neighbors[0].Channel != 44 {
		t.Errorf("unexpected neighbor[0]: %+v", res.Neighbors[0])
	}
	if res.Neighbors[1].Band != wifi.Band2G || res.Neighbors[1].Channel != 7 {
		t.Errorf("unexpected neighbor[1]: %+v", res.Neighbors[1])
	}
}
