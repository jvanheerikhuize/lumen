package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jvanheerikhuize/lumen/internal/journal"
	"github.com/jvanheerikhuize/lumen/internal/state"
	"github.com/jvanheerikhuize/lumen/internal/streaming"
)

func TestJournalRoundTrip(t *testing.T) { // REQ-0018, REQ-0019
	dir := t.TempDir()
	store, err := state.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	s, err := New(Config{StateStore: store, Journal: journal.Open(dir), TorrentManager: streaming.NewTorrentEngineManager(t.TempDir())})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	post := func(body string) int {
		resp, err := http.Post(srv.URL+"/api/journal", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	for body, want := range map[string]int{
		`{"event":"play","kind":"movie","outcome":"played","first_frame_ms":8000,"title":"A Film"}`: 204,
		`{"event":"cast_link","ok":true}`: 400, // only the server knows that
		`{"event":"other"}`:               400,
		`nonsense`:                        400,
		`{"event":"play","title":"` + strings.Repeat("x", 5000) + `"}`: 400,
	} {
		if got := post(body); got != want {
			t.Errorf("%.40s: %d, want %d", body, got, want)
		}
	}
	s.castLinkEnded(&castPass{since: time.Now(), file: "stream.mp4"})
	resp, err := http.Get(srv.URL + "/api/journal/report?days=7")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var r journal.Report
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil || r.Plays["played"] != 1 || r.StartP50 != 8 || r.Days != 7 {
		t.Fatalf("%+v %v", r, err)
	}
	evs, _ := journal.Open(dir).Read(1)
	if len(evs) != 2 || evs[0]["title"] != nil || evs[1]["form"] != "converted" {
		t.Fatalf("%v", evs)
	}
}
