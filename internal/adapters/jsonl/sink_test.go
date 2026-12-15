package jsonl_test

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/sosalejandro/archer-opt/internal/adapters/jsonl"
)

func TestSink_AppendsOneJSONObjectPerLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.jsonl")
	for round := 0; round < 2; round++ { // a second sink must append, not truncate
		s, err := jsonl.NewSink(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Write(map[string]any{"round": round}); err != nil {
			t.Fatal(err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	n := 0
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var m map[string]any
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			t.Fatalf("line %d is not JSON: %v", n, err)
		}
		n++
	}
	if n != 2 {
		t.Errorf("got %d lines; want 2", n)
	}
}

func TestSink_FailsOnUnwritablePath(t *testing.T) {
	if _, err := jsonl.NewSink(filepath.Join(t.TempDir(), "missing-dir", "x.jsonl")); err == nil {
		t.Error("expected an error for a path whose directory does not exist")
	}
}
