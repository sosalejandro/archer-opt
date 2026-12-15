package tplink

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sosalejandro/archer-opt/internal/domain/router"
)

const (
	blockALG        = "17|1,0,0"  // NAT helpers
	blockUPnP       = "19|1,0,0"  // IGD / UPnP
	blockAutoUpdate = "120|1,0,0" // automatic firmware update
)

// algField maps a domain ALG to the router field that toggles it.
var algField = map[router.ALGName]string{
	router.ALGFTP:   "ftpAlgEnable",
	router.ALGH323:  "h323AlgEnable",
	router.ALGIPsec: "ipsecAlgEnable",
	router.ALGL2TP:  "l2tpAlgEnable",
	router.ALGPPTP:  "pptpAlgEnable",
	router.ALGRTSP:  "rtspAlgEnable",
	router.ALGSIP:   "sipAlgEnable",
	router.ALGTFTP:  "tftpAlgEnable",
}

// parseNAT builds the NAT view from raw blocks. ALGs the router did not report stay absent.
func parseNAT(blocks map[string]map[string]string) router.NATConfig {
	nat := router.NATConfig{
		UPnP: blocks[blockUPnP]["igdEnable"] == "1",
		ALG:  make(map[router.ALGName]bool),
	}
	for name, field := range algField {
		if v, ok := blocks[blockALG][field]; ok {
			nat.ALG[name] = v == "1"
		}
	}
	return nat
}

func serializeALG(ch router.Change) (string, error) {
	if len(ch.ALG) == 0 {
		return "", fmt.Errorf("missing ALG payload")
	}
	type kv struct {
		field string
		on    bool
	}
	items := make([]kv, 0, len(ch.ALG))
	for name, on := range ch.ALG {
		field, ok := algField[name]
		if !ok {
			return "", fmt.Errorf("router has no field for ALG %q", name)
		}
		items = append(items, kv{field, on})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].field < items[j].field })
	var b strings.Builder
	b.WriteString("id " + blockALG + "\r\n")
	for _, it := range items {
		b.WriteString(fmt.Sprintf("%s %d\r\n", it.field, boolInt(it.on)))
	}
	return b.String(), nil
}

func serializeUPnP(ch router.Change) (string, error) {
	if ch.BoolValue == nil {
		return "", fmt.Errorf("missing UPnP bool value")
	}
	return fmt.Sprintf("id %s\r\nigdEnable %d\r\n", blockUPnP, boolInt(*ch.BoolValue)), nil
}

func parseAutoUpdate(blocks map[string]map[string]string) bool {
	return blocks[blockAutoUpdate]["enable"] == "1"
}

func serializeAutoUpdate(ch router.Change) (string, error) {
	if ch.BoolValue == nil {
		return "", fmt.Errorf("missing auto update bool value")
	}
	return fmt.Sprintf("id %s\r\nenable %d\r\n", blockAutoUpdate, boolInt(*ch.BoolValue)), nil
}
