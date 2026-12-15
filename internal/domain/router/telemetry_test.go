package router_test

import (
	"reflect"
	"testing"

	"github.com/sosalejandro/archer-opt/internal/domain/router"
)

func TestRate(t *testing.T) {
	cases := []struct {
		name      string
		prev, cur uint64
		seconds   float64
		want      float64
	}{
		{"steady", 1000, 3000, 10, 200},
		{"counter reset yields zero", 5000, 100, 10, 0},
		{"no elapsed time yields zero", 1000, 2000, 0, 0},
		{"no change", 42, 42, 5, 0},
	}
	for _, tc := range cases {
		if got := router.Rate(tc.prev, tc.cur, tc.seconds); got != tc.want {
			t.Errorf("%s: got %v; want %v", tc.name, got, tc.want)
		}
	}
}

func clients(ips ...string) []router.Client {
	out := make([]router.Client, 0, len(ips))
	for _, ip := range ips {
		out = append(out, router.Client{IP: ip})
	}
	return out
}

func TestDetectEvents(t *testing.T) {
	base := router.Telemetry{UptimeTicks: 1000, WANUp: true, Clients: clients("192.168.0.2", "192.168.0.3")}
	cases := []struct {
		name string
		cur  router.Telemetry
		want []string
	}{
		{"nothing changed", router.Telemetry{UptimeTicks: 1010, WANUp: true, Clients: clients("192.168.0.2", "192.168.0.3")}, nil},
		{"reboot when uptime drops", router.Telemetry{UptimeTicks: 20, WANUp: true, Clients: clients("192.168.0.2", "192.168.0.3")}, []string{router.EventReboot}},
		{"wan goes down", router.Telemetry{UptimeTicks: 1010, WANUp: false, Clients: clients("192.168.0.2", "192.168.0.3")}, []string{router.EventWANDown}},
		{"client joins", router.Telemetry{UptimeTicks: 1010, WANUp: true, Clients: clients("192.168.0.2", "192.168.0.3", "192.168.0.9")}, []string{router.EventClientsChanged}},
		{"client set swapped keeps count", router.Telemetry{UptimeTicks: 1010, WANUp: true, Clients: clients("192.168.0.2", "192.168.0.9")}, []string{router.EventClientsChanged}},
	}
	for _, tc := range cases {
		got := router.DetectEvents(base, tc.cur)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %v; want %v", tc.name, got, tc.want)
		}
	}
	down := base
	down.WANUp = false
	if got := router.DetectEvents(down, base); !reflect.DeepEqual(got, []string{router.EventWANUp}) {
		t.Errorf("wan recovery: got %v", got)
	}
}
