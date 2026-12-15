package tplink

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/sosalejandro/archer-opt/internal/domain/router"
	"github.com/sosalejandro/archer-opt/internal/ports"
)

// GDPRClient implements ports.RouterGateway for TP-Link Archer C64 (Agile/GDPR HTTP API).
type GDPRClient struct {
	baseURL string
	http    *http.Client

	token     string
	nnHex     string
	eeHex     string
	seq       int
	aesKey    string
	aesIV     string
	aesKeyStr string
}

var _ ports.RouterGateway = (*GDPRClient)(nil)

func NewGDPRClient(baseURL string, timeout time.Duration) *GDPRClient {
	return &GDPRClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    &http.Client{Timeout: timeout},
	}
}

func (c *GDPRClient) post(ctx context.Context, path, body string) (int, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, strings.NewReader(body))
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Referer", c.baseURL+"/")
	req.Header.Set("Content-Type", "text/plain;charset=UTF-8")
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return resp.StatusCode, "", err
	}
	return resp.StatusCode, string(b), nil
}

func splitLines(s string) []string {
	s = strings.TrimSuffix(s, "\r\n")
	s = strings.TrimSuffix(s, "\n")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.Split(s, "\n")
}

func (c *GDPRClient) Login(ctx context.Context, password string) error {
	// Reset stale httpd session state (prevents HTTP 408 / HTTP_CLIENT_TIMEOUT).
	if req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/", nil); err == nil {
		if resp, err := c.http.Do(req); err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
	}
	_, _, _ = c.post(ctx, "/?code=16&asyn=0", "enable")

	// Step 1: auth challenge
	_, chText, err := c.post(ctx, "/?code=7&asyn=1", "")
	if err != nil {
		return fmt.Errorf("auth challenge: %w", err)
	}
	lines := splitLines(chText)
	if len(lines) < 5 || lines[0] != "00007" {
		return fmt.Errorf("unexpected auth challenge code=%q", lines[0])
	}
	preEnc := tpEncrypt(password, defaultKey, defaultDict)
	token := tpEncrypt(lines[3], preEnc, lines[4])

	// Step 2: submit token
	_, authText, err := c.post(ctx, "/?code=7&asyn=0&id="+url.QueryEscape(token), "")
	if err != nil {
		return fmt.Errorf("auth login: %w", err)
	}
	authLines := splitLines(authText)
	if len(authLines) == 0 || authLines[0] != "00000" {
		sub := ""
		if len(authLines) > 1 {
			sub = authLines[1]
		}
		return fmt.Errorf("router login rejected (code=%s sub=%s)", authLines[0], sub)
	}
	c.token = token

	// Step 3: fetch GDPR RSA parameters
	_, gpText, err := c.post(ctx, "/?code=16&asyn=0&id="+url.QueryEscape(token), "get")
	if err != nil {
		return fmt.Errorf("gdpr get: %w", err)
	}
	gpLines := splitLines(gpText)
	if len(gpLines) < 4 || gpLines[0] != "00000" {
		return fmt.Errorf("gdpr get failed: %v", gpLines)
	}
	seq, err := strconv.Atoi(strings.TrimSpace(gpLines[3]))
	if err != nil {
		return fmt.Errorf("invalid gdpr seq: %w", err)
	}
	c.eeHex = strings.TrimSpace(gpLines[1])
	c.nnHex = strings.TrimSpace(gpLines[2])
	c.seq = seq

	// Step 4: generate & sync AES session key
	c.aesKey, err = randDigits(16)
	if err != nil {
		return err
	}
	c.aesIV, err = randDigits(16)
	if err != nil {
		return err
	}
	c.aesKeyStr = fmt.Sprintf("k=%s&i=%s", c.aesKey, c.aesIV)
	encAES, err := rsaEncryptBlock(c.aesKeyStr, c.nnHex, c.eeHex)
	if err != nil {
		return fmt.Errorf("rsa encrypt aes key: %w", err)
	}
	_, spText, err := c.post(ctx, "/?code=16&asyn=0&id="+url.QueryEscape(token), "set "+encAES)
	if err != nil {
		return fmt.Errorf("gdpr set: %w", err)
	}
	spLines := splitLines(spText)
	if len(spLines) == 0 || spLines[0] != "00000" {
		return fmt.Errorf("gdpr set failed: %v", spLines)
	}
	return nil
}

func (c *GDPRClient) Logout(ctx context.Context) {
	if c.token == "" {
		return
	}
	_, _, _ = c.post(ctx, "/?code=11&asyn=0&id="+url.QueryEscape(c.token), "")
	c.token = ""
}

