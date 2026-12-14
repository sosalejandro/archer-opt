package router_test

import (
	"reflect"
	"testing"

	"github.com/sosalejandro/archer-opt/internal/domain/router"
)

func boolPtr(v bool) *bool { return &v }

func desiredFrom(cur router.State) router.DesiredState {
	return router.DesiredState{WiFi2G: cur.WiFi2G, WiFi5G: cur.WiFi5G, DHCP: cur.DHCP, Network: cur.Network}
}

func TestParseALG(t *testing.T) {
	for in, want := range map[string]router.ALGName{
		"ipsec": router.ALGIPsec, " IPsec ": router.ALGIPsec, "H323": router.ALGH323,
		"ftp": router.ALGFTP, "l2tp": router.ALGL2TP, "pptp": router.ALGPPTP,
		"rtsp": router.ALGRTSP, "sip": router.ALGSIP, "tftp": router.ALGTFTP,
	} {
		got, err := router.ParseALG(in)
		if err != nil || got != want {
			t.Errorf("ParseALG(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := router.ParseALG("quic"); err == nil {
		t.Error("expected error for unknown ALG name")
	}
}

func TestNATConfig_EnabledALGsIsSortedAndOnlyEnabled(t *testing.T) {
	n := router.NATConfig{ALG: map[router.ALGName]bool{
		router.ALGTFTP: true, router.ALGFTP: true, router.ALGSIP: false,
	}}
	want := []router.ALGName{router.ALGFTP, router.ALGTFTP}
	if got := n.EnabledALGs(); !reflect.DeepEqual(got, want) {
		t.Errorf("EnabledALGs() = %v; want %v", got, want)
	}
}

func TestPlanChanges_NATUnmanagedWhenNotDesired(t *testing.T) {
	cur := baseState()
	cur.NAT = router.NATConfig{UPnP: true, ALG: map[router.ALGName]bool{router.ALGIPsec: true}}
	if got := router.PlanChanges(cur, desiredFrom(cur)); len(got) != 0 {
		t.Fatalf("NAT must stay untouched when not declared, got %+v", got)
	}
}

func TestPlanChanges_DisablesOnlyDifferingALGs(t *testing.T) {
	cur := baseState()
	cur.NAT.ALG = map[router.ALGName]bool{router.ALGIPsec: true, router.ALGFTP: false}
	d := desiredFrom(cur)
	d.NAT.ALG = map[router.ALGName]bool{router.ALGIPsec: false, router.ALGFTP: false}

	got := router.PlanChanges(cur, d)
	if len(got) != 1 || got[0].Kind != router.ChangeALG {
		t.Fatalf("expected a single ChangeALG, got %+v", got)
	}
	want := map[router.ALGName]bool{router.ALGIPsec: false}
	if !reflect.DeepEqual(got[0].ALG, want) {
		t.Errorf("payload = %v; want only the differing ALG %v", got[0].ALG, want)
	}
}

func TestPlanChanges_ALGMissingFromCurrentStateIsApplied(t *testing.T) {
	cur := baseState() // router did not report any ALG
	d := desiredFrom(cur)
	d.NAT.ALG = map[router.ALGName]bool{router.ALGPPTP: false}
	got := router.PlanChanges(cur, d)
	if len(got) != 1 || got[0].Kind != router.ChangeALG {
		t.Fatalf("unknown current ALG cannot be proven aligned; expected ChangeALG, got %+v", got)
	}
}

func TestPlanChanges_UPnPOff(t *testing.T) {
	cur := baseState()
	cur.NAT.UPnP = true
	d := desiredFrom(cur)
	d.NAT.UPnP = boolPtr(false)

	got := router.PlanChanges(cur, d)
	if len(got) != 1 || got[0].Kind != router.ChangeUPnP || got[0].BoolValue == nil || *got[0].BoolValue {
		t.Fatalf("expected ChangeUPnP(false), got %+v", got)
	}
}

func TestPlanChanges_NATIdempotentWhenAligned(t *testing.T) {
	cur := baseState()
	cur.NAT = router.NATConfig{UPnP: false, ALG: map[router.ALGName]bool{router.ALGIPsec: false}}
	d := desiredFrom(cur)
	d.NAT = router.DesiredNAT{UPnP: boolPtr(false), ALG: map[router.ALGName]bool{router.ALGIPsec: false}}
	if got := router.PlanChanges(cur, d); len(got) != 0 {
		t.Fatalf("expected no changes when aligned, got %+v", got)
	}
}

func TestPlanChanges_NATOrderedBeforeWiFi5G(t *testing.T) {
	cur := baseState()
	cur.NAT = router.NATConfig{UPnP: true, ALG: map[router.ALGName]bool{router.ALGIPsec: true}}
	cur.WiFi5G.Channel = 36
	d := desiredFrom(baseState())
	d.NAT = router.DesiredNAT{UPnP: boolPtr(false), ALG: map[router.ALGName]bool{router.ALGIPsec: false}}

	var kinds []router.ChangeKind
	for _, c := range router.PlanChanges(cur, d) {
		kinds = append(kinds, c.Kind)
	}
	want := []router.ChangeKind{router.ChangeALG, router.ChangeUPnP, router.ChangeWiFi5G}
	if !reflect.DeepEqual(kinds, want) {
		t.Errorf("order = %v; want %v (Wi-Fi 5G must stay last)", kinds, want)
	}
}
