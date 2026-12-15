package tplink

import (
	"context"
	"strconv"

	"github.com/sosalejandro/archer-opt/internal/domain/router"
	"github.com/sosalejandro/archer-opt/internal/ports"
)

const (
	blockWANStatus  = "23|1,0,0" // WAN link status and counters
	blockDHCPLeases = "9|1,0,0"  // DHCP lease table
)

// maxLeaseSlots bounds the lease table scan; the Archer C64 reports a few hundred slots.
const maxLeaseSlots = 512

var _ ports.TelemetryGateway = (*GDPRClient)(nil)

func u64(m map[string]string, k string) uint64 {
	v, _ := strconv.ParseUint(m[k], 10, 64)
	return v
}

// parseTelemetry builds a reading from raw blocks. Missing fields read as zero.
func parseTelemetry(blocks map[string]map[string]string) router.Telemetry {
	wan := blocks[blockWANStatus]
	tel := router.Telemetry{
		UptimeTicks: atoi(wan, "upTime"),
		WANUp:       wan["status"] == "1",
		WANIP:       wan["ip"],
		InOctets:    u64(wan, "inOctets"),
		OutOctets:   u64(wan, "outOctets"),
		InPkts:      u64(wan, "inPkts"),
		OutPkts:     u64(wan, "outPkts"),
		OutRate:     u64(wan, "outRates"),
	}
	leases := blocks[blockDHCPLeases]
	for i := 0; i < maxLeaseSlots; i++ {
		idx := strconv.Itoa(i)
		ip := leases["ip."+idx]
		if ip == "" || ip == "0.0.0.0" {
			continue
		}
		tel.Clients = append(tel.Clients, router.Client{IP: ip, MAC: leases["mac."+idx], Hostname: leases["hostName."+idx]})
	}
	return tel
}

// ReadTelemetry reads WAN counters, uptime and the DHCP lease table.
func (c *GDPRClient) ReadTelemetry(ctx context.Context) (*router.Telemetry, error) {
	blocks, err := c.readBlocks(ctx, []string{blockWANStatus, blockDHCPLeases})
	if err != nil {
		return nil, err
	}
	tel := parseTelemetry(blocks)
	return &tel, nil
}
