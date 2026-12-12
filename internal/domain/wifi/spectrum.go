package wifi

// Band represents a wireless frequency band.
type Band string

const (
	Band2G Band = "2GHz"
	Band5G Band = "5GHz"
)

// Network is a value object describing an observed Wi-Fi BSSID/channel.
type Network struct {
	Band    Band
	Channel int
	Width   int // MHz: 20, 40, 80, 160
	Signal  int // dBm (negative, e.g. -65); 0 if redacted/unavailable
	Current bool
}

// ScanResult aggregates the host's active Wi-Fi association and nearby networks.
type ScanResult struct {
	Current   *Network
	Neighbors []Network
}

// ChannelScore pairs a candidate channel with its computed interference score (lower is cleaner).
type ChannelScore struct {
	Channel int
	Score   float64
}

// ChannelDecision records the result of evaluating candidate channels against a current channel.
type ChannelDecision struct {
	Band           Band
	ChosenChannel  int
	CurrentChannel int
	CurrentScore   float64
	BestScore      float64
	Switched       bool
	Scores         []ChannelScore
}
