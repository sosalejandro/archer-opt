package config

import (
	"fmt"

	"github.com/sosalejandro/archer-opt/internal/domain/router"
	"github.com/sosalejandro/archer-opt/internal/domain/vpn"
)

// NATSection declares NAT helpers to manage. Absent values leave the router untouched.
type NATSection struct {
	UPnP       *bool    `yaml:"upnp"`
	ALGDisable []string `yaml:"alg_disable"`
}

// MaintenanceSection holds router housekeeping toggles. Absent values leave the router untouched.
type MaintenanceSection struct {
	AutoFirmwareUpdate *bool `yaml:"auto_firmware_update"`
}

// VPNSection lists the user defined VPN profiles and which of them are enabled.
type VPNSection struct {
	Enabled  []string            `yaml:"enabled"`
	Profiles []VPNProfileSection `yaml:"profiles"`
}

type VPNProfileSection struct {
	Name     string             `yaml:"name"`
	Requires VPNRequiresSection `yaml:"requires"`
}

type VPNRequiresSection struct {
	ALGDisable []string `yaml:"alg_disable"`
	HWNAT      *bool    `yaml:"hw_nat"`
	UPnP       *bool    `yaml:"upnp"`
}

func parseALGs(names []string) ([]router.ALGName, error) {
	out := make([]router.ALGName, 0, len(names))
	for _, n := range names {
		a, err := router.ParseALG(n)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

func (c *FileConfig) desiredNAT() (router.DesiredNAT, error) {
	algs, err := parseALGs(c.NAT.ALGDisable)
	if err != nil {
		return router.DesiredNAT{}, fmt.Errorf("nat.alg_disable: %w", err)
	}
	d := router.DesiredNAT{UPnP: c.NAT.UPnP, ALG: make(map[router.ALGName]bool, len(algs))}
	for _, a := range algs {
		d.ALG[a] = false
	}
	return d, nil
}

func (c *FileConfig) vpnCatalog() ([]vpn.Profile, error) {
	catalog := make([]vpn.Profile, 0, len(c.VPN.Profiles))
	for _, p := range c.VPN.Profiles {
		algs, err := parseALGs(p.Requires.ALGDisable)
		if err != nil {
			return nil, fmt.Errorf("vpn profile %q: %w", p.Name, err)
		}
		catalog = append(catalog, vpn.Profile{
			Name:     p.Name,
			Requires: vpn.Requirements{DisableALG: algs, HWNAT: p.Requires.HWNAT, UPnP: p.Requires.UPnP},
		})
	}
	return catalog, nil
}

// resolveDesired builds the desired state from YAML and merges the enabled VPN profiles on top.
func (c *FileConfig) resolveDesired() (router.DesiredState, error) {
	base := c.baseDesired()
	nat, err := c.desiredNAT()
	if err != nil {
		return router.DesiredState{}, err
	}
	base.NAT = nat
	base.AutoUpdate = c.Maintenance.AutoFirmwareUpdate

	catalog, err := c.vpnCatalog()
	if err != nil {
		return router.DesiredState{}, err
	}
	enabled, err := vpn.Select(catalog, c.VPN.Enabled)
	if err != nil {
		return router.DesiredState{}, err
	}
	return vpn.Apply(base, enabled)
}
