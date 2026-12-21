package journal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestKeepsNoTitleViewerOrAddress(t *testing.T) { // REQ-0018
	dir := t.TempDir()
	j := Open(dir)
	j.now = func() time.Time { return time.Date(2026, 12, 21, 21, 47, 3, 0, time.UTC) }
	err := j.Add("source", Event{"outcome": "played", "title": "A Film", "user": "someone", "url": "http://x", "play": "not an id",
		"quality": "A Film 1080p", "codec": "hevc", "seeds": 12.0, "size_mb": -1.0, "torrent": "yes"})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, fileName))
	if got := strings.TrimSpace(string(raw)); got != `{"at":"2026-12-21T21","codec":"hevc","event":"source","outcome":"played","seeds":12}` {
		t.Fatalf("wrote %s", got)
	}
	if j.Add("title", Event{}) == nil {
		t.Fatal("an unknown event was accepted")
	}
	if info, _ := os.Stat(filepath.Join(dir, fileName)); info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", info.Mode())
	}
}

func TestStaysSmallAndSkipsBrokenLines(t *testing.T) { // REQ-0018
	dir := t.TempDir()
	path := filepath.Join(dir, fileName)
	old := `{"at":"2020-01-01T00","event":"discover","origin":"hero"}` + "\n"
	fresh := `{"at":"2026-12-20T00","event":"discover","origin":"search"}` + "\n"
	if err := os.WriteFile(path, []byte(strings.Repeat(old, maxBytes/len(old))+strings.Repeat(fresh, 100)+`{"at":"2026`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	j := Open(dir)
	j.now = func() time.Time { return time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC) }
	if err := j.Add("discover", Event{"origin": "launch"}); err != nil {
		t.Fatal(err)
	}
	evs, err := j.Read(30)
	if err != nil || len(evs) != 51 {
		t.Fatalf("%d events, %v", len(evs), err)
	}
	if info, _ := os.Stat(path); info.Size() > 10_000 {
		t.Fatalf("still %d bytes", info.Size())
	}
}

func claim(r Report, record string) Claim {
	for _, c := range r.Claims {
		if c.Record == record {
			return c
		}
	}
	return Claim{}
}

func TestClaimsNeedEnoughNumbers(t *testing.T) { // REQ-0019
	nearly := Event{"event": "source", "outcome": "slow", "head_pct": 99.0, "torrent": true}
	r := Summarize([]Event{nearly, nearly, nearly, nearly}, 30)
	if c := claim(r, "REQ-0005"); c.Verdict != TooFew || c.N != 4 {
		t.Fatalf("%+v", c)
	}
	r = Summarize([]Event{nearly, nearly, nearly, nearly, nearly}, 30)
	if c := claim(r, "REQ-0005"); c.Verdict != Contradicted {
		t.Fatalf("%+v", c)
	}
	var evs []Event
	for i := range 20 {
		ms := 9000.0
		if i > 16 {
			ms = 70_000
		}
		evs = append(evs, Event{"event": "play", "kind": "movie", "outcome": "played", "first_frame_ms": ms})
	}
	evs = append(evs, Event{"event": "play", "kind": "movie", "outcome": "abandoned", "waited_s": 3.0})
	r = Summarize(evs, 30)
	if c := claim(r, "ASM-0005"); c.Verdict != Supported || c.N != 20 || r.StartP50 != 9 || r.StartP90 != 70 {
		t.Fatalf("%+v %v %v", c, r.StartP50, r.StartP90)
	}
	if !strings.Contains(r.Text(), "supported    ASM-0005") {
		t.Fatal(r.Text())
	}
}

func TestDiscoveryWaitsForThirtyLaunches(t *testing.T) { // ASM-0002
	evs := []Event{{"event": "discover", "origin": "hero"}}
	for range 29 {
		evs = append(evs, Event{"event": "discover", "origin": "launch"})
	}
	if c := claim(Summarize(evs, 30), "ASM-0002"); c.Verdict != TooFew {
		t.Fatalf("%+v", c)
	}
	evs = append(evs, Event{"event": "discover", "origin": "launch"})
	if c := claim(Summarize(evs, 30), "ASM-0002"); c.Verdict != Supported {
		t.Fatalf("%+v", c)
	}
}

func TestTestsStayOutOfRealUse(t *testing.T) { // REQ-0018
	j := Open(t.TempDir())
	for _, ev := range []Event{{"outcome": "played", "kind": "movie", "test": true}, {"outcome": "failed", "kind": "movie"}} {
		if err := j.Add("play", ev); err != nil {
			t.Fatal(err)
		}
	}
	evs, _ := j.Read(1)
	if r := Summarize(Tests(evs, false), 1); r.Plays["played"] != 0 || r.Plays["failed"] != 1 {
		t.Fatalf("%v", r.Plays)
	}
	if r := Summarize(Tests(evs, true), 1); r.Plays["played"] != 1 || r.Plays["failed"] != 0 {
		t.Fatalf("%v", r.Plays)
	}
}

func TestSteadyCastsAreCounted(t *testing.T) { // REQ-0016
	end := func(played, haltMS float64) Event {
		return Event{"event": "cast_end", "live": true, "played_s": played, "halt_ms": haltMS, "halts": 1.0}
	}
	r := Summarize([]Event{end(600, 5000), end(30, 60000), end(3, 0)}, 0)
	for _, c := range r.Claims {
		if c.Record == "REQ-0016" && strings.Contains(c.Text, "keeps playing") {
			if c.N != 2 || c.Value != 0.5 {
				t.Fatalf("a cast of a few seconds must not count, one that halts must: %+v", c)
			}
			return
		}
	}
	t.Fatal("no claim on steady casts")
}
