package wifi

import (
	"math"
	"sort"
)

// ExcludeOwnRadio removes up to 1 neighbor entry matching the router's own radio
// on a band the host is not currently associated with (preventing self-interference ping-pong).
func ExcludeOwnRadio(neighbors []Network, band Band, ownChannel int) []Network {
	if ownChannel <= 0 {
		return neighbors
	}
	out := make([]Network, 0, len(neighbors))
	removed := false
	for _, n := range neighbors {
		if !removed && n.Band == band && n.Channel == ownChannel {
			removed = true
			continue
		}
		out = append(out, n)
	}
	return out
}

func signalWeight(rssi int) float64 {
	if rssi == 0 {
		// When OS redacts RSSI, assume moderate neighbor (~ -70 dBm).
		return 1.5
	}
	w := (float64(rssi) + 100.0) / 15.0
	if w < 0.25 {
		return 0.25
	}
	return w
}

// Score2G computes interference scores for candidate 2.4 GHz channels (lower = cleaner).
// Accounts for 2.4 GHz adjacent-channel overlap within ±4 channels (or ±6 for 40 MHz neighbors).
func Score2G(neighbors []Network, candidates []int) []ChannelScore {
	scores := make([]ChannelScore, 0, len(candidates))
	for _, cand := range candidates {
		total := 0.0
		for _, n := range neighbors {
			if n.Band != Band2G {
				continue
			}
			dist := math.Abs(float64(cand - n.Channel))
			span := 5.0
			if n.Width >= 40 {
				span = 7.0
			}
			if dist < span {
				overlap := (span - dist) / span
				total += overlap * signalWeight(n.Signal)
			}
		}
		scores = append(scores, ChannelScore{
			Channel: cand,
			Score:   math.Round(total*100) / 100,
		})
	}
	sort.SliceStable(scores, func(i, j int) bool { return scores[i].Score < scores[j].Score })
	return scores
}

func block5G(ch int) int {
	switch {
	case ch >= 36 && ch <= 48:
		return 36
	case ch >= 52 && ch <= 64:
		return 52
	case ch >= 100 && ch <= 112:
		return 100
	case ch >= 116 && ch <= 128:
		return 116
	case ch >= 132 && ch <= 144:
		return 132
	case ch >= 149 && ch <= 161:
		return 149
	default:
		return ch
	}
}

// Score5G computes interference scores for candidate 5 GHz channels (lower = cleaner).
// Penalizes same-channel overlap heavily and same 80 MHz block overlap moderately.
func Score5G(neighbors []Network, candidates []int) []ChannelScore {
	scores := make([]ChannelScore, 0, len(candidates))
	for _, cand := range candidates {
		total := 0.0
		candBlock := block5G(cand)
		for _, n := range neighbors {
			if n.Band != Band5G {
				continue
			}
			w := signalWeight(n.Signal)
			if n.Channel == cand {
				total += w * 2.0
			} else if block5G(n.Channel) == candBlock {
				total += w * 1.2
			}
		}
		scores = append(scores, ChannelScore{
			Channel: cand,
			Score:   math.Round(total*100) / 100,
		})
	}
	sort.SliceStable(scores, func(i, j int) bool { return scores[i].Score < scores[j].Score })
	return scores
}

// PickChannel selects the optimal channel while applying hysteresis against currentChannel.
func PickChannel(band Band, scores []ChannelScore, currentChannel int, minImprovement float64) ChannelDecision {
	dec := ChannelDecision{
		Band:           band,
		ChosenChannel:  currentChannel,
		CurrentChannel: currentChannel,
		Scores:         scores,
	}
	if len(scores) == 0 {
		return dec
	}
	best := scores[0]
	dec.BestScore = best.Score

	foundCurrent := false
	for _, s := range scores {
		if s.Channel == currentChannel {
			dec.CurrentScore = s.Score
			foundCurrent = true
			break
		}
	}
	if !foundCurrent {
		// Current channel is outside our clean candidates (e.g., Auto=0 or overlapping ch 7).
		dec.CurrentScore = -1
		dec.ChosenChannel = best.Channel
		dec.Switched = true
		return dec
	}
	if best.Channel != currentChannel && (dec.CurrentScore-best.Score) >= minImprovement {
		dec.ChosenChannel = best.Channel
		dec.Switched = true
	}
	return dec
}
