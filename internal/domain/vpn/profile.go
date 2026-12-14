// Package vpn models VPN compatibility profiles: declarative router requirements that a
// VPN client needs (for example, "disable the IPsec ALG"). Profiles are data, so supporting a
// new VPN means adding a profile, not code.
package vpn

import (
	"fmt"

	"github.com/sosalejandro/archer-opt/internal/domain/router"
)

// Requirements are the router settings a VPN needs. Nil or empty fields mean "no requirement".
type Requirements struct {
	DisableALG []router.ALGName
	HWNAT      *bool
	UPnP       *bool
}

// Profile is a named set of requirements.
type Profile struct {
	Name     string
	Requires Requirements
}

// Select returns the catalog profiles named in enabled, preserving the enabled order.
func Select(catalog []Profile, enabled []string) ([]Profile, error) {
	byName := make(map[string]Profile, len(catalog))
	for _, p := range catalog {
		if _, dup := byName[p.Name]; dup {
			return nil, fmt.Errorf("duplicate vpn profile %q", p.Name)
		}
		byName[p.Name] = p
	}
	out := make([]Profile, 0, len(enabled))
	for _, name := range enabled {
		p, ok := byName[name]
		if !ok {
			return nil, fmt.Errorf("unknown vpn profile %q", name)
		}
		out = append(out, p)
	}
	return out, nil
}

type owned struct {
	profile string
	value   bool
}

// Apply merges the profiles' requirements onto base and returns a new DesiredState.
// Profile requirements win over base values. Two profiles that require opposite values
// for the same setting are a conflict. The input is never mutated.
func Apply(base router.DesiredState, profiles []Profile) (router.DesiredState, error) {
	out := base
	out.NAT.ALG = make(map[router.ALGName]bool, len(base.NAT.ALG))
	for k, v := range base.NAT.ALG {
		out.NAT.ALG[k] = v
	}

	var hwnat, upnp *owned
	for _, p := range profiles {
		for _, name := range p.Requires.DisableALG {
			out.NAT.ALG[name] = false
		}
		var err error
		if hwnat, err = claim("hw_nat", hwnat, p.Name, p.Requires.HWNAT); err != nil {
			return base, err
		}
		if upnp, err = claim("upnp", upnp, p.Name, p.Requires.UPnP); err != nil {
			return base, err
		}
	}
	if hwnat != nil {
		out.Network.HWNAT = hwnat.value
	}
	if upnp != nil {
		v := upnp.value
		out.NAT.UPnP = &v
	}
	return out, nil
}

func claim(setting string, prev *owned, profile string, want *bool) (*owned, error) {
	if want == nil {
		return prev, nil
	}
	if prev != nil && prev.value != *want {
		return nil, fmt.Errorf("vpn profiles conflict on %s: %q requires %v but %q requires %v",
			setting, prev.profile, prev.value, profile, *want)
	}
	if prev != nil {
		return prev, nil
	}
	return &owned{profile: profile, value: *want}, nil
}
