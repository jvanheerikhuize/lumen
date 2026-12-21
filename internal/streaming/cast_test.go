package streaming

import (
	"bytes"
	"context"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func castInfo(container string, v MediaStreamInfo, audio ...MediaStreamInfo) MediaInfo {
	info := MediaInfo{Container: container, Video: &v, AudioStreams: audio, VideoStreams: []MediaStreamInfo{v}}
	info.Audio = pickAudio(audio)
	return info
}

func TestREQ0016_PlanCast(t *testing.T) {
	h264 := MediaStreamInfo{Codec: "h264", PixFmt: "yuv420p", Width: 1920, Height: 1080, FPS: 23.976}
	with := func(f func(*MediaStreamInfo)) MediaStreamInfo { v := h264; f(&v); return v }
	aac := MediaStreamInfo{Index: 1, Codec: "aac", Channels: 2}
	ac3 := MediaStreamInfo{Index: 1, Codec: "ac3", Channels: 6}
	two := 2
	cases := []struct {
		name  string
		info  MediaInfo
		audio *int
		form  string
		copyA bool
	}{
		{"mp4 h264 aac goes as it is", castInfo("mov,mp4,m4a", h264, aac), nil, "original", true},
		{"mp4 h264 ac3 goes as it is", castInfo("mov,mp4,m4a", h264, ac3), nil, "original", true},
		{"mkv is repackaged with its ac3", castInfo("matroska,webm", h264, ac3), nil, "repackaged", true},
		{"dts becomes aac", castInfo("matroska,webm", h264, MediaStreamInfo{Index: 1, Codec: "dts", Channels: 6}), nil, "repackaged", false},
		{"aac 5.1 becomes stereo", castInfo("mov,mp4,m4a", h264, MediaStreamInfo{Index: 1, Codec: "aac", Channels: 6}), nil, "repackaged", false},
		{"another audio track is repackaged", castInfo("mov,mp4,m4a", h264, aac, MediaStreamInfo{Index: 2, Codec: "aac", Channels: 2}), &two, "repackaged", true},
		{"hevc", castInfo("mov,mp4,m4a", with(func(v *MediaStreamInfo) { v.Codec = "hevc" }), aac), nil, "converted", true},
		{"10-bit h264", castInfo("matroska,webm", with(func(v *MediaStreamInfo) { v.PixFmt = "yuv420p10le" }), aac), nil, "converted", true},
		{"4K h264", castInfo("mov,mp4,m4a", with(func(v *MediaStreamInfo) { v.Width, v.Height = 3840, 1600 }), aac), nil, "converted", true},
		{"60 fps", castInfo("mov,mp4,m4a", with(func(v *MediaStreamInfo) { v.FPS = 59.94 }), aac), nil, "converted", true},
		{"vp9", castInfo("matroska,webm", with(func(v *MediaStreamInfo) { v.Codec = "vp9" })), nil, "converted", true},
	}
	for _, c := range cases {
		p, ok := PlanCast(c.info, c.audio)
		if !ok || p.Form() != c.form || p.CopyAudio != c.copyA {
			t.Errorf("%s: got %s, copy audio %v", c.name, p.Form(), p.CopyAudio)
		}
	}
	if _, ok := PlanCast(MediaInfo{}, nil); ok {
		t.Error("an item without video must be refused")
	}
}

func TestREQ0016_LivePlanTakesTheBestVariant(t *testing.T) {
	v := func(i, h int, fps float64, codec string) MediaStreamInfo {
		return MediaStreamInfo{Index: i, Codec: codec, PixFmt: "yuv420p", Width: h * 16 / 9, Height: h, FPS: fps}
	}
	a := func(i int) MediaStreamInfo { return MediaStreamInfo{Index: i, Codec: "aac", Channels: 2} }
	info := MediaInfo{
		VideoStreams: []MediaStreamInfo{v(0, 270, 25, "h264"), v(2, 1080, 50, "h264"), v(4, 720, 25, "h264")},
		AudioStreams: []MediaStreamInfo{a(1), a(3), a(5)},
	}
	if p, ok := PlanLive(info); !ok || p.Video.Index != 4 || p.Audio.Index != 5 || !p.CopyVideo {
		t.Fatalf("got %+v", p)
	}
	info.VideoStreams = []MediaStreamInfo{v(0, 270, 25, "hevc"), v(2, 1080, 25, "hevc")}
	if p, ok := PlanLive(info); !ok || p.Video.Index != 2 || p.Audio.Index != 3 || p.CopyVideo {
		t.Fatalf("got %+v", p)
	}
}

func TestREQ0016_CastArgsScaleAndRate(t *testing.T) {
	plan, _ := PlanCast(castInfo("matroska", MediaStreamInfo{Codec: "hevc", PixFmt: "yuv420p10le", Width: 3840, Height: 1600, FPS: 60}), nil)
	if got := strings.Join(BuildCastArgs("in", 0, plan, "vaapi", ""), " "); !strings.Contains(got, "-vf fps=30,format=nv12,hwupload,scale_vaapi=w=1920:h=-2 -c:v h264_vaapi") {
		t.Errorf("vaapi: %s", got)
	}
	if got := strings.Join(BuildCastArgs("in", 0, plan, "none", ""), " "); !strings.Contains(got, "-vf fps=30,scale=w=1920:h=-2,format=yuv420p -c:v libx264") {
		t.Errorf("software: %s", got)
	}
}

// Real conversions: what comes out must be in the form the television is known to show.
func TestREQ0016_CastStreamsAreCastable(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	enc, _ := exec.Command("ffmpeg", "-hide_banner", "-encoders").Output()
	if !bytes.Contains(enc, []byte("libx265")) || !bytes.Contains(enc, []byte("libx264")) {
		t.Skip("ffmpeg has no libx264/libx265")
	}
	t.Setenv("LUMEN_HWACCEL", "none")
	for _, c := range []struct {
		name  string
		args  []string
		form  string
		audio string
	}{
		{"hevc.mkv", []string{"-c:v", "libx265", "-pix_fmt", "yuv420p10le", "-c:a", "ac3"}, "converted", "ac3"},
		{"hi10p.mkv", []string{"-c:v", "libx264", "-pix_fmt", "yuv420p10le", "-c:a", "flac"}, "converted", "aac"},
		{"h264.mkv", []string{"-c:v", "libx264", "-pix_fmt", "yuv420p", "-g", "30", "-c:a", "ac3"}, "repackaged", "ac3"},
		{"aac.mkv", []string{"-c:v", "libx264", "-pix_fmt", "yuv420p", "-g", "30", "-ac", "2", "-c:a", "aac"}, "repackaged", "aac"},
		{"flac.mkv", []string{"-c:v", "libx264", "-pix_fmt", "yuv420p", "-g", "30", "-c:a", "flac"}, "repackaged", "aac"},
		{"hevcaac.mkv", []string{"-c:v", "libx265", "-pix_fmt", "yuv420p", "-ac", "2", "-c:a", "aac"}, "converted", "aac"},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := filepath.Join(t.TempDir(), c.name)
			args := append([]string{"-v", "error", "-f", "lavfi", "-i", "testsrc2=s=320x180:r=30:d=8", "-f", "lavfi", "-i", "sine=d=8"}, c.args...)
			if out, err := exec.Command("ffmpeg", append(args, in)...).CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			info, err := ProbeMedia(context.Background(), in)
			if err != nil {
				t.Fatal(err)
			}
			plan, _ := PlanCast(info, nil)
			if plan.Form() != c.form {
				t.Fatalf("form %s", plan.Form())
			}
			var buf bytes.Buffer
			if err := StreamCast(context.Background(), c.name, in, 5, plan, &buf); err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(t.TempDir(), "out.mp4")
			if err := os.WriteFile(out, buf.Bytes(), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := ProbeMedia(context.Background(), out)
			if err != nil {
				t.Fatal(err)
			}
			if !castableVideo(*got.Video) || got.Audio == nil || got.Audio.Codec != c.audio {
				t.Fatalf("video %+v audio %+v", got.Video, got.Audio)
			}
			if got.Duration < 2.5 || got.Duration > 4.2 {
				t.Fatalf("starting at 5 of 8 seconds left %.2f", got.Duration)
			}
			raw, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "stream=start_time", "-of", "csv=p=0", out).Output()
			if err != nil {
				t.Fatal(err)
			}
			var at []float64
			for _, f := range strings.Fields(string(raw)) {
				v, _ := strconv.ParseFloat(f, 64)
				at = append(at, v)
			}
			if len(at) != 2 || at[0] < 0 || at[1] < 0 || math.Abs(at[0]-at[1]) > 0.15 {
				t.Fatalf("picture and sound start at %v", at)
			}
		})
	}
}

