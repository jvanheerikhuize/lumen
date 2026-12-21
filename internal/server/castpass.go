package server

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jvanheerikhuize/lumen/internal/live"
	"github.com/jvanheerikhuize/lumen/internal/streaming"
	"github.com/jvanheerikhuize/lumen/internal/types"
)

const (
	castGrace       = time.Hour       // after the item's length
	castOpenEnded   = 8 * time.Hour   // live channels and items of unknown length
	castUnusedAfter = 2 * time.Minute // a link no receiver ever opened
	castMaxPasses   = 16
)

// castPass is the permission for a receiver without an account to fetch one item (REQ-0015).
type castPass struct {
	token string
	key   []byte // signs the live addresses that the channel's own playlists name
	ctx   context.Context
	end   context.CancelFunc

	file      string // the one file name under the token; "" for a relayed channel
	magnet    string // set when the file goes out as it is
	fileIndex *int
	input     string // what ffmpeg reads for a repackaged or converted item
	plan      streaming.CastPlan
	duration  float64
	channel   string // a live channel's playlist address
	since     time.Time
	test      bool
	requests  atomic.Int64
	handedOut atomic.Bool
}

// form names how the item goes to the television.
func (p *castPass) form() string {
	if p.file == "" {
		return "original"
	}
	return p.plan.Form()
}

// castPasses keeps the live passes in memory: a restart of Lumen ends them all.
type castPasses struct {
	base     string
	torrents *streaming.TorrentEngineManager

	mu     sync.Mutex
	passes map[string]*castPass
	opened map[string]bool

	// Replaced in tests.
	probe        func(ctx context.Context, input string) (streaming.MediaInfo, error)
	probeLive    func(ctx context.Context, input string) (streaming.MediaInfo, error)
	findChannel  func(ctx context.Context, streamURL string) (types.LiveChannel, bool)
	unusedAfter  time.Duration
	ended        func(p *castPass) // told when a link stops working
	allowPrivate bool
}

func newCastPasses(base string, tm *streaming.TorrentEngineManager) *castPasses {
	return &castPasses{
		base: strings.TrimRight(strings.TrimSpace(base), "/"), torrents: tm,
		passes: map[string]*castPass{}, opened: map[string]bool{},
		probe: streaming.ProbeMedia, probeLive: streaming.ProbeLive, findChannel: live.FindChannel,
		unusedAfter: castUnusedAfter,
	}
}

// add registers p until lifetime has passed or it is dropped; onEnd runs then.
func (c *castPasses) add(p *castPass, lifetime time.Duration, onEnd func()) bool {
	secret := make([]byte, 24+32)
	_, _ = rand.Read(secret)
	p.token, p.key = base64.RawURLEncoding.EncodeToString(secret[:24]), secret[24:]
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.passes) >= castMaxPasses {
		return false
	}
	p.ctx, p.end = context.WithTimeout(context.Background(), lifetime)
	p.since = time.Now()
	c.passes[p.token] = p
	context.AfterFunc(p.ctx, func() {
		p.end()
		c.mu.Lock()
		delete(c.passes, p.token)
		delete(c.opened, p.token)
		c.mu.Unlock()
		onEnd()
		if c.ended != nil && p.handedOut.Load() {
			c.ended(p)
		}
	})
	return true
}

func (c *castPasses) get(token string) *castPass {
	c.mu.Lock()
	defer c.mu.Unlock()
	p := c.passes[token]
	if p == nil || p.ctx.Err() != nil {
		return nil
	}
	c.opened[token] = true
	return p
}

// dropIfUnused ends a pass that no receiver opens within a short while after it was handed out.
func (c *castPasses) dropIfUnused(p *castPass) {
	c.mu.Lock()
	delete(c.opened, p.token) // our own inspection of a live channel does not count
	c.mu.Unlock()
	p.requests.Store(0)
	p.handedOut.Store(true)
	time.AfterFunc(c.unusedAfter, func() {
		c.mu.Lock()
		used := c.opened[p.token]
		c.mu.Unlock()
		if !used {
			p.end()
		}
	})
}

func (s *Server) handleCastConfig(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"enabled": s.casts.base != "" && s.checkFfmpeg()})
}

type castPassRequest struct {
	Magnet      string `json:"magnet"`
	FileIndex   *int   `json:"fileIndex"`
	URL         string `json:"url"`
	Live        bool   `json:"live"`
	AudioStream *int   `json:"audioStream"`
	Test        bool   `json:"test"` // journaled apart from real use
}

