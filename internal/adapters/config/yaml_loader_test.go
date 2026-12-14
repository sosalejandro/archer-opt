package config_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	cfgadapter "github.com/sosalejandro/archer-opt/internal/adapters/config"
	"github.com/sosalejandro/archer-opt/internal/domain/router"
)

func TestParseYAML_AppliesDefaultsAndMapsDomain(t *testing.T) {
	raw := []byte(`
wifi_2g:
  enabled: true
  channel: 1
  width: "20MHz"
  mode: "gn"
  tx_power: "high"
  airtime_fairness: true
wifi_5g:
  enabled: true
  channel: 157
  width: "80MHz"
  mode: "nac"
  tx_power: "high"
  mu_mimo: true
  airtime_fairness: true
dhcp:
  lease_minutes: 1440
  dns_primary: "8.8.8.8"
  dns_secondary: "1.1.1.1"
network:
  igmp_snooping: true
  hw_nat: true
  qos_enabled: false
`)
	cfg, err := cfgadapter.ParseYAML(raw)
	if err != nil {
		t.Fatalf("ParseYAML failed: %v", err)
	}
	if cfg.Router.URL != "http://192.168.0.1" {
		t.Errorf("expected default URL, got %q", cfg.Router.URL)
	}
	if cfg.WatchInterval() != 30*time.Minute {
		t.Errorf("expected default 30m watch interval, got %s", cfg.WatchInterval())
	}

	opts, err := cfg.ToReconcileOptions("pw", true, false)
	if err != nil {
		t.Fatalf("ToReconcileOptions: %v", err)
	}
	if opts.Desired.WiFi2G.Width != router.Width20MHz || opts.Desired.WiFi2G.Mode != router.Mode2GGN {
		t.Errorf("unexpected 2.4G mapping: %+v", opts.Desired.WiFi2G)
	}
	if opts.Desired.WiFi5G.Width != router.Width80MHz || opts.Desired.WiFi5G.Mode != router.Mode5GNAC {
		t.Errorf("unexpected 5G mapping: %+v", opts.Desired.WiFi5G)
	}
}

func TestReadPassword_FromFileAndEnvFallback(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(tmp, []byte("  my-test-pass \n"), 0600); err != nil {
		t.Fatal(err)
	}

	cfg := &cfgadapter.FileConfig{Router: cfgadapter.RouterSection{PasswordFile: tmp}}
	pwd, err := cfg.ReadPassword()
	if err != nil || pwd != "my-test-pass" {
		t.Fatalf("expected trimmed password from file, got %q err=%v", pwd, err)
	}

	t.Setenv("ROUTER_PASSWORD", "env-pass")
	cfgEnv := &cfgadapter.FileConfig{}
	pwdEnv, err := cfgEnv.ReadPassword()
	if err != nil || pwdEnv != "env-pass" {
		t.Fatalf("expected password from env, got %q err=%v", pwdEnv, err)
	}
}
