package router_test

import (
	"testing"

	"github.com/sosalejandro/archer-opt/internal/domain/router"
)

func TestPlanChanges_AutoUpdate(t *testing.T) {
	cases := []struct {
		name    string
		current bool
		desired *bool
		want    int
	}{
		{"undeclared leaves router alone", true, nil, 0},
		{"already matching", false, boolPtr(false), 0},
		{"disable when on", true, boolPtr(false), 1},
		{"enable when off", false, boolPtr(true), 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var changes []router.Change
			for _, c := range router.PlanChanges(
				router.State{AutoUpdate: tc.current},
				router.DesiredState{AutoUpdate: tc.desired}) {
				if c.Kind == router.ChangeAutoUpdate {
					changes = append(changes, c)
				}
			}
			if len(changes) != tc.want {
				t.Fatalf("got %d auto_update changes; want %d", len(changes), tc.want)
			}
			if tc.want == 1 && (changes[0].BoolValue == nil || *changes[0].BoolValue != *tc.desired) {
				t.Errorf("change must carry the desired value %v", *tc.desired)
			}
		})
	}
}

func TestPlanChanges_AutoUpdateBeforeWiFi(t *testing.T) {
	changes := router.PlanChanges(
		router.State{AutoUpdate: true},
		router.DesiredState{AutoUpdate: boolPtr(false), WiFi5G: router.WLANConfig{Enabled: true, Channel: 36}})
	last := changes[len(changes)-1]
	if last.Kind != router.ChangeWiFi5G {
		t.Errorf("Wi-Fi 5G must stay last; last is %s", last.Kind)
	}
}
