package vpn_test

import (
	"strings"
	"testing"

	"github.com/sosalejandro/archer-opt/internal/domain/router"
	"github.com/sosalejandro/archer-opt/internal/domain/vpn"
)

func boolPtr(v bool) *bool { return &v }

func fortinet() vpn.Profile {
	return vpn.Profile{Name: "fortinet", Requires: vpn.Requirements{
		DisableALG: []router.ALGName{router.ALGIPsec, router.ALGL2TP, router.ALGPPTP},
		HWNAT:      boolPtr(false),
	}}
}

func TestApply_NoProfilesIsNoOp(t *testing.T) {
	base := router.DesiredState{Network: router.NetworkConfig{HWNAT: true}}
	got, err := vpn.Apply(base, nil)
	if err != nil || !got.Network.HWNAT || len(got.NAT.ALG) != 0 {
		t.Fatalf("expected untouched desired state, got %+v err=%v", got, err)
	}
}

func TestApply_ProfileOverridesDesired(t *testing.T) {
	base := router.DesiredState{Network: router.NetworkConfig{HWNAT: true}}
	got, err := vpn.Apply(base, []vpn.Profile{fortinet()})
	if err != nil {
		t.Fatal(err)
	}
	if got.Network.HWNAT {
		t.Error("profile requires hw_nat=false")
	}
	for _, n := range []router.ALGName{router.ALGIPsec, router.ALGL2TP, router.ALGPPTP} {
		if v, ok := got.NAT.ALG[n]; !ok || v {
			t.Errorf("ALG %s must be declared disabled, got %v present=%v", n, v, ok)
		}
	}
}

func TestApply_DoesNotMutateInput(t *testing.T) {
	base := router.DesiredState{NAT: router.DesiredNAT{ALG: map[router.ALGName]bool{router.ALGFTP: true}}}
	if _, err := vpn.Apply(base, []vpn.Profile{fortinet()}); err != nil {
		t.Fatal(err)
	}
	if len(base.NAT.ALG) != 1 {
		t.Errorf("input map was mutated: %v", base.NAT.ALG)
	}
}

func TestApply_CompatibleProfilesMerge(t *testing.T) {
	other := vpn.Profile{Name: "wg", Requires: vpn.Requirements{
		DisableALG: []router.ALGName{router.ALGH323}, HWNAT: boolPtr(false), UPnP: boolPtr(false),
	}}
	got, err := vpn.Apply(router.DesiredState{}, []vpn.Profile{fortinet(), other})
	if err != nil {
		t.Fatal(err)
	}
	if got.NAT.UPnP == nil || *got.NAT.UPnP {
		t.Error("expected UPnP=false from second profile")
	}
	if v, ok := got.NAT.ALG[router.ALGH323]; !ok || v {
		t.Error("expected h323 disabled from second profile")
	}
}

func TestApply_ConflictingRequirementsFail(t *testing.T) {
	a := vpn.Profile{Name: "needs-hwnat", Requires: vpn.Requirements{HWNAT: boolPtr(true)}}
	_, err := vpn.Apply(router.DesiredState{}, []vpn.Profile{fortinet(), a})
	if err == nil || !strings.Contains(err.Error(), "fortinet") || !strings.Contains(err.Error(), "needs-hwnat") {
		t.Fatalf("expected conflict error naming both profiles, got %v", err)
	}
}

func TestSelect(t *testing.T) {
	catalog := []vpn.Profile{fortinet(), {Name: "wg"}}
	got, err := vpn.Select(catalog, []string{"wg", "fortinet"})
	if err != nil || len(got) != 2 || got[0].Name != "wg" {
		t.Fatalf("expected enabled order preserved, got %+v err=%v", got, err)
	}
	if _, err := vpn.Select(catalog, []string{"nope"}); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Errorf("expected unknown-profile error, got %v", err)
	}
	if _, err := vpn.Select([]vpn.Profile{{Name: "a"}, {Name: "a"}}, []string{"a"}); err == nil {
		t.Error("expected duplicate profile name error")
	}
}
