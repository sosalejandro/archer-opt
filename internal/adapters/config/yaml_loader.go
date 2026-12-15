package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/sosalejandro/archer-opt/internal/domain/router"
	"github.com/sosalejandro/archer-opt/internal/ports"
	"gopkg.in/yaml.v3"
)

type FileConfig struct {
	Router      RouterSection      `yaml:"router"`
	Scanner     ScannerSection     `yaml:"scanner"`
	WiFi2G      WiFi2GSection      `yaml:"wifi_2g"`
	WiFi5G      WiFi5GSection      `yaml:"wifi_5g"`
	DHCP        DHCPSection        `yaml:"dhcp"`
	Network     NetworkSection     `yaml:"network"`
	NAT         NATSection         `yaml:"nat"`
	VPN         VPNSection         `yaml:"vpn"`
	Maintenance MaintenanceSection `yaml:"maintenance"`
	Watch       WatchSection       `yaml:"watch"`
}

type RouterSection struct {
	URL          string `yaml:"url"`
	PasswordFile string `yaml:"password_file"`
	Timeout      string `yaml:"timeout"`
}

type ScannerSection struct {
	Enabled             bool    `yaml:"enabled"`
	AutoChannel2G       bool    `yaml:"auto_channel_2g"`
	AutoChannel5G       bool    `yaml:"auto_channel_5g"`
	MinScoreImprovement float64 `yaml:"min_score_improvement"`
	Candidates2G        []int   `yaml:"candidates_2g"`
	Candidates5G        []int   `yaml:"candidates_5g"`
}

type WiFi2GSection struct {
	Enabled         bool   `yaml:"enabled"`
	Channel         int    `yaml:"channel"`
	Width           string `yaml:"width"`
	Mode            string `yaml:"mode"`
	TxPower         string `yaml:"tx_power"`
	AirtimeFairness bool   `yaml:"airtime_fairness"`
}

type WiFi5GSection struct {
	Enabled         bool   `yaml:"enabled"`
	Channel         int    `yaml:"channel"`
	Width           string `yaml:"width"`
	Mode            string `yaml:"mode"`
	TxPower         string `yaml:"tx_power"`
	MUMIMO          bool   `yaml:"mu_mimo"`
	AirtimeFairness bool   `yaml:"airtime_fairness"`
}

type DHCPSection struct {
	LeaseMinutes int    `yaml:"lease_minutes"`
	DNSPrimary   string `yaml:"dns_primary"`
	DNSSecondary string `yaml:"dns_secondary"`
}

type NetworkSection struct {
	IGMPSnooping bool `yaml:"igmp_snooping"`
	HWNAT        bool `yaml:"hw_nat"`
	QoSEnabled   bool `yaml:"qos_enabled"`
}

type WatchSection struct {
	Interval string `yaml:"interval"`
}

func LoadFile(path string) (*FileConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config %s: %w", path, err)
	}
	return ParseYAML(data)
}

func ParseYAML(data []byte) (*FileConfig, error) {
	cfg := &FileConfig{}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parsing yaml: %w", err)
	}
	if cfg.Router.URL == "" {
		cfg.Router.URL = "http://192.168.0.1"
	}
	cfg.Router.URL = strings.TrimRight(cfg.Router.URL, "/")
	if cfg.Router.Timeout == "" {
		cfg.Router.Timeout = "10s"
	}
	if len(cfg.Scanner.Candidates2G) == 0 {
		cfg.Scanner.Candidates2G = []int{1, 6, 11}
	}
	if len(cfg.Scanner.Candidates5G) == 0 {
		cfg.Scanner.Candidates5G = []int{36, 44, 149, 157}
	}
	if cfg.Watch.Interval == "" {
		cfg.Watch.Interval = "30m"
	}
	if _, err := cfg.resolveDesired(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}
	return cfg, nil
}

func (c *FileConfig) TimeoutDuration() time.Duration {
	d, err := time.ParseDuration(c.Router.Timeout)
	if err != nil || d <= 0 {
		return 10 * time.Second
	}
	return d
}

func (c *FileConfig) WatchInterval() time.Duration {
	d, err := time.ParseDuration(c.Watch.Interval)
	if err != nil || d <= 0 {
		return 30 * time.Minute
	}
	return d
}

// ReadPassword reads the router password from password_file or ROUTER_PASSWORD env var.
func (c *FileConfig) ReadPassword() (string, error) {
	if c.Router.PasswordFile != "" {
		b, err := os.ReadFile(c.Router.PasswordFile)
		if err != nil {
			return "", fmt.Errorf("reading password_file %s: %w", c.Router.PasswordFile, err)
		}
		pwd := strings.TrimSpace(string(b))
		if pwd == "" {
			return "", fmt.Errorf("password_file %s is empty", c.Router.PasswordFile)
		}
		return pwd, nil
	}
	pwd := strings.TrimSpace(os.Getenv("ROUTER_PASSWORD"))
	if pwd == "" {
		return "", fmt.Errorf("password_file is empty and ROUTER_PASSWORD env var is not set")
	}
	return pwd, nil
}

// baseDesired maps the plain YAML sections into the domain desired state (no NAT or VPN merge).
func (c *FileConfig) baseDesired() router.DesiredState {
	return router.DesiredState{
		WiFi2G: router.WLANConfig{
			Enabled:         c.WiFi2G.Enabled,
			Channel:         c.WiFi2G.Channel,
			Width:           router.ParseWidth(c.WiFi2G.Width),
			Mode:            router.ParseMode2G(c.WiFi2G.Mode),
			TxPower:         router.ParseTxPower(c.WiFi2G.TxPower),
			AirtimeFairness: c.WiFi2G.AirtimeFairness,
		},
		WiFi5G: router.WLANConfig{
			Enabled:         c.WiFi5G.Enabled,
			Channel:         c.WiFi5G.Channel,
			Width:           router.ParseWidth(c.WiFi5G.Width),
			Mode:            router.ParseMode5G(c.WiFi5G.Mode),
			TxPower:         router.ParseTxPower(c.WiFi5G.TxPower),
			MUMIMO:          c.WiFi5G.MUMIMO,
			AirtimeFairness: c.WiFi5G.AirtimeFairness,
		},
		DHCP: router.DHCPConfig{
			LeaseMinutes: c.DHCP.LeaseMinutes,
			DNSPrimary:   c.DHCP.DNSPrimary,
			DNSSecondary: c.DHCP.DNSSecondary,
		},
		Network: router.NetworkConfig{
			IGMPSnooping: c.Network.IGMPSnooping,
			HWNAT:        c.Network.HWNAT,
			QoSEnabled:   c.Network.QoSEnabled,
		},
	}
}

// ToReconcileOptions maps infrastructure YAML config into the application port DTO.
func (c *FileConfig) ToReconcileOptions(password string, dryRun, statusOnly bool) (ports.ReconcileOptions, error) {
	desired, err := c.resolveDesired()
	if err != nil {
		return ports.ReconcileOptions{}, err
	}
	return ports.ReconcileOptions{
		Password:            password,
		Desired:             desired,
		ScanEnabled:         c.Scanner.Enabled,
		AutoChannel2G:       c.Scanner.AutoChannel2G,
		AutoChannel5G:       c.Scanner.AutoChannel5G,
		MinScoreImprovement: c.Scanner.MinScoreImprovement,
		Candidates2G:        c.Scanner.Candidates2G,
		Candidates5G:        c.Scanner.Candidates5G,
		DryRun:              dryRun,
		StatusOnly:          statusOnly,
	}, nil
}
