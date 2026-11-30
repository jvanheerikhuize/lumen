package server

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/jvanheerikhuize/lumen/internal/state"
)

// gatewayIdentity is the signed-in household member asserted by the sign-in gateway in front of
// Lumen (REQ-0014). The gateway's reverse proxy removes any X-Gatehouse-* header a client sends and
// sets them itself after the sign-in check, and Lumen listens on loopback only, so the headers can
// be trusted when present. Without them (Lumen served directly) Lumen behaves as before.
type gatewayIdentity struct {
	User      string `json:"user"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	Admin     bool   `json:"admin"`
	Kids      bool   `json:"kids"`
	Theme     string `json:"theme"`
	Units     string `json:"units"`
	Lang      string `json:"lang"`
	ProfileID string `json:"profileId"`
}

func identityFrom(r *http.Request) (gatewayIdentity, bool) {
	user := strings.TrimSpace(r.Header.Get("X-Gatehouse-User"))
	if user == "" {
		return gatewayIdentity{}, false
	}
	name, err := url.PathUnescape(r.Header.Get("X-Gatehouse-Name"))
	if err != nil || strings.TrimSpace(name) == "" {
		name = user
	}
	return gatewayIdentity{
		User:      user,
		Name:      name,
		Color:     r.Header.Get("X-Gatehouse-Color"),
		Admin:     r.Header.Get("X-Gatehouse-Admin") == "true",
		Kids:      r.Header.Get("X-Gatehouse-Kids") == "true",
		Theme:     r.Header.Get("X-Gatehouse-Theme"),
		Units:     r.Header.Get("X-Gatehouse-Units"),
		Lang:      r.Header.Get("X-Gatehouse-Lang"),
		ProfileID: ssoProfileID(user),
	}, true
}

// ssoProfileID is the household profile that belongs to a gateway account.
func ssoProfileID(user string) string { return "sso-" + user }

func (id gatewayIdentity) member() state.HouseholdMember {
	return state.HouseholdMember{ID: id.ProfileID, Name: id.Name, Color: lumenColor(id.Color), IsKids: id.Kids}
}

// lumenColor maps the gateway's avatar colours onto Lumen's profile badge palette.
func lumenColor(c string) string {
	switch c {
	case "rose", "fuchsia":
		return "rose"
	case "orange", "amber":
		return "amber"
	case "lime", "emerald", "teal":
		return "emerald"
	case "violet", "indigo":
		return "purple"
	default:
		return "sky"
	}
}

// handleIdentity tells the web client whether a gateway account is signed in.
func (s *Server) handleIdentity(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id, ok := identityFrom(r)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"signedIn": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"signedIn": true, "identity": id})
}
