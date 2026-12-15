package tplink

import (
	"testing"

	"github.com/sosalejandro/archer-opt/internal/domain/router"
)

func TestSerializeChange_ALG(t *testing.T) {
	got, err := serializeChange(router.Change{Kind: router.ChangeALG, ALG: map[router.ALGName]bool{
		router.ALGIPsec: false, router.ALGFTP: true,
	}})
	if err != nil {
		t.Fatal(err)
	}
	want := "id 17|1,0,0\r\nftpAlgEnable 1\r\nipsecAlgEnable 0\r\n"
	if got != want {
		t.Errorf("got %q; want %q", got, want)
	}
}

func TestSerializeChange_ALGRejectsEmptyAndUnknown(t *testing.T) {
	if _, err := serializeChange(router.Change{Kind: router.ChangeALG}); err == nil {
		t.Error("expected error for empty ALG payload")
	}
	if _, err := serializeChange(router.Change{Kind: router.ChangeALG, ALG: map[router.ALGName]bool{"quic": false}}); err == nil {
		t.Error("expected error for ALG the router has no field for")
	}
}

func TestSerializeChange_UPnP(t *testing.T) {
	off := false
	got, err := serializeChange(router.Change{Kind: router.ChangeUPnP, BoolValue: &off})
	if err != nil {
		t.Fatal(err)
	}
	if want := "id 19|1,0,0\r\nigdEnable 0\r\n"; got != want {
		t.Errorf("got %q; want %q", got, want)
	}
	if _, err := serializeChange(router.Change{Kind: router.ChangeUPnP}); err == nil {
		t.Error("expected error when UPnP value is missing")
	}
}

func TestParseNAT(t *testing.T) {
	nat := parseNAT(map[string]map[string]string{
		"17|1,0,0": {"ftpAlgEnable": "1", "ipsecAlgEnable": "1", "sipAlgEnable": "0", "unrelated": "9"},
		"19|1,0,0": {"igdEnable": "1"},
	})
	if !nat.UPnP {
		t.Error("expected UPnP enabled")
	}
	if !nat.ALG[router.ALGFTP] || !nat.ALG[router.ALGIPsec] || nat.ALG[router.ALGSIP] {
		t.Errorf("unexpected ALG map %v", nat.ALG)
	}
	if _, ok := nat.ALG[router.ALGH323]; ok {
		t.Error("ALG the router did not report must be absent, not false")
	}
}

func TestSerializeChange_AutoUpdate(t *testing.T) {
	off := false
	got, err := serializeChange(router.Change{Kind: router.ChangeAutoUpdate, BoolValue: &off})
	if err != nil {
		t.Fatal(err)
	}
	if want := "id 120|1,0,0\r\nenable 0\r\n"; got != want {
		t.Errorf("got %q; want %q", got, want)
	}
	if _, err := serializeChange(router.Change{Kind: router.ChangeAutoUpdate}); err == nil {
		t.Error("expected error when the bool value is missing")
	}
}

func TestParseAutoUpdate(t *testing.T) {
	on := map[string]map[string]string{blockAutoUpdate: {"enable": "1"}}
	off := map[string]map[string]string{blockAutoUpdate: {"enable": "0"}}
	if !parseAutoUpdate(on) || parseAutoUpdate(off) || parseAutoUpdate(nil) {
		t.Error("parseAutoUpdate must report enable==1 only")
	}
}