type castPassReply struct {
	ID          string  `json:"id"`
	URL         string  `json:"url"`
	ContentType string  `json:"contentType"`
	Live        bool    `json:"live"`
	Duration    float64 `json:"duration"`
	Restart     bool    `json:"restart"` // a seek asks the link again with ?start=<seconds>
	Form        string  `json:"form"`
}

func castError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// handleCastPassMint inspects one item and hands out a link to the form the television can show (REQ-0016).
func (s *Server) handleCastPassMint(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	c := s.casts
	if c.base == "" || !s.checkFfmpeg() {
		castError(w, http.StatusNotFound, "Casting is not set up on this server.")
		return
	}
	var req castPassRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		castError(w, http.StatusBadRequest, "A JSON body is needed.")
		return
	}
	form, start := "", time.Now()
	defer func() { s.castAsked(start, &req, form) }()
	if req.Live {
		form = s.mintLive(w, r, req)
		return
	}

	q := url.Values{}
	if req.Magnet != "" {
		q.Set("magnet", req.Magnet)
		if req.FileIndex != nil {
			q.Set("fileIndex", strconv.Itoa(*req.FileIndex))
		}
	} else {
		q.Set("url", req.URL)
	}
	input := streaming.ResolvePlaybackQuery(r.Context(), r, q, nil)
	if input == "" {
		castError(w, http.StatusBadRequest, "This source cannot be cast.")
		return
	}
	release := c.torrents.Hold(req.Magnet)
	info, err := c.probe(r.Context(), input)
	if err != nil {
		release()
		castError(w, http.StatusBadGateway, "This video could not be inspected, so it is not clear that the TV can show it.")
		return
	}
	plan, ok := streaming.PlanCast(info, req.AudioStream)
	if !ok {
		release()
		castError(w, http.StatusUnprocessableEntity, "This file has no video to show.")
		return
	}
	if req.Magnet != "" && req.FileIndex == nil {
		// Name the file, so the link keeps to it when another viewer picks a different one from the same torrent.
		if i, ok := c.torrents.SelectedFile(req.Magnet); ok {
			req.FileIndex = &i
			q.Set("fileIndex", strconv.Itoa(i))
			input = streaming.ResolvePlaybackQuery(r.Context(), r, q, nil)
		}
	}
	plan.Direct = plan.Direct && req.Magnet != "" // other sources always pass through the converter, copied when possible
	p := &castPass{test: req.Test, input: input, plan: plan, duration: info.Duration, file: "stream.mp4"}
	if plan.Direct {
		p.magnet, p.fileIndex, p.file = req.Magnet, req.FileIndex, "video.mp4"
	}
	lifetime := castOpenEnded
	if info.Duration > 0 {
		lifetime = time.Duration(info.Duration*float64(time.Second)) + castGrace
	}
	if !c.add(p, lifetime, release) {
		release()
		castError(w, http.StatusTooManyRequests, "Too many casts are open.")
		return
	}
	c.dropIfUnused(p)
	form = plan.Form()
	writeJSON(w, http.StatusCreated, castPassReply{
		ID: p.token, URL: c.link(p, p.file), ContentType: "video/mp4", Duration: info.Duration, Restart: !plan.Direct, Form: plan.Form(),
	})
}

// mintLive answers a link for a channel and returns its form, empty when it was refused.
func (s *Server) mintLive(w http.ResponseWriter, r *http.Request, req castPassRequest) string {
	c := s.casts
	ch, ok := c.findChannel(r.Context(), req.URL)
	if !ok || (isKidsModeRequest(r) && ch.Category != "Kids") {
		castError(w, http.StatusNotFound, "This channel is not in the directory.")
		return ""
	}
	p := &castPass{test: req.Test, channel: ch.StreamURL}
	if !c.add(p, castOpenEnded, func() {}) {
		castError(w, http.StatusTooManyRequests, "Too many casts are open.")
		return ""
	}
	// Inspect through the link itself, so every fetch passes the relay's guard against private addresses.
	input := streaming.LoopbackOrigin(r) + "/cast-pass/" + p.token + "/" + liveFile
	info, err := c.probeLive(r.Context(), input)
	if err != nil {
		p.end()
		castError(w, http.StatusBadGateway, "This channel is offline, or its format is not one the TV can show.")
		return ""
	}
	reply := castPassReply{ID: p.token, URL: c.link(p, liveFile), ContentType: "application/vnd.apple.mpegurl", Live: true, Form: "original"}
	if !streaming.LiveRelayable(info) {
		plan, ok := streaming.PlanLive(info)
		if !ok {
			p.end()
			castError(w, http.StatusUnprocessableEntity, "This channel has no video to show.")
			return ""
		}
		c.mu.Lock()
		p.input, p.plan, p.file = input, plan, "stream.mp4"
		c.mu.Unlock()
		reply.URL, reply.ContentType, reply.Form = c.link(p, p.file), "video/mp4", plan.Form()
	}
	c.dropIfUnused(p)
	writeJSON(w, http.StatusCreated, reply)
	return reply.Form
}

