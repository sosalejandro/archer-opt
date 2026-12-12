package tplink

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/hex"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sosalejandro/archer-opt/internal/domain/router"
)

func TestAESAndTPEncrypt_RoundTrip(t *testing.T) {
	enc, err := aesEncrypt("hello archer c64", "1234567890123456", "6543210987654321")
	if err != nil {
		t.Fatalf("aesEncrypt: %v", err)
	}
	dec, err := aesDecrypt(enc, "1234567890123456", "6543210987654321")
	if err != nil {
		t.Fatalf("aesDecrypt: %v", err)
	}
	if dec != "hello archer c64" {
		t.Errorf("expected round-trip plaintext, got %q", dec)
	}

	got := tpEncrypt("secret", defaultKey, defaultDict)
	if len(got) != len(defaultKey) {
		t.Errorf("expected tpEncrypt length %d, got %d", len(defaultKey), len(got))
	}
}

func TestGDPRClient_FullHandshakeReadWriteLogout(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}
	nnHex := hex.EncodeToString(priv.N.Bytes())
	eeHex := fmt.Sprintf("%x", priv.E)
	const challengeKey = "TestKey123456789"
	const challengeDict = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!@#$%^&*()"
	const testPassword = "router-test-password"

	expectedToken := tpEncrypt(challengeKey, tpEncrypt(testPassword, defaultKey, defaultDict), challengeDict)

	var (
		sessionAESKey string
		sessionAESIV  string
		writtenBody   string
		loggedOut     bool
	)

	rsaDecryptHex := func(cipherHex string) (string, error) {
		raw, err := hex.DecodeString(cipherHex)
		if err != nil {
			return "", err
		}
		plain, err := rsa.DecryptPKCS1v15(rand.Reader, priv, raw)
		if err != nil {
			return "", err
		}
		return string(plain), nil
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/" {
			w.WriteHeader(http.StatusOK)
			return
		}
		bodyBytes, _ := io.ReadAll(r.Body)
		body := string(bodyBytes)
		code := r.URL.Query().Get("code")
		id := r.URL.Query().Get("id")

		switch code {
		case "16":
			if body == "enable" {
				fmt.Fprint(w, "00000\r\n")
				return
			}
			if body == "get" {
				fmt.Fprintf(w, "00000\r\n%s\r\n%s\r\n1000\r\n", eeHex, nnHex)
				return
			}
			if strings.HasPrefix(body, "set ") {
				dec, err := rsaDecryptHex(strings.TrimPrefix(body, "set "))
				if err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				// parse k=...&i=...
				for _, kv := range strings.Split(dec, "&") {
					if strings.HasPrefix(kv, "k=") {
						sessionAESKey = strings.TrimPrefix(kv, "k=")
					} else if strings.HasPrefix(kv, "i=") {
						sessionAESIV = strings.TrimPrefix(kv, "i=")
					}
				}
				fmt.Fprint(w, "00000\r\n")
				return
			}
		case "7":
			if id == "" {
				fmt.Fprintf(w, "00007\r\n00004\r\n00000\r\n%s\r\n%s\r\n00000\r\n", challengeKey, challengeDict)
				return
			}
			if id != expectedToken {
				fmt.Fprint(w, "00007\r\n00003\r\n")
				return
			}
			fmt.Fprint(w, "00000\r\n")
			return
		case "2":
			// Decrypt incoming data and return mock router state
			plainResp := strings.Join([]string{
				"00000",
				"id 0|1,0,0",
				"modelName Archer%20C64",
				"modelVer 1.0",
				"softVer 1.13.15",
				"id 8|1,0,0",
				"leaseTime 1440",
				"dns 0 8.8.8.8",
				"dns 1 1.1.1.1",
				"id 23|1,0,0",
				"ip 198.51.100.10",
				"gateway 198.51.100.1",
				"id 32|1,0,0",
				"bEnabled 1",
				"uChannel 1",
				"uChannelWidth 1",
				"uBgnMode 6",
				"uPower 1",
				"bAtf 1",
				"id 32|2,0,0",
				"bEnabled 1",
				"uChannel 157",
				"uChannelWidth 3",
				"uBgnMode 105",
				"uPower 1",
				"bMumimo 1",
				"bAtf 1",
				"id 56|1,0,0",
				"enable 0",
				"id 57|1,0,0",
				"enable 1",
				"id 60|1,0,0",
				"mode 4 3",
				"id 90|1,0,0",
				"enable 1",
			}, "\r\n") + "\r\n"
			enc, _ := aesEncrypt(plainResp, sessionAESKey, sessionAESIV)
			fmt.Fprint(w, enc)
			return
		case "1":
			// Extract encrypted data= field
			for _, line := range strings.Split(body, "\r\n") {
				if strings.HasPrefix(line, "data=") {
					dec, err := aesDecrypt(strings.TrimPrefix(line, "data="), sessionAESKey, sessionAESIV)
					if err != nil {
						http.Error(w, err.Error(), http.StatusBadRequest)
						return
					}
					writtenBody = dec
				}
			}
			enc, _ := aesEncrypt("00000\r\n", sessionAESKey, sessionAESIV)
			fmt.Fprint(w, enc)
			return
		case "11":
			loggedOut = true
			fmt.Fprint(w, "00000\r\n")
			return
		}
		http.NotFound(w, r)
	})

	_ = new(big.Int)

	client := NewGDPRClient("http://router.test", 5*time.Second)
	client.http.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Result(), nil
	})
	ctx := context.Background()

	if err := client.Login(ctx, testPassword); err != nil {
		t.Fatalf("Login failed: %v", err)
	}

	st, err := client.ReadState(ctx)
	if err != nil {
		t.Fatalf("ReadState failed: %v", err)
	}
	if st.Model != "Archer C64 v1.0" || st.WANLinkMode != router.Link100MF {
		t.Errorf("unexpected parsed state: %+v", st)
	}
	if st.WiFi5G.Channel != 157 || st.WiFi5G.Width != router.Width80MHz {
		t.Errorf("unexpected 5G state: %+v", st.WiFi5G)
	}

	enable := true
	if err := client.ApplyChange(ctx, router.Change{Kind: router.ChangeIGMPSnooping, BoolValue: &enable}); err != nil {
		t.Fatalf("ApplyChange failed: %v", err)
	}
	if !strings.Contains(writtenBody, "id 90|1,0,0") || !strings.Contains(writtenBody, "enable 1") {
		t.Errorf("unexpected serialized write payload: %q", writtenBody)
	}

	client.Logout(ctx)
	if !loggedOut {
		t.Error("expected Logout to call code=11")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
