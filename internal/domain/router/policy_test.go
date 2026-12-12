package router_test

import (
	"testing"

	"github.com/sosalejandro/archer-opt/internal/domain/router"
)

func baseState() router.State {
	return router.State{
		Model:       "Archer C64 v1.0",
		WANLinkMode: router.Link100MF,
		WiFi2G: router.WLANConfig{
			Enabled:         true,
			Channel:         1,
			Width:           router.Width20MHz,
			Mode:            router.Mode2GGN,
			TxPower:         router.PowerHigh,
			AirtimeFairness: true,
		},
		WiFi5G: router.WLANConfig{
			Enabled:         true,
			Channel:         157,
			Width:           router.Width80MHz,
			Mode:            router.Mode5GNAC,
			TxPower:         router.PowerHigh,
			MUMIMO:          true,
			AirtimeFairness: true,
		},
		DHCP: router.DHCPConfig{
			LeaseMinutes: 1440,
			DNSPrimary:   "8.8.8.8",
			DNSSecondary: "1.1.1.1",
		},
		Network: router.NetworkConfig{
			IGMPSnooping: true,
			HWNAT:        true,
			QoSEnabled:   false,
		},
	}
}

func TestPlanChanges_IdempotentWhenAligned(t *testing.T) {
	cur := baseState()
	desired := router.DesiredState{
		WiFi2G:  cur.WiFi2G,
		WiFi5G:  cur.WiFi5G,
		DHCP:    cur.DHCP,
		Network: cur.Network,
	}

	changes := router.PlanChanges(cur, desired)
	if len(changes) != 0 {
		t.Fatalf("expected 0 changes when aligned, got %d: %+v", len(changes), changes)
	}
}

func TestPlanChanges_AppliesWiFi5GLast(t *testing.T) {
	cur := baseState()
	cur.DHCP.LeaseMinutes = 120
	cur.Network.IGMPSnooping = false
	cur.WiFi2G.Channel = 0
	cur.WiFi5G.Channel = 0

	desired := router.DesiredState{
		WiFi2G:  baseState().WiFi2G,
		WiFi5G:  baseState().WiFi5G,
		DHCP:    baseState().DHCP,
		Network: baseState().Network,
	}

	changes := router.PlanChanges(cur, desired)
	if len(changes) != 4 {
		t.Fatalf("expected 4 changes, got %d: %+v", len(changes), changes)
	}
	if changes[0].Kind != router.ChangeDHCP {
		t.Errorf("expected DHCP first, got %s", changes[0].Kind)
	}
	if changes[len(changes)-1].Kind != router.ChangeWiFi5G {
		t.Errorf("expected WiFi5G last, got %s", changes[len(changes)-1].Kind)
	}
}
