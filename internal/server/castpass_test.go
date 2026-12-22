package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jvanheerikhuize/lumen/internal/state"
	"github.com/jvanheerikhuize/lumen/internal/streaming"
	"github.com/jvanheerikhuize/lumen/internal/types"
)

const testMagnet = "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567"

func castServer(t *testing.T, base string) (*Server, *httptest.Server) {
	t.Helper()
	store, err := state.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	s, err := New(Config{StateStore: store, CastBase: base, TorrentManager: streaming.NewTorrentEngineManager(t.TempDir())})
	if err != nil {
		t.Fatal(err)
	}
	s.ffmpegOnce.Do(func() { s.ffmpegOK = true })
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	return s, srv
}

func mint(t *testing.T, srv *httptest.Server, body string, header ...string) (int, castPassReply, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/cast-pass", strings.NewReader(body))
	if len(header) == 2 {
		req.Header.Set(header[0], header[1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out castPassReply
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out, string(raw)
}

// local turns the link for the television into one on the test server.
func local(srv *httptest.Server, link string) string {
	return srv.URL + strings.TrimPrefix(link, "http://tv.test/lumen")
}

func do(t *testing.T, method, u string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest(method, u, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func hevcProbe(context.Context, string) (streaming.MediaInfo, error) {
	v := streaming.MediaStreamInfo{Codec: "hevc", PixFmt: "yuv420p", Width: 1920, Height: 1080}
	return streaming.MediaInfo{Container: "matroska", Duration: 5400, Video: &v, VideoStreams: []streaming.MediaStreamInfo{v}}, nil
}

func TestREQ0015_NoCastingWithoutBase(t *testing.T) {
	_, srv := castServer(t, "")
	if _, b := do(t, "GET", srv.URL+"/api/cast"); !strings.Contains(b, `"enabled":false`) {
		t.Fatal(b)
	}
	if code, _, _ := mint(t, srv, `{"magnet":"`+testMagnet+`"}`); code != http.StatusNotFound {
		t.Fatal(code)
	}
}

func TestREQ0015_LinkServesOneItemUntilTheCastEnds(t *testing.T) {
	s, srv := castServer(t, "http://tv.test/lumen/")
	s.casts.probe = hevcProbe
	code, p, raw := mint(t, srv, `{"magnet":"`+testMagnet+`"}`)
	if code != http.StatusCreated || !p.Restart || p.Form != "converted" || p.Duration != 5400 || p.ContentType != "video/mp4" {
		t.Fatalf("%d %s", code, raw)
	}
	if len(p.ID) != 32 || p.URL != "http://tv.test/lumen/cast-pass/"+p.ID+"/stream.mp4" {
		t.Fatalf("link %s", p.URL)
	}
	u := local(srv, p.URL)
	changed := "x" + p.ID[1:]
	if changed == p.ID { // one in 64 tokens begins with an x already
		changed = "y" + p.ID[1:]
	}
	if resp, _ := do(t, "HEAD", u); resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "video/mp4" || resp.Header.Get("Accept-Ranges") != "none" {
		t.Fatalf("HEAD %d %v", resp.StatusCode, resp.Header)
	}
	for _, other := range []string{
		strings.Replace(u, "stream.mp4", "video.mp4", 1),
		strings.Replace(u, "stream.mp4", "live.m3u8", 1),
		strings.Replace(u, "stream.mp4", "relay/a/b/part.ts", 1),
		strings.Replace(u, p.ID, changed, 1),
		srv.URL + "/cast-pass/",
	} {
		if resp, _ := do(t, "GET", other); resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s: %d", other, resp.StatusCode)
		}
	}
	if resp, _ := do(t, "DELETE", u); resp.StatusCode != http.StatusNoContent {
		t.Fatal(resp.StatusCode)
	}
	if resp, _ := do(t, "GET", u); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("after the cast ended: %d", resp.StatusCode)
	}
}

func TestREQ0015_UnusedLinkEnds(t *testing.T) {
	s, srv := castServer(t, "http://tv.test/lumen")
	s.casts.probe = hevcProbe
	s.casts.unusedAfter = 50 * time.Millisecond
	_, p, _ := mint(t, srv, `{"magnet":"`+testMagnet+`"}`)
	time.Sleep(300 * time.Millisecond)
	if resp, _ := do(t, "HEAD", local(srv, p.URL)); resp.StatusCode != http.StatusNotFound {
		t.Fatal(resp.StatusCode)
	}
}

func TestREQ0015_AtMostSixteenLinks(t *testing.T) {
	s, srv := castServer(t, "http://tv.test/lumen")
	s.casts.probe = hevcProbe
	for i := 0; i < castMaxPasses; i++ {
		if code, _, b := mint(t, srv, `{"magnet":"`+testMagnet+`"}`); code != http.StatusCreated {
			t.Fatal(i, b)
		}
	}
	if code, _, _ := mint(t, srv, `{"magnet":"`+testMagnet+`"}`); code != http.StatusTooManyRequests {
		t.Fatal(code)
	}
}

func TestREQ0016_UninspectableItemIsRefused(t *testing.T) {
	s, srv := castServer(t, "http://tv.test/lumen")
	s.casts.probe = func(context.Context, string) (streaming.MediaInfo, error) {
		return streaming.MediaInfo{}, errors.New("http://127.0.0.1:3000/secret: broken")
	}
	code, _, b := mint(t, srv, `{"magnet":"`+testMagnet+`"}`)
	if code != http.StatusBadGateway || strings.Contains(b, "secret") {
		t.Fatalf("%d %s", code, b)
	}
	if code, _, _ := mint(t, srv, `{"url":"http://127.0.0.1/x.mp4"}`); code != http.StatusBadRequest {
		t.Fatalf("private address: %d", code)
	}
}

func liveUpstream(t *testing.T) *httptest.Server {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/master.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			_, _ = io.WriteString(w, "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1\nlow/index.m3u8\n")
		case "/low/index.m3u8":
			_, _ = io.WriteString(w, "#EXTM3U\n#EXTINF:4,\nseg1.ts?x=1\n")
		case "/low/seg1.ts":
			_, _ = io.WriteString(w, "segment "+r.URL.RawQuery)
		default:
			_, _ = io.WriteString(w, "other")
		}
	}))
	t.Cleanup(up.Close)
	return up
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return lines[len(lines)-1]
}

