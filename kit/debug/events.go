package debug

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
)

// EventSchema is the schema string carried by every line of events.jsonl.
const EventSchema = "vxc.debug.event/1"

// EventRow is one decision of a run: what was decided, about which subject, and why.
type EventRow struct {
	Schema  string  `json:"schema"`
	AtS     float64 `json:"at_s"`
	Kind    string  `json:"kind"`
	Subject string  `json:"subject"`
	Reason  string  `json:"reason"`
}

var events []EventRow

// Event records one decision of an active debug run in events.jsonl; build its arguments only under Enabled.
func Event(kind, subject, reason string) {
	if !on.Load() {
		return
	}
	at := since(began).Seconds()
	mu.Lock()
	events = append(events, EventRow{Schema: EventSchema, AtS: at, Kind: kind, Subject: subject, Reason: reason})
	mu.Unlock()
}

func writeEvents(path string) error {
	mu.Lock()
	rows := events
	events = nil
	mu.Unlock()
	if len(rows) == 0 {
		return nil
	}
	f, err := os.Create(filepath.Clean(path))
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	enc := json.NewEncoder(w)
	for _, e := range rows {
		if err := enc.Encode(e); err != nil {
			_ = f.Close()
			return err
		}
	}
	if err := w.Flush(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
