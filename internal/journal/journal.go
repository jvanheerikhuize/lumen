// Package journal keeps a small local record of how playback went, so that claims in the specification can be tested
// against real use (REQ-0018). It holds no title, no viewer and no address, only the hour, and never leaves the server.
package journal

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	fileName = "playback.jsonl"
	keepDays = 180
	maxBytes = 4 << 20
)

// Event is one line of the journal. Only fields named in the schema below are kept.
type Event map[string]any

var words = regexp.MustCompile(`^[a-z0-9_]{1,24}$`)

// schema names the events and their fields: "n" is a number, "b" a flag, "w" one lower-case word, "id" a random id.
var schema = map[string]map[string]string{
	// One source the player tried, written when it leaves that source.
	"source": {"play": "id", "n": "n", "outcome": "w", "torrent": "b", "live": "b", "quality": "w", "codec": "w", "seeds": "n",
		"size_mb": "n", "mode": "w", "ready_ms": "n", "first_frame_ms": "n", "total_ms": "n", "stalls": "n", "stall_ms": "n",
		"head_pct": "n", "speed_kbps": "n", "peers": "n"},
	// One visit to the player, written when it closes.
	"play": {"play": "id", "kind": "w", "sources": "n", "tried": "n", "outcome": "w", "first_frame_ms": "n", "waited_s": "n", "watched_s": "n"},
	// A cast as the browser started it.
	"cast": {"ok": "b", "ms": "n", "live": "b"},
	// How much of it the television played, and how long it stood still.
	"cast_end": {"live": "b", "played_s": "n", "halt_ms": "n", "halts": "n"},
	// A link for the television: minted or refused, and how it ended.
	"cast_link":     {"ok": "b", "ms": "n", "live": "b", "form": "w"},
	"cast_link_end": {"form": "w", "live": "b", "seconds": "n", "requests": "n"},
	// Where a title was opened from, for ASM-0002.
	"discover": {"origin": "w"},
}

var hexID = regexp.MustCompile(`^[a-f0-9]{8,32}$`)

// Clean returns the event with only known fields of the right kind, or false when the event itself is unknown.
func Clean(name string, in Event) (Event, bool) {
	fields, ok := schema[name]
	if !ok {
		return nil, false
	}
	out := Event{"event": name}
	if t, _ := in["test"].(bool); t {
		out["test"] = true // made by a test, not by the household
	}
	for k, kind := range fields {
		switch v := in[k].(type) {
		case float64:
			if kind == "n" && v >= 0 && v < 1e12 {
				out[k] = float64(int64(v))
			}
		case int:
			if kind == "n" && v >= 0 {
				out[k] = float64(v)
			}
		case bool:
			if kind == "b" {
				out[k] = v
			}
		case string:
			if kind == "w" && words.MatchString(v) || kind == "id" && hexID.MatchString(v) {
				out[k] = v
			}
		}
	}
	return out, true
}

// Journal appends events to a file in the data directory. A nil Journal drops them.
type Journal struct {
	mu   sync.Mutex
	path string
	now  func() time.Time
}

// Open returns the journal of dataDir.
func Open(dataDir string) *Journal {
	return &Journal{path: filepath.Join(dataDir, fileName), now: time.Now}
}

// Add records one event. Playback never depends on it, so a failure is only returned.
func (j *Journal) Add(name string, in Event) error {
	if j == nil {
		return nil
	}
	ev, ok := Clean(name, in)
	if !ok {
		return fmt.Errorf("unknown event %q", name)
	}
	ev["at"] = j.now().UTC().Format("2006-01-02T15")
	line, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if info, err := os.Stat(j.path); err == nil && info.Size() > maxBytes {
		if err := j.trim(); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(j.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(line, '\n'))
	return err
}

// trim keeps the newest half of what is not too old.
func (j *Journal) trim() error {
	evs, err := read(j.path, j.now().AddDate(0, 0, -keepDays))
	if err != nil {
		return err
	}
	var b strings.Builder
	for _, ev := range evs[len(evs)/2:] {
		line, _ := json.Marshal(ev)
		b.Write(line)
		b.WriteByte('\n')
	}
	tmp := j.path + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, j.path)
}

// Read returns the events of the last days, oldest first. A missing journal is an empty one.
func (j *Journal) Read(days int) ([]Event, error) {
	if j == nil {
		return nil, nil
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	return read(j.path, j.now().AddDate(0, 0, -days))
}

func read(path string, since time.Time) ([]Event, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	defer f.Close()
	from := since.UTC().Format("2006-01-02T15")
	var out []Event
	lines := bufio.NewScanner(f)
	for lines.Scan() {
		var ev Event
		if json.Unmarshal(lines.Bytes(), &ev) != nil {
			continue // a line cut short by a power failure
		}
		if at, _ := ev["at"].(string); at >= from {
			out = append(out, ev)
		}
	}
	return out, lines.Err()
}

func (e Event) str(k string) string  { s, _ := e[k].(string); return s }
func (e Event) flag(k string) bool   { b, _ := e[k].(bool); return b }
func (e Event) num(k string) float64 { n, _ := e[k].(float64); return n }
func (e Event) has(k string) bool    { _, ok := e[k]; return ok }

func percentile(v []float64, p float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := slices.Clone(v)
	slices.Sort(s)
	return s[min(len(s)-1, int(p*float64(len(s))))]
}
