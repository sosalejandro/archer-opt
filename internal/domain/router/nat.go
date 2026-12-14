package router

import (
	"fmt"
	"sort"
	"strings"
)

// ALGName identifies an Application Layer Gateway (connection-tracking helper) on the router.
type ALGName string

const (
	ALGFTP   ALGName = "ftp"
	ALGH323  ALGName = "h323"
	ALGIPsec ALGName = "ipsec"
	ALGL2TP  ALGName = "l2tp"
	ALGPPTP  ALGName = "pptp"
	ALGRTSP  ALGName = "rtsp"
	ALGSIP   ALGName = "sip"
	ALGTFTP  ALGName = "tftp"
)

var knownALGs = map[ALGName]struct{}{
	ALGFTP: {}, ALGH323: {}, ALGIPsec: {}, ALGL2TP: {}, ALGPPTP: {}, ALGRTSP: {}, ALGSIP: {}, ALGTFTP: {},
}

// ParseALG validates and normalizes a user supplied ALG name.
func ParseALG(s string) (ALGName, error) {
	n := ALGName(strings.ToLower(strings.TrimSpace(s)))
	if _, ok := knownALGs[n]; !ok {
		return "", fmt.Errorf("unknown ALG %q", s)
	}
	return n, nil
}

// NATConfig is the observed NAT-helper configuration. ALG only holds the helpers the router reported.
type NATConfig struct {
	UPnP bool
	ALG  map[ALGName]bool
}

// EnabledALGs returns the enabled helpers in a stable (sorted) order.
func (n NATConfig) EnabledALGs() []ALGName {
	var out []ALGName
	for name, on := range n.ALG {
		if on {
			out = append(out, name)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// DesiredNAT declares only what must be managed: a nil UPnP and absent ALG entries are left untouched.
type DesiredNAT struct {
	UPnP *bool
	ALG  map[ALGName]bool
}

func planNAT(cur NATConfig, want DesiredNAT) []Change {
	var changes []Change

	diff := make(map[ALGName]bool)
	for name, on := range want.ALG {
		// A helper the router did not report cannot be proven aligned, so it is applied.
		if have, ok := cur.ALG[name]; !ok || have != on {
			diff[name] = on
		}
	}
	if len(diff) > 0 {
		names := make([]string, 0, len(diff))
		for n := range diff {
			names = append(names, string(n))
		}
		sort.Strings(names)
		parts := make([]string, len(names))
		for i, n := range names {
			parts[i] = fmt.Sprintf("%s=%s", n, onOff(diff[ALGName(n)]))
		}
		changes = append(changes, Change{
			Kind:        ChangeALG,
			Description: "NAT ALG (" + strings.Join(parts, ", ") + ")",
			ALG:         diff,
		})
	}

	if want.UPnP != nil && cur.UPnP != *want.UPnP {
		v := *want.UPnP
		changes = append(changes, Change{
			Kind:        ChangeUPnP,
			Description: fmt.Sprintf("UPnP (%v -> %v)", cur.UPnP, v),
			BoolValue:   &v,
		})
	}
	return changes
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}
