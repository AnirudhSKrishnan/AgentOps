package snapshot

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// State is what gets written to and read from disk.
type State struct {
	URLCounts map[string]int `json:"url_counts"`
	SavedAt   int64          `json:"saved_at_unix_ns"`
	EventsIn  int64          `json:"events_in"`
}

// Save atomically writes state to path by writing a temp file then renaming.
func Save(path string, counts map[string]int, eventsIn int64) error {
	state := State{
		URLCounts: counts,
		SavedAt:   time.Now().UnixNano(),
		EventsIn:  eventsIn,
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return fmt.Errorf("write tmp: %w", err)
	}
	return os.Rename(tmp, path)
}

// Load reads a snapshot from disk. Returns os.ErrNotExist if the file is absent
// so callers can distinguish "no snapshot yet" from actual errors.
func Load(path string) (State, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return State{}, err
	}
	var s State
	if err := json.Unmarshal(data, &s); err != nil {
		return State{}, fmt.Errorf("unmarshal %s: %w", filepath.Base(path), err)
	}
	return s, nil
}

// Age returns how old the snapshot is relative to now.
func (s State) Age() time.Duration {
	return time.Since(time.Unix(0, s.SavedAt))
}
