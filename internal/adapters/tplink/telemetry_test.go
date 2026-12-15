package tplink

import "testing"

func TestParseTelemetry(t *testing.T) {
	blocks := map[string]map[string]string{
		blockWANStatus: {
			"status": "1", "ip": "172.16.0.239", "upTime": "55320",
			"inOctets": "11434176", "outOctets": "369285504",
			"inPkts": "30089", "outPkts": "434501", "outRates": "869959",
		},
		blockDHCPLeases: {
			"ip.0": "192.168.0.221", "mac.0": "66-7f-b3-18-17-26", "hostName.0": "Mac",
			"ip.1": "192.168.0.197", "mac.1": "e4-fa-c4-0e-d7-93", "hostName.1": "as-victus",
			"ip.2": "0.0.0.0", "mac.2": "00-00-00-00-00-00",
			"ip.3": "", "mac.3": "",
		},
	}
	tel := parseTelemetry(blocks)
	if !tel.WANUp || tel.WANIP != "172.16.0.239" || tel.UptimeTicks != 55320 {
		t.Errorf("wan fields wrong: %+v", tel)
	}
	if tel.InOctets != 11434176 || tel.OutOctets != 369285504 || tel.InPkts != 30089 || tel.OutPkts != 434501 || tel.OutRate != 869959 {
		t.Errorf("counters wrong: %+v", tel)
	}
	if len(tel.Clients) != 2 {
		t.Fatalf("empty slots must be skipped; got %d clients: %+v", len(tel.Clients), tel.Clients)
	}
	if tel.Clients[1].Hostname != "as-victus" || tel.Clients[1].MAC != "e4-fa-c4-0e-d7-93" {
		t.Errorf("client fields wrong: %+v", tel.Clients[1])
	}
}

func TestParseTelemetry_MissingFieldsDefaultToZero(t *testing.T) {
	tel := parseTelemetry(map[string]map[string]string{})
	if tel.WANUp || tel.UptimeTicks != 0 || tel.InOctets != 0 || len(tel.Clients) != 0 {
		t.Errorf("expected zero value, got %+v", tel)
	}
}
