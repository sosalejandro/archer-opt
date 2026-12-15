package config_test

import (
	"strings"
	"testing"

	cfgadapter "github.com/sosalejandro/archer-opt/internal/adapters/config"
	"github.com/sosalejandro/archer-opt/internal/domain/router"
)

const vpnYAML = `
network:
  hw_nat: true
nat:
  upnp: false
  alg_disable: [h323]
vpn:
  enabled: [fortinet]
  profiles:
    - name: fortinet
      requires:
        alg_disable: [ipsec, pptp]
        hw_nat: false
    - name: unused
      requires:
        hw_nat: true
`

func TestVPNProfiles_MergedIntoDesiredState(t *testing.T) {
	cfg, err := cfgadapter.ParseYAML([]byte(vpnYAML))
	if err != nil {
		t.Fatal(err)
	}
	opts, err := cfg.ToReconcileOptions("pw", true, false)
	if err != nil {
		t.Fatal(err)
	}
	d := opts.Desired
	if d.Network.HWNAT {
		t.Error("enabled profile must force hw_nat=false")
	}
	if d.NAT.UPnP == nil || *d.NAT.UPnP {
		t.Error("nat.upnp=false must be declared")
	}
	for _, n := range []router.ALGName{router.ALGH323, router.ALGIPsec, router.ALGPPTP} {
		if v, ok := d.NAT.ALG[n]; !ok || v {
			t.Errorf("ALG %s must be declared disabled", n)
		}
	}
}

func TestNATUnmanagedWhenSectionAbsent(t *testing.T) {
	cfg, err := cfgadapter.ParseYAML([]byte("network:\n  hw_nat: true\n"))
	if err != nil {
		t.Fatal(err)
	}
	opts, _ := cfg.ToReconcileOptions("pw", true, false)
	if opts.Desired.NAT.UPnP != nil || len(opts.Desired.NAT.ALG) != 0 {
		t.Errorf("absent config must not manage NAT, got %+v", opts.Desired.NAT)
	}
}

func TestParseYAML_RejectsInvalidVPNConfig(t *testing.T) {
	cases := map[string]struct{ yaml, want string }{
		"unknown profile":        {"vpn:\n  enabled: [ghost]\n", "ghost"},
		"unknown alg":            {"nat:\n  alg_disable: [quic]\n", "quic"},
		"unknown alg in profile": {"vpn:\n  enabled: [p]\n  profiles:\n    - name: p\n      requires:\n        alg_disable: [quic]\n", "quic"},
		"conflict":               {"vpn:\n  enabled: [a, b]\n  profiles:\n    - name: a\n      requires: {hw_nat: true}\n    - name: b\n      requires: {hw_nat: false}\n", "conflict"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := cfgadapter.ParseYAML([]byte(tc.yaml))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestMaintenance_AutoFirmwareUpdate(t *testing.T) {
	cfg, err := cfgadapter.ParseYAML([]byte("maintenance:\n  auto_firmware_update: false\n"))
	if err != nil {
		t.Fatal(err)
	}
	opts, err := cfg.ToReconcileOptions("pw", true, false)
	if err != nil {
		t.Fatal(err)
	}
	if opts.Desired.AutoUpdate == nil || *opts.Desired.AutoUpdate {
		t.Error("auto_firmware_update:false must produce a desired value of false")
	}
	cfg, err = cfgadapter.ParseYAML([]byte("network:\n  hw_nat: true\n"))
	if err != nil {
		t.Fatal(err)
	}
	opts, _ = cfg.ToReconcileOptions("pw", true, false)
	if opts.Desired.AutoUpdate != nil {
		t.Error("an undeclared maintenance section must leave auto update untouched")
	}
}