func (c *castPasses) link(p *castPass, file string) string {
	return c.base + "/cast-pass/" + p.token + "/" + file
}

// handleCastPassDrop lets the web client give back a link that was never cast.
func (s *Server) handleCastPassDrop(w http.ResponseWriter, r *http.Request) {
	if p := s.casts.get(r.PathValue("token")); p != nil {
		p.end()
	}
	w.WriteHeader(http.StatusNoContent)
}

const liveFile = "live.m3u8"

// handleCastPass serves the one item a pass was made for. The cast service sends DELETE when the cast has ended.
func (s *Server) handleCastPass(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Access-Control-Allow-Origin", "*") // the receiver's player reads segments from its own origin
	c := s.casts
	p := c.get(r.PathValue("token"))
	if p == nil {
		http.Error(w, "This link has ended", http.StatusNotFound)
		return
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead:
	case http.MethodDelete:
		p.end()
		w.WriteHeader(http.StatusNoContent)
		return
	case http.MethodOptions:
		w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD")
		w.Header().Set("Access-Control-Allow-Headers", "Range")
		w.WriteHeader(http.StatusNoContent)
		return
	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	p.requests.Add(1)

	// A transfer under way ends with the pass, also when the receiver is paused and reads nothing.
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	cut := make(chan struct{})
	stop := context.AfterFunc(p.ctx, func() {
		defer close(cut)
		cancel()
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now())
	})
	defer func() {
		if !stop() {
			<-cut
		}
	}()
	r = r.WithContext(ctx)

	c.mu.Lock()
	file := p.file
	c.mu.Unlock()
	rest := r.PathValue("rest")
	switch {
	case p.channel != "" && rest == liveFile:
		live.Relay(w, r, p.channel, live.RelayOptions{Ref: p.ref("relay/"), AllowPrivate: c.allowPrivate})
	case p.channel != "" && strings.HasPrefix(rest, "relay/"):
		parts := strings.Split(rest, "/") // relay/<signature>/<address>/<name>
		if len(parts) != 4 {
			http.NotFound(w, r)
			return
		}
		raw, err := base64.RawURLEncoding.DecodeString(parts[2])
		if err != nil || !hmac.Equal([]byte(p.sign(string(raw))), []byte(parts[1])) {
			http.NotFound(w, r)
			return
		}
		live.Relay(w, r, string(raw), live.RelayOptions{Ref: p.ref("../../"), AllowPrivate: c.allowPrivate})
	case file == "" || rest != file:
		http.NotFound(w, r)
	case p.magnet != "":
		s.torrents.ServeStream(w, r, p.magnet, p.fileIndex)
	default:
		p.serveConverted(w, r)
	}
}

func (p *castPass) serveConverted(w http.ResponseWriter, r *http.Request) {
	start, _ := strconv.ParseFloat(r.URL.Query().Get("start"), 64)
	if !(start > 0) || (p.duration > 0 && start >= p.duration) {
		start = 0
	}
	w.Header().Set("Accept-Ranges", "none")
	if rg := r.Header.Get("Range"); rg != "" && !strings.HasPrefix(rg, "bytes=0-") {
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable) // there are no bytes to count in a stream made on the fly
		return
	}
	w.Header().Set("Content-Type", "video/mp4")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	_ = streaming.StreamCast(r.Context(), p.token, p.input, start, p.plan, w)
}

func (p *castPass) sign(target string) string {
	m := hmac.New(sha256.New, p.key)
	m.Write([]byte(target))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil)[:16])
}

var reFileExt = regexp.MustCompile(`^\.[A-Za-z0-9]{1,5}$`)

// ref writes a playlist reference as a signed address under this pass, relative to the playlist (REQ-0013). It keeps
// the file extension, by which players tell a playlist from a segment.
func (p *castPass) ref(prefix string) func(string) string {
	return func(target string) string {
		ext := ".ts"
		if u, err := url.Parse(target); err == nil && reFileExt.MatchString(path.Ext(u.Path)) {
			ext = path.Ext(u.Path)
		}
		return prefix + p.sign(target) + "/" + base64.RawURLEncoding.EncodeToString([]byte(target)) + "/part" + ext
	}
}
