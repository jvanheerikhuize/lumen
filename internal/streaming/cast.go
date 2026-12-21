package streaming

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// What the television is known to show (FCT-0016): 8-bit H.264 up to 1080p30 with stereo AAC or AC-3.
const (
	castMaxWidth  = 1920
	castMaxHeight = 1080
	castMaxFPS    = 30
)

const castKeyPrefix = "cast:"

// CastPlan is the form in which an item goes to the television (REQ-0016).
type CastPlan struct {
	Direct    bool // the file as it is, with byte ranges
	CopyVideo bool
	CopyAudio bool
	Video     *MediaStreamInfo
	Audio     *MediaStreamInfo
	Live      bool // a playlist of broadcast segments
}

// Form names the plan for the viewer.
func (p CastPlan) Form() string {
	switch {
	case p.Direct:
		return "original"
	case p.CopyVideo:
		return "repackaged"
	default:
		return "converted"
	}
}

func castableVideo(v MediaStreamInfo) bool {
	return v.Codec == "h264" && (v.PixFmt == "yuv420p" || v.PixFmt == "yuvj420p") &&
		v.Height <= castMaxHeight && v.Width <= castMaxWidth && v.FPS <= castMaxFPS+0.5
}

func castableAudio(a *MediaStreamInfo) bool {
	return a == nil || a.Codec == "ac3" || (a.Codec == "aac" && a.Channels <= 2)
}

// PlanCast picks the lightest form the television is known to show. ok is false when there is no video.
func PlanCast(info MediaInfo, audioStreamIndex *int) (plan CastPlan, ok bool) {
	if info.Video == nil {
		return CastPlan{}, false
	}
	plan = CastPlan{Video: info.Video, Audio: info.Audio, CopyVideo: castableVideo(*info.Video)}
	first := -1
	for i := range info.AudioStreams {
		a := &info.AudioStreams[i]
		if first < 0 || (a.IsDefault && !info.AudioStreams[first].IsDefault) {
			first = i
		}
		if audioStreamIndex != nil && a.Index == *audioStreamIndex {
			plan.Audio = a
		}
	}
	plan.CopyAudio = castableAudio(plan.Audio)
	// The receiver plays the default (else first) audio track of a file; any other choice needs repackaging.
	playsChosen := plan.Audio == nil || (first >= 0 && info.AudioStreams[first].Index == plan.Audio.Index)
	plan.Direct = plan.CopyVideo && plan.CopyAudio && playsChosen && reMP4Container.MatchString(info.Container)
	return plan, true
}

// PlanLive picks the variant of a live channel to repackage or convert. The television gets one continuous stream: it
// does not get from one segment of a broadcast to the next without stopping (FCT-0023). The variant is the best one the television can show as it
// is, else the best one there is. Its sound is the audio track listed with it.
func PlanLive(info MediaInfo) (CastPlan, bool) {
	var best *MediaStreamInfo
	for i := range info.VideoStreams {
		v := &info.VideoStreams[i]
		if best == nil || (castableVideo(*v) && !castableVideo(*best)) ||
			(castableVideo(*v) == castableVideo(*best) && v.Height > best.Height) {
			best = v
		}
	}
	if best == nil {
		return CastPlan{}, false
	}
	audio := info.Audio
	for i := range info.AudioStreams {
		if info.AudioStreams[i].Index > best.Index { // a playlist lists the streams of one variant together
			audio = &info.AudioStreams[i]
			break
		}
	}
	return CastPlan{Video: best, Audio: audio, CopyVideo: castableVideo(*best), CopyAudio: castableAudio(audio), Live: strings.Contains(info.Container, "hls")}, true
}

// ProbeLive inspects a live channel; the answer is not kept, a channel can change its form.
func ProbeLive(ctx context.Context, input string) (MediaInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return probeMediaUncached(ctx, input)
}

