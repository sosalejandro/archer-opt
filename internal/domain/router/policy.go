package router

import "fmt"

// PlanChanges computes the minimal ordered list of changes needed to reconcile
// current router state with desired state.
// Ordering invariant: Wi-Fi 5 GHz is always applied LAST so clients connected
// over 5 GHz don't lose connectivity before earlier changes succeed.
func PlanChanges(current State, desired DesiredState) []Change {
	var changes []Change

	// 1. DHCP
	if desired.DHCP.LeaseMinutes > 0 && (current.DHCP.LeaseMinutes != desired.DHCP.LeaseMinutes ||
		(desired.DHCP.DNSPrimary != "" && current.DHCP.DNSPrimary != desired.DHCP.DNSPrimary) ||
		(desired.DHCP.DNSSecondary != "" && current.DHCP.DNSSecondary != desired.DHCP.DNSSecondary)) {
		d := desired.DHCP
		changes = append(changes, Change{
			Kind:        ChangeDHCP,
			Description: fmt.Sprintf("DHCP (lease=%dm, dns=%s/%s)", d.LeaseMinutes, d.DNSPrimary, d.DNSSecondary),
			DHCP:        &d,
		})
	}

	// 2. IGMP Snooping
	if current.Network.IGMPSnooping != desired.Network.IGMPSnooping {
		v := desired.Network.IGMPSnooping
		changes = append(changes, Change{
			Kind:        ChangeIGMPSnooping,
			Description: fmt.Sprintf("IGMP Snooping (%v -> %v)", current.Network.IGMPSnooping, v),
			BoolValue:   &v,
		})
	}

	// 3. Hardware NAT
	if current.Network.HWNAT != desired.Network.HWNAT {
		v := desired.Network.HWNAT
		changes = append(changes, Change{
			Kind:        ChangeHWNAT,
			Description: fmt.Sprintf("HW NAT (%v -> %v)", current.Network.HWNAT, v),
			BoolValue:   &v,
		})
	}

	// 3b. NAT helpers (ALG) and UPnP, only when declared
	changes = append(changes, planNAT(current.NAT, desired.NAT)...)
	changes = append(changes, planAutoUpdate(current.AutoUpdate, desired.AutoUpdate)...)

	// 4. QoS
	if current.Network.QoSEnabled != desired.Network.QoSEnabled {
		v := desired.Network.QoSEnabled
		changes = append(changes, Change{
			Kind:        ChangeQoS,
			Description: fmt.Sprintf("QoS (%v -> %v)", current.Network.QoSEnabled, v),
			BoolValue:   &v,
		})
	}

	// 5. Wi-Fi 2.4 GHz
	if current.WiFi2G.Enabled != desired.WiFi2G.Enabled ||
		current.WiFi2G.Channel != desired.WiFi2G.Channel ||
		current.WiFi2G.Width != desired.WiFi2G.Width ||
		current.WiFi2G.Mode != desired.WiFi2G.Mode ||
		current.WiFi2G.TxPower != desired.WiFi2G.TxPower ||
		current.WiFi2G.AirtimeFairness != desired.WiFi2G.AirtimeFairness {
		w := desired.WiFi2G
		changes = append(changes, Change{
			Kind: ChangeWiFi2G,
			Description: fmt.Sprintf("Wi-Fi 2.4G (ch=%d, width=%s, mode=%d, power=%s, ATF=%v)",
				w.Channel, w.Width, w.Mode, w.TxPower, w.AirtimeFairness),
			WLAN: &w,
		})
	}

	// 6. Wi-Fi 5 GHz (always last)
	if current.WiFi5G.Enabled != desired.WiFi5G.Enabled ||
		current.WiFi5G.Channel != desired.WiFi5G.Channel ||
		current.WiFi5G.Width != desired.WiFi5G.Width ||
		current.WiFi5G.Mode != desired.WiFi5G.Mode ||
		current.WiFi5G.TxPower != desired.WiFi5G.TxPower ||
		current.WiFi5G.MUMIMO != desired.WiFi5G.MUMIMO ||
		current.WiFi5G.AirtimeFairness != desired.WiFi5G.AirtimeFairness {
		w := desired.WiFi5G
		changes = append(changes, Change{
			Kind: ChangeWiFi5G,
			Description: fmt.Sprintf("Wi-Fi 5G (ch=%d, width=%s, mode=%d, power=%s, MU-MIMO=%v, ATF=%v)",
				w.Channel, w.Width, w.Mode, w.TxPower, w.MUMIMO, w.AirtimeFairness),
			WLAN: &w,
		})
	}

	return changes
}
