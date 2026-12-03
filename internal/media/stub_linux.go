//go:build linux && !android

// Linux playback backend uses MyGo's built-in GStreamer support: playbin
// demuxes, decodes (VA-API hardware where available), plays sound and keeps
// the clock; an appsink pulls NV12 frames into Go memory which the window
// renderer uploads as they come. This path is identical in shape to the
// Windows Media Foundation backend — localProxy handles decrypt/SABR/DASH
// preprocessing and video.OpenURL hands the proxy URL to GStreamer.

package media

import (
	"context"
	"errors"
	"image"
	"math"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

// NativeAvailable is false on Linux: GStreamer renders into ui.VideoPlayer
// which MyGo composites onto the GPU, not into an OS-native overlay layer.
const NativeAvailable = false

// --- Live: a streamed video or live room played by GStreamer ---

type Live struct {
	vp      *ui.VideoPlayer
	release func()

	mu     sync.Mutex
	closed bool
	vod    bool

	speed   float64
	muted   bool
	userVol float64
	paused  bool
}

func newLive(vp *ui.VideoPlayer, release func(), vod bool, opts StreamOptions) *Live {
	return &Live{vp: vp, release: release, vod: vod, speed: 1, userVol: 1}
}

// ErrNoSystemPlayer is returned when GStreamer 1.x is missing on Linux.
var ErrNoSystemPlayer = video.ErrUnsupported

// --- Live methods mirror the Windows Media Foundation backend ---

func (l *Live) Player() *ui.VideoPlayer {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.vp
}

func (l *Live) Sync() {} // GStreamer drives the clock itself

func (l *Live) Play() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || l.vp == nil {
		return
	}
	l.paused = false
	l.vp.Play()
}

func (l *Live) Pause() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || l.vp == nil {
		return
	}
	l.paused = true
	l.vp.Pause()
}

func (l *Live) SetSpeed(speed float64) {
	if math.IsNaN(speed) || math.IsInf(speed, 0) || speed <= 0 {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || l.vp == nil {
		return
	}
	l.speed = speed
	l.vp.SetRate(speed)
}

func (l *Live) SetMuted(muted bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || l.vp == nil {
		return
	}
	l.muted = muted
	l.vp.SetMuted(muted)
}

func (l *Live) SetVolume(volume float64) {
	if math.IsNaN(volume) || math.IsInf(volume, 0) {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || l.vp == nil {
		return
	}
	l.userVol = max(0, min(1, volume))
	l.vp.SetVolume(l.userVol)
}

func (l *Live) SetLoop(loop bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || l.vp == nil {
		return
	}
	l.vp.SetLoop(loop)
}

func (l *Live) Position() time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || l.vp == nil {
		return 0
	}
	return l.vp.Position()
}

func (l *Live) Duration() time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || !l.vod || l.vp == nil {
		return 0
	}
	return l.vp.Duration()
}

func (l *Live) Seeking() bool { return false }
func (l *Live) Seek(t time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || l.vp == nil {
		return
	}
	l.vp.Seek(t)
}

// Frame / Next return nothing: engine-driven, ui.VideoPlayer is the source.
func (l *Live) Frame() (ui.VideoFrame, error)             { return ui.VideoFrame{}, nil }
func (l *Live) Next() (ui.VideoFrame, error)              { return ui.VideoFrame{}, nil }
func (l *Live) WaitReady() (int, int, error)              { return 0, 0, nil }
func (l *Live) Rewind() error                              { return nil }
func (l *Live) UntilEnd() time.Duration                    { return 0 }
func (l *Live) UsePixels() error                           { return nil }
func (l *Live) Snapshot() (*image.RGBA, error)             { return nil, nil }
func (l *Live) NewLayer() (*Layer, error)                  { return nil, nil }
func (l *Live) SetLoudnessNorm(bool)                       {}
func (l *Live) SetLoudnessMeta(LoudnessMeta)               {}

func (l *Live) Close() error {
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return nil
	}
	l.closed = true
	vp, rel := l.vp, l.release
	l.vp = nil
	l.release = nil
	l.mu.Unlock()
	if vp != nil {
		vp.Close()
	}
	if rel != nil {
		rel()
	}
	return nil
}

// --- Open functions ---

func OpenLive(ctx context.Context, source string, headers map[string]string) (*Live, error) {
	return openStreamOptions(ctx, source, StreamOptions{Headers: headers}, false)
}

func OpenLiveWithOptions(ctx context.Context, source string, opts StreamOptions) (*Live, error) {
	return openStreamOptions(ctx, source, opts, false)
}

func OpenVideo(ctx context.Context, source string, headers map[string]string) (*Live, error) {
	return openStreamOptions(ctx, source, StreamOptions{Headers: headers}, true)
}

func OpenVideoWithOptions(ctx context.Context, source string, opts StreamOptions) (*Live, error) {
	return openStreamOptions(ctx, source, opts, true)
}

