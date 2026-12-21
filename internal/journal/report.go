package journal

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Verdicts of a claim. A claim without enough numbers is never called supported (REQ-0019).
const (
	Supported    = "supported"
	Contradicted = "contradicted"
	TooFew       = "too few"
)

// Claim is a statement of the specification held against the journal.
type Claim struct {
	Record  string  `json:"record"`
	Text    string  `json:"claim"`
	Verdict string  `json:"verdict"`
	Value   float64 `json:"value"`
	Target  float64 `json:"target"`
	N       int     `json:"n"`
	Need    int     `json:"need"`
}

// Report is what the journal says about a period.
type Report struct {
	Days      int            `json:"days"`
	Plays     map[string]int `json:"plays"`
	Sources   map[string]int `json:"sources"`
	StartP50  float64        `json:"start_seconds_p50"`
	StartP90  float64        `json:"start_seconds_p90"`
	Stalls    int            `json:"stalls"`
	Casts     map[string]int `json:"casts"`
	CastForms map[string]int `json:"cast_forms"`
	Discover  map[string]int `json:"discover"`
	Claims    []Claim        `json:"claims"`
}

// share is a claim that at least target of n cases went right.
func share(record, text string, good, n, need int, target float64) Claim {
	c := Claim{Record: record, Text: text, N: n, Need: need, Target: target, Verdict: TooFew}
	if n > 0 {
		c.Value = float64(good) / float64(n)
	}
	if n >= need {
		c.Verdict = Contradicted
		if c.Value >= target {
			c.Verdict = Supported
		}
	}
	return c
}

// Tests picks the events that tests made, or without them the household's own.
func Tests(events []Event, only bool) []Event {
	return slices.DeleteFunc(slices.Clone(events), func(e Event) bool { return e.flag("test") != only })
}

// Summarize turns events into a report.
func Summarize(events []Event, days int) Report {
	r := Report{Days: days, Plays: map[string]int{}, Sources: map[string]int{}, Casts: map[string]int{}, CastForms: map[string]int{}, Discover: map[string]int{}}
	var starts []float64
	var ready, readyPlayed, slow, slowRight, inTime, liveTried, livePlayed, wanted, castsWatched, castsSteady int
	for _, e := range events {
		switch e.str("event") {
		case "play":
			r.Plays[e.str("outcome")]++
			// A viewer who leaves within ten seconds changed their mind; that says nothing about the start.
			if e.str("outcome") == "abandoned" && e.num("waited_s") < 10 && e.has("waited_s") {
				continue
			}
			if e.str("kind") == "live" {
				liveTried++
				if e.has("first_frame_ms") {
					livePlayed++
				}
				continue
			}
			wanted++
			if e.has("first_frame_ms") {
				s := e.num("first_frame_ms") / 1000
				starts = append(starts, s)
				if s <= 30 {
					inTime++
				}
			}
		case "source":
			r.Sources[e.str("outcome")]++
			r.Stalls += int(e.num("stalls"))
			if e.flag("torrent") && e.has("ready_ms") && e.str("outcome") != "closed" && e.str("outcome") != "viewer" {
				ready++
				if e.has("first_frame_ms") {
					readyPlayed++
				}
			}
			if e.str("outcome") == "slow" {
				slow++
				if e.num("head_pct") < 90 {
					slowRight++
				}
			}
		case "cast":
			if e.flag("ok") {
				r.Casts["started"]++
			} else {
				r.Casts["failed"]++
			}
		case "cast_end":
			if played, halted := e.num("played_s"), e.num("halt_ms")/1000; played+halted >= 20 {
				castsWatched++
				if halted <= 0.03*(played+halted) {
					castsSteady++
				}
			}
		case "cast_link":
			if e.flag("ok") {
				r.CastForms[e.str("form")]++
			} else {
				r.CastForms["refused"]++
			}
		case "discover":
			r.Discover[e.str("origin")]++
		}
	}
	r.StartP50, r.StartP90 = percentile(starts, 0.5), percentile(starts, 0.9)
	d := r.Discover
	found, sought := d["hero"]+d["picked_for_you"], d["search"]+d["reroll"]
	discovery := share("ASM-0002", "titles are opened from the banner or Picked for You rather than by search or re-roll", found, found+sought, 1, 0.5)
	discovery.Need = 30 // launches, as the assumption says
	discovery.N = d["launch"]
	if d["launch"] < discovery.Need || found+sought == 0 {
		discovery.Verdict = TooFew
	}
	r.Claims = []Claim{
		share("ASM-0001", "a torrent whose head and tail are in plays", readyPlayed, ready, 10, 0.9),
		share("ASM-0005", "a film or episode shows its first picture within 30 seconds", inTime, wanted, 20, 0.8),
		share("REQ-0005", "a source left as too slow was not nearly ready", slowRight, slow, 5, 0.95),
		share("REQ-0010", "a live channel that is opened plays", livePlayed, liveTried, 10, 0.8),
		share("REQ-0016", "a cast that is started plays on the television", r.Casts["started"], r.Casts["started"]+r.Casts["failed"], 10, 0.95),
		share("REQ-0016", "a cast keeps playing: it stands still at most 3% of the time", castsSteady, castsWatched, 10, 0.9),
		discovery,
	}
	return r
}

func counts(m map[string]int) string {
	var out []string
	for _, k := range slices.Sorted(maps.Keys(m)) {
		out = append(out, fmt.Sprintf("%s %d", k, m[k]))
	}
	if len(out) == 0 {
		return "none"
	}
	return strings.Join(out, ", ")
}

// Text renders the report for people and agents.
func (r Report) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Lumen, last %d days\n", r.Days)
	fmt.Fprintf(&b, "plays: %s\nsources tried: %s\n", counts(r.Plays), counts(r.Sources))
	fmt.Fprintf(&b, "first picture: median %.0f s, one in ten slower than %.0f s; stalls %d\n", r.StartP50, r.StartP90, r.Stalls)
	fmt.Fprintf(&b, "casts: %s; links: %s\nopened from: %s\n\nClaims\n", counts(r.Casts), counts(r.CastForms), counts(r.Discover))
	for _, c := range r.Claims {
		fmt.Fprintf(&b, "%-12s %s: %s (%.0f%%, target %.0f%%, %d of %d needed)\n", c.Verdict, c.Record, c.Text, c.Value*100, c.Target*100, c.N, c.Need)
	}
	return b.String()
}
