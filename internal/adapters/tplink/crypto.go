package tplink

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
)

// Public, generic obfuscation constants hardcoded by TP-Link in all Agile/Mercusys
// router firmwares (identical across every device, not per-router or user secrets).
const (
	defaultKey  = "RDpbLfCPsJZ7fiv"
	defaultDict = "yLwVl0zKqws7LgKPRQ84Mdt708T1qQ3Ha7xv3H7NyU84p21BriUWBU43odz3iP4rBL3cD02KZciXTysVXiV8ngg6vL48rPJyAUw0HurW20xqxv9aYb4M9wK1Ae0wlro510qXeU07kV57fQMc8L6aLgMLwygtc0F10a0Dg70TOoouyFhdysuRMO51yY5ZlOZZLEal1h0t9YQW0Ko7oBwmCAHoic4HYbUyVeU3sfQ1xtXcPcf1aT303wAQhv66qzW"
)

func tpEncrypt(t, r, e string) string {
	h, a, p := len(t), len(r), len(e)
	c := h
	if a > c {
		c = a
	}
	var b strings.Builder
	b.Grow(c)
	for y := 0; y < c; y++ {
		i, s := byte(187), byte(187)
		if h <= y {
			s = r[y]
		} else if a <= y {
			i = t[y]
		} else {
			i = t[y]
			s = r[y]
		}
		b.WriteByte(e[int(i^s)%p])
	}
	return b.String()
}

func rsaEncryptBlock(text, nnHex, eeHex string) (string, error) {
	n, ok := new(big.Int).SetString(nnHex, 16)
	if !ok {
		return "", fmt.Errorf("invalid RSA modulus")
	}
	e, ok := new(big.Int).SetString(eeHex, 16)
	if !ok {
		return "", fmt.Errorf("invalid RSA exponent")
	}
	kBytes := (len(nnHex) + 1) / 2
	msg := []byte(text)
	padLen := kBytes - len(msg) - 3
	if padLen < 8 {
		return "", fmt.Errorf("RSA plaintext too long (%d bytes for %d-byte key)", len(msg), kBytes)
	}
	pad := make([]byte, padLen)
	buf := make([]byte, 1)
	for i := 0; i < padLen; i++ {
		for {
			if _, err := rand.Read(buf); err != nil {
				return "", err
			}
			if buf[0] != 0 {
				pad[i] = buf[0]
				break
			}
		}
	}
	em := make([]byte, 0, kBytes)
	em = append(em, 0x00, 0x02)
	em = append(em, pad...)
	em = append(em, 0x00)
	em = append(em, msg...)

	m := new(big.Int).SetBytes(em)
	c := new(big.Int).Exp(m, e, n)
	out := hex.EncodeToString(c.Bytes())
	if len(out) < kBytes*2 {
		out = strings.Repeat("0", kBytes*2-len(out)) + out
	}
	return out, nil
}

func rsaEncryptMulti(text, nnHex, eeHex string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(text); i += 53 {
		end := i + 53
		if end > len(text) {
			end = len(text)
		}
		chunk, err := rsaEncryptBlock(text[i:end], nnHex, eeHex)
		if err != nil {
			return "", err
		}
		b.WriteString(chunk)
	}
	return b.String(), nil
}

func aesEncrypt(plain, key, iv string) (string, error) {
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return "", err
	}
	padLen := aes.BlockSize - (len(plain) % aes.BlockSize)
	padded := append([]byte(plain), bytes.Repeat([]byte{byte(padLen)}, padLen)...)
	out := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, []byte(iv)).CryptBlocks(out, padded)
	return base64.StdEncoding.EncodeToString(out), nil
}

func aesDecrypt(b64, key, iv string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return "", fmt.Errorf("base64 decode: %w", err)
	}
	if len(raw) == 0 || len(raw)%aes.BlockSize != 0 {
		return "", fmt.Errorf("invalid ciphertext length %d", len(raw))
	}
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return "", err
	}
	out := make([]byte, len(raw))
	cipher.NewCBCDecrypter(block, []byte(iv)).CryptBlocks(out, raw)
	padLen := int(out[len(out)-1])
	if padLen <= 0 || padLen > aes.BlockSize || padLen > len(out) {
		return "", fmt.Errorf("invalid PKCS7 padding %d", padLen)
	}
	return string(out[:len(out)-padLen]), nil
}

func randDigits(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = '0' + (b[i] % 10)
	}
	return string(b), nil
}
