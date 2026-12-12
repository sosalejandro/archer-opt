package wifi_test

import (
	"testing"

	"github.com/sosalejandro/archer-opt/internal/domain/wifi"
)

func TestScore2G_AvoidsAdjacentOverlap(t *testing.T) {
	neighbors := []wifi.Network{
		{Band: wifi.Band2G, Channel: 7, Width: 20, Signal: -55},
		{Band: wifi.Band2G, Channel: 6, Width: 20, Signal: -65},
	}

	scores := wifi.Score2G(neighbors, []int{1, 6, 11})
	if len(scores) != 3 {
		t.Fatalf("expected 3 scores, got %d", len(scores))
	}
	if scores[0].Channel != 1 {
		t.Errorf("expected channel 1 to be cleanest, got ch %d (scores=%+v)", scores[0].Channel, scores)
	}
	if scores[0].Score != 0 {
		t.Errorf("expected channel 1 score 0.0, got %.2f", scores[0].Score)
	}
	if scores[2].Channel != 6 {
		t.Errorf("expected channel 6 to be most congested, got ch %d (scores=%+v)", scores[2].Channel, scores)
	}
}

func TestScore5G_Penalizes80MHzBlockOverlap(t *testing.T) {
	neighbors := []wifi.Network{
		{Band: wifi.Band5G, Channel: 44, Width: 80, Signal: -60},
		{Band: wifi.Band5G, Channel: 44, Width: 80, Signal: -65},
	}

	scores := wifi.Score5G(neighbors, []int{36, 44, 149, 157})
	// Upper UNII-3 block (149, 157) should have 0 interference; lower block (36, 44) should be penalized.
	if scores[0].Score != 0 || (scores[0].Channel != 149 && scores[0].Channel != 157) {
		t.Errorf("expected clean UNII-3 channel (149/157), got %+v", scores)
	}
	if scores[len(scores)-1].Channel != 44 {
		t.Errorf("expected ch 44 to have highest score, got %+v", scores)
	}
}

func TestPickChannel_HysteresisPreventsFlapping(t *testing.T) {
	scores := []wifi.ChannelScore{
		{Channel: 11, Score: 1.0},
		{Channel: 1, Score: 2.2},
		{Channel: 6, Score: 4.5},
	}

	// Difference is 1.2 < minImprovement (2.0) -> stay on ch 1
	dec := wifi.PickChannel(wifi.Band2G, scores, 1, 2.0)
	if dec.Switched || dec.ChosenChannel != 1 {
		t.Errorf("expected hysteresis to keep ch 1, got %+v", dec)
	}

	// Difference is 3.5 >= minImprovement (2.0) -> switch from ch 6 to ch 11
	dec2 := wifi.PickChannel(wifi.Band2G, scores, 6, 2.0)
	if !dec2.Switched || dec2.ChosenChannel != 11 {
		t.Errorf("expected switch to ch 11, got %+v", dec2)
	}

	// Current channel is Auto (0) -> always switch to cleanest candidate
	decAuto := wifi.PickChannel(wifi.Band2G, scores, 0, 2.0)
	if !decAuto.Switched || decAuto.ChosenChannel != 11 {
		t.Errorf("expected Auto (0) to switch to ch 11, got %+v", decAuto)
	}
}

func TestExcludeOwnRadio_RemovesOnlyOneMatch(t *testing.T) {
	neighbors := []wifi.Network{
		{Band: wifi.Band2G, Channel: 1, Width: 20},
		{Band: wifi.Band2G, Channel: 1, Width: 20},
		{Band: wifi.Band5G, Channel: 44, Width: 80},
	}
	filtered := wifi.ExcludeOwnRadio(neighbors, wifi.Band2G, 1)
	if len(filtered) != 2 {
		t.Fatalf("expected 2 remaining neighbors, got %d: %+v", len(filtered), filtered)
	}
	count2GCh1 := 0
	for _, n := range filtered {
		if n.Band == wifi.Band2G && n.Channel == 1 {
			count2GCh1++
		}
	}
	if count2GCh1 != 1 {
		t.Errorf("expected exactly 1 remaining 2.4G ch1 neighbor, got %d", count2GCh1)
	}
}