func (c *GDPRClient) gdprPost(ctx context.Context, code, asyn int, plain string) (string, error) {
	data, err := aesEncrypt(plain, c.aesKey, c.aesIV)
	if err != nil {
		return "", err
	}
	sign, err := rsaEncryptMulti(fmt.Sprintf("%s&s=%d", c.aesKeyStr, c.seq+len(data)), c.nnHex, c.eeHex)
	if err != nil {
		return "", err
	}
	body := "sign=" + sign + "\r\ndata=" + data
	path := fmt.Sprintf("/?code=%d&asyn=%d&id=%s", code, asyn, url.QueryEscape(c.token))
	status, text, err := c.post(ctx, path, body)
	if err != nil {
		return "", err
	}
	if status != http.StatusOK {
		return "", fmt.Errorf("router HTTP %d on code=%d", status, code)
	}
	return aesDecrypt(text, c.aesKey, c.aesIV)
}

func (c *GDPRClient) readBlocks(ctx context.Context, blocks []string) (map[string]map[string]string, error) {
	raw, err := c.gdprPost(ctx, 2, 1, strings.Join(blocks, "#"))
	if err != nil {
		return nil, err
	}
	lines := splitLines(raw)
	if len(lines) == 0 || lines[0] != "00000" {
		return nil, fmt.Errorf("router read error code=%q", lines[0])
	}
	out := make(map[string]map[string]string)
	var curID string
	for _, line := range lines[1:] {
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "id ") {
			curID = strings.TrimSpace(strings.TrimPrefix(line, "id "))
			if out[curID] == nil {
				out[curID] = make(map[string]string)
			}
			continue
		}
		if curID == "" {
			continue
		}
		parts := strings.SplitN(line, " ", 2)
		if len(parts) == 2 {
			val := parts[1]
			sub := strings.SplitN(val, " ", 2)
			if len(sub) == 2 {
				if _, err := strconv.Atoi(sub[0]); err == nil {
					out[curID][parts[0]+"."+sub[0]] = decodeVal(sub[1])
					continue
				}
			}
			out[curID][parts[0]] = decodeVal(val)
		}
	}
	return out, nil
}

func decodeVal(v string) string {
	u, err := url.PathUnescape(v)
	if err != nil {
		return v
	}
	return u
}