func TestREQ0015_HeldSwarmSurvivesReleaseAndIdle(t *testing.T) {
	const hash = "0123456789abcdef0123456789abcdef01234567"
	const magnet = "magnet:?xt=urn:btih:" + hash
	mgr := NewTorrentEngineManager(t.TempDir())
	old := time.Now().Add(-time.Hour)
	mgr.RegisterMockSwarm(hash, old, "")
	release := mgr.Hold(magnet)
	if mgr.Release(magnet) || len(mgr.EvictIdleSwarms(time.Now(), MaxIdleTime)) != 0 {
		t.Fatal("a held swarm was dropped")
	}
	release()
	release()
	if mgr.Release(magnet) {
		t.Fatal("the swarm its player released must go when the cast ends")
	}

	mgr.RegisterMockSwarm(hash, old, "")
	mgr.Hold(magnet)()
	if len(mgr.EvictIdleSwarms(time.Now(), MaxIdleTime)) != 0 {
		t.Fatal("idle time must count from the end of the cast")
	}
	if !mgr.Release(magnet) {
		t.Fatal("a swarm still in use must stay after the cast")
	}
}

func TestREQ0015_BrowserConversionsMakeRoomBeforeACast(t *testing.T) {
	if got := transcodeVictim([]string{castKeyPrefix + "a", "film"}); got != "film" {
		t.Fatal(got)
	}
	if got := transcodeVictim([]string{castKeyPrefix + "a", castKeyPrefix + "b"}); got != castKeyPrefix+"a" {
		t.Fatal(got)
	}
}

