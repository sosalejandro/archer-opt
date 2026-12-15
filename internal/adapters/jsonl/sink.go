// Package jsonl writes values as newline delimited JSON.
package jsonl

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
)

// Sink appends one JSON object per line to a file.
type Sink struct {
	mu sync.Mutex
	f  *os.File
}

// NewSink opens path for appending, creating the file when it does not exist.
func NewSink(path string) (*Sink, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", path, err)
	}
	return &Sink{f: f}, nil
}

func (s *Sink) Write(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.f.Write(append(b, '\n')); err != nil {
		return err
	}
	return s.f.Sync()
}

func (s *Sink) Close() error { return s.f.Close() }