// BuildCastArgs returns the ffmpeg arguments that serve plan as fragmented MP4 from second start.
func BuildCastArgs(input string, start float64, plan CastPlan, hwAccel, vaapiDevice string) []string {
	if vaapiDevice == "" {
		vaapiDevice = "/dev/dri/renderD128"
	}
	args := []string{"-hide_banner", "-loglevel", "error", "-nostdin"}
	if !plan.CopyVideo && hwAccel == "vaapi" {
		args = append(args, "-vaapi_device", vaapiDevice)
	}
	if start > 0 {
		args = append(args, "-ss", fmt.Sprintf("%.2f", start))
	}
	if plan.Live {
		// The television starts with what it is handed at once, so begin a few segments back: stations use segments
		// of two to five seconds, and with the usual three the first hiccup stops the picture.
		args = append(args, "-live_start_index", "-5")
	}
	args = append(args, "-i", input, "-map", fmt.Sprintf("0:%d", plan.Video.Index))
	if plan.Audio != nil {
		args = append(args, "-map", fmt.Sprintf("0:%d", plan.Audio.Index))
	}

	if plan.CopyVideo {
		// Both streams begin at the keyframe before start; count time from there.
		args = append(args, "-c:v", "copy", "-avoid_negative_ts", "make_zero")
	} else {
		var filters []string
		if plan.Video.FPS > castMaxFPS+0.5 {
			filters = append(filters, fmt.Sprintf("fps=%d", castMaxFPS))
		}
		scale := castScale(plan.Video.Width, plan.Video.Height)
		if hwAccel == "vaapi" {
			filters = append(filters, "format=nv12", "hwupload")
			if scale != "" {
				filters = append(filters, "scale_vaapi="+scale)
			}
		} else {
			if scale != "" {
				filters = append(filters, "scale="+scale)
			}
			filters = append(filters, "format=yuv420p")
		}
		args = append(args, "-vf", strings.Join(filters, ","))
		switch hwAccel {
		case "vaapi":
			args = append(args, "-c:v", "h264_vaapi", "-qp", "24")
		case "nvenc":
			args = append(args, "-c:v", "h264_nvenc", "-preset", "p4", "-cq", "23")
		case "qsv":
			args = append(args, "-c:v", "h264_qsv", "-global_quality", "23")
		case "videotoolbox":
			args = append(args, "-c:v", "h264_videotoolbox", "-q:v", "65")
		default:
			args = append(args, "-c:v", "libx264", "-preset", "veryfast", "-crf", "22")
		}
		args = append(args, "-profile:v", "high", "-g", "60") // a fragment every few seconds: a quick start
	}

	movflags := "frag_keyframe+empty_moov+default_base_moof"
	if plan.Audio != nil {
		if plan.CopyAudio {
			args = append(args, "-c:a", "copy")
			if plan.Live && plan.Audio.Codec == "aac" {
				args = append(args, "-bsf:a", "aac_adtstoasc") // broadcast segments carry AAC without the header MP4 needs
			}
			if !plan.CopyVideo { // converted video begins exactly at start; copied sound must not begin earlier
				args = append(args, "-copypriorss:a", "0")
			}
			if plan.Audio.Codec == "ac3" { // its header needs a first packet
				movflags = "frag_keyframe+delay_moov+default_base_moof"
			}
		} else {
			args = append(args, "-c:a", "aac", "-b:a", "192k", "-ac", "2")
		}
	}
	return append(args, "-sn", "-dn", "-f", "mp4", "-movflags", movflags, "pipe:1")
}

// castScale fits width x height inside the television's limit, keeping its shape; "" when it already fits.
func castScale(width, height int) string {
	if width <= castMaxWidth && height <= castMaxHeight {
		return ""
	}
	if width*castMaxHeight > height*castMaxWidth {
		return fmt.Sprintf("w=%d:h=-2", castMaxWidth)
	}
	return fmt.Sprintf("w=-2:h=%d", castMaxHeight)
}

// StreamCast serves plan as fragmented MP4 into w. key names the cast: a new start for it ends the previous one,
// and a browser converting the same item is left alone.
func StreamCast(ctx context.Context, key, input string, start float64, plan CastPlan, w io.Writer) error {
	return runTranscode(ctx, castKeyPrefix+key, BuildCastArgs(input, start, plan, GetConfiguredHwAccel(), os.Getenv("LUMEN_VAAPI_DEVICE")), w)
}
