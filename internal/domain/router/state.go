package router

import (
	"fmt"
	"strings"
)

// ChannelWidth represents wireless channel width.
type ChannelWidth int

const (
	WidthAuto  ChannelWidth = 0
	Width20MHz ChannelWidth = 1
	Width40MHz ChannelWidth = 2
	Width80MHz ChannelWidth = 3
)

func ParseWidth(s string) ChannelWidth {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "20", "20mhz":
		return Width20MHz
	case "40", "40mhz":
		return Width40MHz
	case "80", "80mhz":
		return Width80MHz
	default:
		return WidthAuto
	}
}

func (w ChannelWidth) String() string {
	switch w {
	case Width20MHz:
		return "20MHz"
	case Width40MHz:
		return "40MHz"
	case Width80MHz:
		return "80MHz"
	default:
		return "Auto"
	}
}

// TxPower represents wireless transmit power level.
type TxPower int

const (
	PowerHigh   TxPower = 1
	PowerMedium TxPower = 2
	PowerLow    TxPower = 3
)

func ParseTxPower(s string) TxPower {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "low":
		return PowerLow
	case "medium", "mid":
		return PowerMedium
	default:
		return PowerHigh
	}
}

func (p TxPower) String() string {
	switch p {
	case PowerHigh:
		return "High"
	case PowerMedium:
		return "Medium"
	case PowerLow:
		return "Low"
	default:
		return fmt.Sprintf("%d", int(p))
	}
}

// WirelessMode represents 802.11 PHY mode enum values.
type WirelessMode int

const (
	Mode2GN    WirelessMode = 4
	Mode2GBGN  WirelessMode = 5
	Mode2GGN   WirelessMode = 6
	Mode5GAN   WirelessMode = 103
	Mode5GANAC WirelessMode = 104
	Mode5GNAC  WirelessMode = 105
)

func ParseMode2G(s string) WirelessMode {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "n":
		return Mode2GN
	case "gn":
		return Mode2GGN
	default:
		return Mode2GBGN
	}
}

func ParseMode5G(s string) WirelessMode {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "an":
		return Mode5GAN
	case "nac":
		return Mode5GNAC
	default:
		return Mode5GANAC
	}
}

// LinkMode represents Ethernet PHY negotiated speed/duplex.
type LinkMode int

const (
	LinkAuto   LinkMode = 0
	Link10MF   LinkMode = 1
	Link10MH   LinkMode = 2
	Link100MF  LinkMode = 3
	Link100MH  LinkMode = 4
	Link1000MF LinkMode = 5
	Link1000MH LinkMode = 6
)

func (m LinkMode) String() string {
	switch m {
	case Link10MF:
		return "10 Mbps Full"
	case Link10MH:
		return "10 Mbps Half"
	case Link100MF:
		return "100 Mbps Full"
	case Link100MH:
		return "100 Mbps Half"
	case Link1000MF:
		return "1000 Mbps Full (Gigabit)"
	case Link1000MH:
		return "1000 Mbps Half"
	default:
		return fmt.Sprintf("Auto/Unknown (%d)", int(m))
	}
}

// WLANConfig is a value object for a single Wi-Fi radio band (2.4 GHz or 5 GHz).
type WLANConfig struct {
	Enabled         bool
	Channel         int
	Width           ChannelWidth
	Mode            WirelessMode
	TxPower         TxPower
	MUMIMO          bool
	AirtimeFairness bool
}

// DHCPConfig holds LAN DHCP server settings.
type DHCPConfig struct {
	LeaseMinutes int
	DNSPrimary   string
	DNSSecondary string
}

// NetworkConfig holds L2/L3 acceleration and multicast settings.
type NetworkConfig struct {
	IGMPSnooping bool
	HWNAT        bool
	QoSEnabled   bool
}

// State is the aggregate root representing the router's observed configuration & status.
type State struct {
	Model       string
	Firmware    string
	WANIP       string
	WANGateway  string
	WANLinkMode LinkMode
	WiFi2G      WLANConfig
	WiFi5G      WLANConfig
	DHCP        DHCPConfig
	Network     NetworkConfig
	NAT         NATConfig
	AutoUpdate  bool
}

// DesiredState represents the target configuration computed from YAML + spectrum analysis.
type DesiredState struct {
	WiFi2G  WLANConfig
	WiFi5G  WLANConfig
	DHCP    DHCPConfig
	Network NetworkConfig
	NAT     DesiredNAT
	// AutoUpdate nil leaves the router's automatic firmware update untouched.
	AutoUpdate *bool
}

// ChangeKind identifies which subsystem of the router a Change modifies.
type ChangeKind string

const (
	ChangeDHCP         ChangeKind = "dhcp"
	ChangeIGMPSnooping ChangeKind = "igmp_snooping"
	ChangeHWNAT        ChangeKind = "hw_nat"
	ChangeALG          ChangeKind = "nat_alg"
	ChangeUPnP         ChangeKind = "upnp"
	ChangeAutoUpdate   ChangeKind = "auto_update"
	ChangeQoS          ChangeKind = "qos"
	ChangeWiFi2G       ChangeKind = "wifi_2g"
	ChangeWiFi5G       ChangeKind = "wifi_5g"
)

// Change is a domain command describing one atomic router configuration update.
type Change struct {
	Kind        ChangeKind
	Description string
	DHCP        *DHCPConfig
	BoolValue   *bool
	WLAN        *WLANConfig
	ALG         map[ALGName]bool
}