// Broadcast segments with AAC as a transport stream carries it must come out as one stream with picture and sound.
func TestREQ0016_LiveSegmentsBecomeOneStream(t *testing.T) { // FCT-0023
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg is not installed")
	}
	dir := t.TempDir()
	in := filepath.Join(dir, "live.m3u8")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=s=320x180:r=25:d=12", "-f", "lavfi", "-i", "sine=d=12", "-c:v", "libx264",
		"-pix_fmt", "yuv420p", "-g", "50", "-c:a", "aac", "-ac", "2", "-f", "hls", "-hls_time", "2", "-hls_list_size", "0", in).CombinedOutput(); err != nil {
		t.Skipf("%v: %s", err, out)
	}
	info, err := ProbeMedia(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	plan, ok := PlanLive(info)
	if !ok || !plan.Live || plan.Form() != "repackaged" || !plan.CopyAudio {
		t.Fatalf("%+v", plan)
	}
	var buf bytes.Buffer
	if err := StreamCast(context.Background(), "live", in, 0, plan, &buf); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.mp4")
	if err := os.WriteFile(out, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ProbeMedia(context.Background(), out)
	if err != nil {
		t.Fatal(err)
	}
	if got.Audio == nil || got.Audio.Codec != "aac" || !castableVideo(*got.Video) || got.Duration < 11.5 {
		t.Fatalf("%+v", got)
	}
}
