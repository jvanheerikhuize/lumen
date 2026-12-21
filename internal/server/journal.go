package server

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/jvanheerikhuize/lumen/internal/journal"
)

// handleJournalAdd takes one event of the player. The journal itself keeps only the fields it knows (REQ-0018).
func (s *Server) handleJournalAdd(w http.ResponseWriter, r *http.Request) {
	var ev journal.Event
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&ev); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "A JSON body is needed."})
		return
	}
	name, _ := ev["event"].(string)
	// The server writes its own events; a browser may not claim them.
	if name == "cast_link" || name == "cast_link_end" || s.journal.Add(name, ev) != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "This event is not known."})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleJournalReport(w http.ResponseWriter, r *http.Request) {
	days, err := strconv.Atoi(r.URL.Query().Get("days"))
	if err != nil || days < 1 || days > 365 {
		days = 30
	}
	events, err := s.journal.Read(days)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "The journal could not be read."})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, journal.Summarize(journal.Tests(events, r.URL.Query().Has("tests")), days))
}

// castAsked records whether the television got a link and in which form.
func (s *Server) castAsked(start time.Time, req *castPassRequest, form string) {
	ev := journal.Event{"test": req.Test, "ok": form != "", "live": req.Live, "ms": float64(time.Since(start).Milliseconds())}
	if form != "" {
		ev["form"] = form
	}
	_ = s.journal.Add("cast_link", ev)
}

func (s *Server) castLinkEnded(p *castPass) {
	_ = s.journal.Add("cast_link_end", journal.Event{"form": p.form(), "live": p.channel != "", "test": p.test,
		"seconds": time.Since(p.since).Seconds(), "requests": float64(p.requests.Load())})
}