func TestREQ0015_LiveLinkServesOnlyItsChannel(t *testing.T) {
	up := liveUpstream(t)
	s, srv := castServer(t, "http://tv.test/lumen")
	s.casts.allowPrivate = true
	s.casts.findChannel = func(_ context.Context, u string) (types.LiveChannel, bool) {
		return types.LiveChannel{StreamURL: u, Category: "News"}, strings.HasPrefix(u, up.URL)
	}
	h264 := streaming.MediaStreamInfo{Codec: "h264", PixFmt: "yuv420p", Width: 1280, Height: 720, FPS: 25}
	s.casts.probeLive = func(_ context.Context, in string) (streaming.MediaInfo, error) {
		return streaming.MediaInfo{Video: &h264, VideoStreams: []streaming.MediaStreamInfo{h264}}, nil
	}
	body := `{"live":true,"url":"` + up.URL + `/master.m3u8"}`
	if code, _, _ := mint(t, srv, `{"live":true,"url":"https://example.org/x.m3u8"}`); code != http.StatusNotFound {
		t.Fatalf("a channel outside the directory: %d", code)
	}
	if code, _, _ := mint(t, srv, body, "X-Gatehouse-User", "kid"); code != http.StatusCreated {
		t.Fatalf("adult account: %d", code)
	}
	code, p, raw := mint(t, srv, body)
	if code != http.StatusCreated || !p.Live || p.Restart || p.Form != "repackaged" || !strings.HasSuffix(p.URL, "/stream.mp4") {
		t.Fatalf("%d %s", code, raw)
	}

	master := strings.Replace(local(srv, p.URL), "stream.mp4", "live.m3u8", 1) // what the converter reads
	resp, text := do(t, "GET", master)
	if resp.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatal("the receiver's player needs CORS")
	}
	ref := lastLine(text)
	if strings.Contains(text, up.URL) || !strings.HasPrefix(ref, "relay/") || !strings.HasSuffix(ref, "/part.m3u8") {
		t.Fatal(text)
	}
	variant := strings.TrimSuffix(master, "live.m3u8") + ref
	_, text = do(t, "GET", variant)
	seg := lastLine(text)
	if !strings.HasPrefix(seg, "../../") || !strings.HasSuffix(seg, "/part.ts") {
		t.Fatal(text)
	}
	segURL := strings.TrimSuffix(master, "live.m3u8") + "relay/" + strings.TrimPrefix(seg, "../../")
	if _, b := do(t, "GET", segURL); b != "segment x=1" {
		t.Fatalf("segment: %q", b)
	}
	// Another address on the same host, signed for the segment, must not be served.
	parts := strings.Split(segURL, "/")
	parts[len(parts)-2] = "aHR0cDovL2V4YW1wbGUub3JnLw"
	if resp, _ := do(t, "GET", strings.Join(parts, "/")); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("changed address: %d", resp.StatusCode)
	}
	// A signature is worth nothing under another pass.
	_, p2, _ := mint(t, srv, body)
	if resp, _ := do(t, "GET", strings.Replace(segURL, p.ID, p2.ID, 1)); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("other pass: %d", resp.StatusCode)
	}
}

func TestREQ0014_KidsAccountCastsOnlyKidsChannels(t *testing.T) {
	s, srv := castServer(t, "http://tv.test/lumen")
	s.casts.findChannel = func(_ context.Context, u string) (types.LiveChannel, bool) {
		return types.LiveChannel{StreamURL: u, Category: "News"}, true
	}
	if code, _, _ := mint(t, srv, `{"live":true,"url":"https://example.org/x.m3u8","kids":1}`, "X-Gatehouse-Kids", "true"); code == http.StatusCreated {
		t.Fatal(code)
	}
}

func TestREQ0015_EndingThePassCutsARunningTransfer(t *testing.T) {
	started := make(chan struct{}, 1)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write(make([]byte, 1024))
		w.(http.Flusher).Flush()
		started <- struct{}{}
		<-r.Context().Done()
	}))
	defer up.Close()
	s, srv := castServer(t, "http://tv.test/lumen")
	s.casts.allowPrivate = true
	p := &castPass{channel: up.URL + "/x.m3u8"}
	s.casts.add(p, time.Hour, func() {})
	done := make(chan struct{})
	// Fetch a segment-like endless answer through a signed address.
	target := up.URL + "/endless.ts"
	go func() {
		defer close(done)
		resp, err := http.Get(srv.URL + "/cast-pass/" + p.token + "/" + p.ref("relay/")(target))
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
		}
	}()
	<-started
	p.end()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the transfer went on after the pass ended")
	}
}