func atoi(m map[string]string, k string) int {
	v, _ := strconv.Atoi(m[k])
	return v
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (c *GDPRClient) ReadState(ctx context.Context) (*router.State, error) {
	blocks, err := c.readBlocks(ctx, []string{
		"0|1,0,0",  // DEVICE
		"8|1,0,0",  // DHCPS
		"23|1,0,0", // LINK_STATUS
		"32|1,0,0", // WLAN 2.4G
		"32|2,0,0", // WLAN 5G
		"56|1,0,0", // QOS
		"57|1,0,0", // HW_NAT
		"60|1,0,0", // ETHERNET_INFO
		"90|1,0,0", // IGMP_SNOOPING
		blockALG,
		blockUPnP,
		blockAutoUpdate,
	})
	if err != nil {
		return nil, err
	}
	return &router.State{
		Model:       blocks["0|1,0,0"]["modelName"] + " v" + blocks["0|1,0,0"]["modelVer"],
		Firmware:    blocks["0|1,0,0"]["softVer"],
		WANIP:       blocks["23|1,0,0"]["ip"],
		WANGateway:  blocks["23|1,0,0"]["gateway"],
		WANLinkMode: router.LinkMode(atoi(blocks["60|1,0,0"], "mode.4")),
		WiFi2G: router.WLANConfig{
			Enabled:         atoi(blocks["32|1,0,0"], "bEnabled") == 1,
			Channel:         atoi(blocks["32|1,0,0"], "uChannel"),
			Width:           router.ChannelWidth(atoi(blocks["32|1,0,0"], "uChannelWidth")),
			Mode:            router.WirelessMode(atoi(blocks["32|1,0,0"], "uBgnMode")),
			TxPower:         router.TxPower(atoi(blocks["32|1,0,0"], "uPower")),
			MUMIMO:          atoi(blocks["32|1,0,0"], "bMumimo") == 1,
			AirtimeFairness: atoi(blocks["32|1,0,0"], "bAtf") == 1,
		},
		WiFi5G: router.WLANConfig{
			Enabled:         atoi(blocks["32|2,0,0"], "bEnabled") == 1,
			Channel:         atoi(blocks["32|2,0,0"], "uChannel"),
			Width:           router.ChannelWidth(atoi(blocks["32|2,0,0"], "uChannelWidth")),
			Mode:            router.WirelessMode(atoi(blocks["32|2,0,0"], "uBgnMode")),
			TxPower:         router.TxPower(atoi(blocks["32|2,0,0"], "uPower")),
			MUMIMO:          atoi(blocks["32|2,0,0"], "bMumimo") == 1,
			AirtimeFairness: atoi(blocks["32|2,0,0"], "bAtf") == 1,
		},
		DHCP: router.DHCPConfig{
			LeaseMinutes: atoi(blocks["8|1,0,0"], "leaseTime"),
			DNSPrimary:   blocks["8|1,0,0"]["dns.0"],
			DNSSecondary: blocks["8|1,0,0"]["dns.1"],
		},
		Network: router.NetworkConfig{
			IGMPSnooping: atoi(blocks["90|1,0,0"], "enable") == 1,
			HWNAT:        atoi(blocks["57|1,0,0"], "enable") == 1,
			QoSEnabled:   atoi(blocks["56|1,0,0"], "enable") == 1,
		},
		NAT:        parseNAT(blocks),
		AutoUpdate: parseAutoUpdate(blocks),
	}, nil
}

func serializeChange(ch router.Change) (string, error) {
	switch ch.Kind {
	case router.ChangeDHCP:
		if ch.DHCP == nil {
			return "", fmt.Errorf("missing DHCP payload")
		}
		var b strings.Builder
		b.WriteString("id 8|1,0,0\r\n")
		b.WriteString(fmt.Sprintf("leaseTime %d\r\n", ch.DHCP.LeaseMinutes))
		if ch.DHCP.DNSPrimary != "" {
			b.WriteString(fmt.Sprintf("dns 0 %s\r\n", ch.DHCP.DNSPrimary))
		}
		if ch.DHCP.DNSSecondary != "" {
			b.WriteString(fmt.Sprintf("dns 1 %s\r\n", ch.DHCP.DNSSecondary))
		}
		return b.String(), nil
	case router.ChangeIGMPSnooping:
		if ch.BoolValue == nil {
			return "", fmt.Errorf("missing IGMP bool value")
		}
		return fmt.Sprintf("id 90|1,0,0\r\nenable %d\r\n", boolInt(*ch.BoolValue)), nil
	case router.ChangeHWNAT:
		if ch.BoolValue == nil {
			return "", fmt.Errorf("missing HW NAT bool value")
		}
		return fmt.Sprintf("id 57|1,0,0\r\nenable %d\r\n", boolInt(*ch.BoolValue)), nil
	case router.ChangeQoS:
		if ch.BoolValue == nil {
			return "", fmt.Errorf("missing QoS bool value")
		}
		return fmt.Sprintf("id 56|1,0,0\r\nenable %d\r\n", boolInt(*ch.BoolValue)), nil
	case router.ChangeALG:
		return serializeALG(ch)
	case router.ChangeUPnP:
		return serializeUPnP(ch)
	case router.ChangeAutoUpdate:
		return serializeAutoUpdate(ch)
	case router.ChangeWiFi2G:
		if ch.WLAN == nil {
			return "", fmt.Errorf("missing WiFi 2.4G payload")
		}
		w := ch.WLAN
		return fmt.Sprintf(
			"id 32|1,0,0\r\nbEnabled %d\r\nuChannel %d\r\nuChannelWidth %d\r\nuBgnMode %d\r\nuPower %d\r\nbAtf %d\r\n",
			boolInt(w.Enabled), w.Channel, int(w.Width), int(w.Mode), int(w.TxPower), boolInt(w.AirtimeFairness),
		), nil
	case router.ChangeWiFi5G:
		if ch.WLAN == nil {
			return "", fmt.Errorf("missing WiFi 5G payload")
		}
		w := ch.WLAN
		return fmt.Sprintf(
			"id 32|2,0,0\r\nbEnabled %d\r\nuChannel %d\r\nuChannelWidth %d\r\nuBgnMode %d\r\nuPower %d\r\nbMumimo %d\r\nbAtf %d\r\n",
			boolInt(w.Enabled), w.Channel, int(w.Width), int(w.Mode), int(w.TxPower), boolInt(w.MUMIMO), boolInt(w.AirtimeFairness),
		), nil
	default:
		return "", fmt.Errorf("unsupported change kind %q", ch.Kind)
	}
}

func (c *GDPRClient) ApplyChange(ctx context.Context, change router.Change) error {
	payload, err := serializeChange(change)
	if err != nil {
		return err
	}
	raw, err := c.gdprPost(ctx, 1, 0, payload)
	if err != nil {
		return err
	}
	lines := splitLines(raw)
	if len(lines) == 0 || lines[0] != "00000" {
		return fmt.Errorf("router write failed: %q", strings.TrimSpace(raw))
	}
	return nil
}
