package router

// Telemetry events a sample can raise by comparing two consecutive readings.
const (
	EventReboot         = "reboot"
	EventWANDown        = "wan_down"
	EventWANUp          = "wan_up"
	EventClientsChanged = "clients_changed"
)

// Client is a LAN device holding a DHCP lease.
type Client struct {
	IP       string `json:"ip"`
	MAC      string `json:"mac"`
	Hostname string `json:"hostname"`
}

// Telemetry is a point in time reading of the router's runtime counters (not its configuration).
type Telemetry struct {
	// UptimeTicks is the router's own uptime counter. It is not seconds: the Archer C64 advances
	// it ~60 times per second, so it is only meaningful for detecting resets (reboots).
	UptimeTicks int
	WANUp       bool
	WANIP       string
	InOctets    uint64
	OutOctets   uint64
	InPkts      uint64
	OutPkts     uint64
	// OutRate is the WAN transmit rate the router itself reports.
	OutRate uint64
	Clients []Client
}

// Rate returns the per second rate between two counter readings.
// A counter that went backwards (reset) or a non positive interval yields 0.
func Rate(prev, cur uint64, seconds float64) float64 {
	if seconds <= 0 || cur < prev {
		return 0
	}
	return float64(cur-prev) / seconds
}

// DetectEvents lists what changed between two readings, in a stable order.
func DetectEvents(prev, cur Telemetry) []string {
	var ev []string
	if cur.UptimeTicks < prev.UptimeTicks {
		ev = append(ev, EventReboot)
	}
	switch {
	case prev.WANUp && !cur.WANUp:
		ev = append(ev, EventWANDown)
	case !prev.WANUp && cur.WANUp:
		ev = append(ev, EventWANUp)
	}
	if !sameClients(prev.Clients, cur.Clients) {
		ev = append(ev, EventClientsChanged)
	}
	return ev
}

func sameClients(a, b []Client) bool {
	if len(a) != len(b) {
		return false
	}
	seen := make(map[string]int, len(a))
	for _, c := range a {
		seen[c.IP+"|"+c.MAC]++
	}
	for _, c := range b {
		k := c.IP + "|" + c.MAC
		if seen[k] == 0 {
			return false
		}
		seen[k]--
	}
	return true
}
