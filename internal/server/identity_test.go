package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jvanheerikhuize/lumen/internal/state"
)

func gatewayReq(method, path string, body []byte, user string, kids bool) *http.Request {
	r := httptest.NewRequest(method, path, bytes.NewReader(body))
	if user != "" {
		r.Header.Set("X-Gatehouse-User", user)
		r.Header.Set("X-Gatehouse-Name", "Sam%20Jr")
		r.Header.Set("X-Gatehouse-Color", "teal")
		if kids {
			r.Header.Set("X-Gatehouse-Kids", "true")
		} else {
			r.Header.Set("X-Gatehouse-Kids", "false")
		}
	}
	return r
}

func TestREQ0014_IdentityEndpoint(t *testing.T) {
	store, _ := state.NewStore(t.TempDir())
	defer func() { _ = store.Close() }()
	srv, _ := New(Config{StateStore: store})

	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, gatewayReq(http.MethodGet, "/api/identity", nil, "", false))
	if !bytes.Contains(rec.Body.Bytes(), []byte(`"signedIn":false`)) {
		t.Fatalf("no gateway: %s", rec.Body)
	}
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, gatewayReq(http.MethodGet, "/api/identity", nil, "sam", true))
	var got struct {
		SignedIn bool            `json:"signedIn"`
		Identity gatewayIdentity `json:"identity"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if !got.SignedIn || got.Identity.Name != "Sam Jr" || !got.Identity.Kids || got.Identity.ProfileID != "sso-sam" {
		t.Fatalf("identity = %+v", got)
	}
}

func TestREQ0014_KidsAccountForcesKidsMode(t *testing.T) {
	if !isKidsModeRequest(gatewayReq(http.MethodGet, "/api/search?q=x", nil, "sam", true)) {
		t.Fatal("kids account must always be in kids mode")
	}
	if isKidsModeRequest(gatewayReq(http.MethodGet, "/api/search?q=x", nil, "dad", false)) {
		t.Fatal("adult account without ?kids=1 must not be in kids mode")
	}
}

func TestREQ0014_StateIsBoundToTheGatewayAccount(t *testing.T) {
	store, _ := state.NewStore(t.TempDir())
	defer func() { _ = store.Close() }()
	srv, _ := New(Config{StateStore: store})

	// Dad's progress, written without the gateway under his household profile.
	dadState := []byte(`{"profileId":"default","watchProgress":[{"media":{"id":"m1","title":"Grown-up film","mediaType":"movie"},"position":100,"duration":1000,"updatedAt":1}]}`)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, gatewayReq(http.MethodPut, "/api/state?profile=default", dadState, "", false))
	if rec.Code != http.StatusOK {
		t.Fatalf("seed: %d %s", rec.Code, rec.Body)
	}

	// The kid asks for dad's profile and tries to rewrite the roster.
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, gatewayReq(http.MethodGet, "/api/state?profile=default", nil, "sam", true))
	var st state.HouseholdState
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if st.ProfileID != "sso-sam" || len(st.WatchProgress) != 0 {
		t.Fatalf("kid read another profile: %+v", st)
	}
	if len(st.Profiles) != 1 || st.Profiles[0].ID != "sso-sam" || !st.Profiles[0].IsKids || st.Profiles[0].Name != "Sam Jr" {
		t.Fatalf("roster = %+v", st.Profiles)
	}
	patch := []byte(`{"profileId":"default","profiles":[{"id":"default","name":"hacked","color":"rose"}],"watchProgress":[]}`)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, gatewayReq(http.MethodPut, "/api/state?profile=default", patch, "sam", true))
	if rec.Code != http.StatusOK {
		t.Fatalf("kid put: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, gatewayReq(http.MethodGet, "/api/state?profile=default", nil, "", false))
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if len(st.WatchProgress) != 1 {
		t.Fatalf("dad's progress was changed through the kid's session: %+v", st.WatchProgress)
	}
	for _, p := range st.Profiles {
		if p.Name == "hacked" {
			t.Fatal("kid rewrote the household roster")
		}
	}
}