func OpenNative(ctx context.Context, source string, headers map[string]string, vod bool) (*Live, error) {
	return openStreamOptions(ctx, source, StreamOptions{Headers: headers}, vod)
}

func OpenNativeWithOptions(ctx context.Context, source string, opts StreamOptions, vod bool) (*Live, error) {
	return openStreamOptions(ctx, source, opts, vod)
}

// openStreamOptions routes every URL through localProxy: it carries the
// stream's HTTP headers (douyin/tiktok CDNs require Referer + User-Agent
// + auth cookies), follows 302 redirects while preserving them, and also
// handles optional decrypt / SABR / DASH bridging / split-audio. The
// proxy URL is then handed to GStreamer, which never talks to the CDN
// directly — so it always sees a locally-served stream, no 403.
func openStreamOptions(ctx context.Context, source string, opts StreamOptions, vod bool) (*Live, error) {
	if source == "" {
		return nil, errors.New("media: empty stream address")
	}
	proxyURL, release, err := localProxy.registerOptions(ctx, source, opts, vod)
	if err != nil {
		return nil, err
	}
	vp, err := video.OpenURL(proxyURL)
	if err != nil {
		if release != nil {
			release()
		}
		return nil, err
	}
	// Let the engine's held/muted lifecycle take over: NewEngineVideoPlayer
	// creates the player in held mode; the app calls SetMuted(!sound) and
	// Play in pl.play(), which un-holds and starts the pipeline on the
	// next frame build.
	return newLive(vp, release, vod, opts), nil
}

// --- File / VideoDecoder / AudioDecoder stubs: not wired on Linux yet ---

type File struct{}
func Open(path string) (*File, error) { return nil, ErrNoSystemPlayer }
func (f *File) Close() error         { return nil }

type VideoDecoder struct{}
func (d *VideoDecoder) Close() error                   { return nil }
func (d *VideoDecoder) Decode() (ui.VideoFrame, error) { return ui.VideoFrame{}, nil }
func (d *VideoDecoder) Next() (ui.VideoFrame, error)  { return ui.VideoFrame{}, nil }
func (d *VideoDecoder) RewindTo(time.Duration) error   { return nil }
func (d *VideoDecoder) Rewind() error                  { return nil }

type AudioDecoder struct{}
func (d *AudioDecoder) Close() error { return nil }

// --- WarmVideo / PreloadStream stubs ---

type WarmVideo struct{}

func PreloadStream(ctx context.Context, source string, opts StreamOptions) *WarmVideo {
	return &WarmVideo{}
}

func NewWarm(ctx context.Context, url string, opts StreamOptions, vod bool) *WarmVideo {
	return &WarmVideo{}
}

func (w *WarmVideo) OpenContext(ctx context.Context, native bool) (*Live, error) {
	return nil, ErrNoSystemPlayer
}
func (w *WarmVideo) Close() {}

// --- Layer: on Linux no independent native layer (engine renders directly) ---

type Layer struct{}

func (l *Layer) PlaceIn(window uintptr, picture, clip ui.Rect, cover bool, radius float32) error {
	return nil
}
func (l *Layer) Ready() bool                   { return false }
func (l *Layer) Hidden() bool                  { return false }
func (l *Layer) VisibleIn(window uintptr) bool { return false }
func (l *Layer) Hide(window uintptr)           {}
func (l *Layer) Close()                        {}

// --- Music: audio-only via GStreamer ---

type Music struct{}

func OpenMusic(ctx context.Context, source string, opts StreamOptions, start, end time.Duration) (*Music, error) {
	return nil, ErrNoSystemPlayer
}

func (m *Music) Play()                 {}
func (m *Music) Pause()                {}
func (m *Music) Playing() bool         { return false }
func (m *Music) SetMuted(bool)         {}
func (m *Music) SetVolume(float64)     {}
func (m *Music) SetLoudnessNorm(bool)  {}
func (m *Music) Close()                {}

// --- PreferH264 keeps the selection conservative on Linux, matching macOS / Windows.

const PreferH264 = true

// --- Stream start parameters (shared across darwin / windows / linux) ---

const (
	fragStartBack = 0    // ms
	fragStartHold = 2000 // ms
)

// --- Hardware capability probes ---

// SupportsHEVCHardware reports whether GStreamer can decode HEVC in hardware
// (VA-API on AMD/Intel, NVDEC on NVIDIA). Default false until probed.
func SupportsHEVCHardware() bool { return false }

// SupportsAV1Hardware reports whether GStreamer can decode AV1 in hardware.
// Very few Linux boxes have AV1 hardware decoders so default to false.
func SupportsAV1Hardware() bool { return false }

// SABRSupportsAV1 reports whether a YouTube SABR stream in AV1 plays.
// Defaults to false on Linux — AV1 in hardware is rare and software decode
// on old CPUs is too slow for adaptive streaming. Users with a modern CPU
// and the dav1d plugin can flip a feature flag later.
func SABRSupportsAV1() bool { return false }
