package streaming

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/types/infohash"
	"github.com/jvanheerikhuize/lumen/internal/types"
	"golang.org/x/time/rate"
)

const (
	HeadMinBytes = 8 * 1024 * 1024  // 8 MB
	HeadMaxBytes = 16 * 1024 * 1024 // 16 MB
	TailBytes    = 4 * 1024 * 1024  // 4 MB
	MaxIdleTime  = 20 * time.Minute // 20 minutes
)

// BufferStatus represents the pre-buffer readiness state returned by /api/stream/prepare.
type BufferStatus struct {
	State            string                  `json:"state"` // "connecting" | "buffering" | "ready" | "error"
	Error            string                  `json:"error,omitempty"`
	FileName         string                  `json:"fileName,omitempty"`
	FileSize         int64                   `json:"fileSize"`
	HeadBytes        int64                   `json:"headBytes"`
	HeadTarget       int64                   `json:"headTarget"`
	TailReady        bool                    `json:"tailReady"`
	AheadBytes       int64                   `json:"aheadBytes"`
	Complete         bool                    `json:"complete"`
	Peers            int                     `json:"peers"`
	DownloadSpeed    float64                 `json:"downloadSpeed"`
	Progress         float64                 `json:"progress"`
	DownloadedRanges [][2]float64            `json:"downloadedRanges,omitempty"`
	Files            []types.TorrentFileMeta `json:"files,omitempty"`
}

// PieceRange represents an inclusive range of BitTorrent piece indices [From, To].
type PieceRange struct {
	From int
	To   int
}

// HeadTargetFor returns the target head pre-buffer size (~0.5% of fileSize, clamped between 8 MB and 16 MB, capped at fileSize).
func HeadTargetFor(fileSize int64) int64 {
	return headShare(fileSize, 0.005, HeadMinBytes, HeadMaxBytes)
}

// noTailHeadFor returns the contiguous start that makes a file ready although its tail is missing (REQ-0003). It is much
// more than the head target, so that a file with its index at the end is not let through too early.
func noTailHeadFor(fileSize int64) int64 {
	return headShare(fileSize, 0.02, 16*1024*1024, 64*1024*1024) * 3 / 2
}

func headShare(fileSize int64, share float64, lowest, highest int64) int64 {
	if fileSize <= 0 {
		return 0
	}
	part := int64(math.Round(float64(fileSize) * share))
	return min(fileSize, max(lowest, min(highest, part)))
}

// CalculatePriorityPieceRanges computes the file's piece boundaries and high-priority head and tail piece ranges.
func CalculatePriorityPieceRanges(offset, fileLength, pieceLength int64) (first, headEnd, tailStart, last int, headTarget int64) {
	if fileLength <= 0 || pieceLength <= 0 {
		return 0, 0, 0, 0, 0
	}
	headTarget = HeadTargetFor(fileLength)
	first = int(offset / pieceLength)
	last = int((offset + fileLength - 1) / pieceLength)
	headEnd = min(last, int((offset+headTarget-1)/pieceLength))
	tailStartByte := offset + fileLength - TailBytes
	if tailStartByte < offset {
		tailStartByte = offset
	}
	tailStart = max(first, int(tailStartByte/pieceLength))
	return first, headEnd, tailStart, last, headTarget
}

// ComputeBufferMetrics calculates BufferStatus for a file given a piece completion predicate and the number of bytes
// each piece still misses (nil: only whole pieces are counted).
func ComputeBufferMetrics(
	offset, fileLength, pieceLength, fromByte int64,
	peers int,
	downloadSpeed float64,
	fileName string,
	pieceDone func(pieceIdx int) bool,
	pieceMissing func(pieceIdx int) int64,
) BufferStatus {
	if fileLength <= 0 || pieceLength <= 0 {
		return BufferStatus{State: "connecting", Peers: peers}
	}
	first, headEnd, tailStart, last, headTarget := CalculatePriorityPieceRanges(offset, fileLength, pieceLength)

	piece := first
	for piece <= last && pieceDone(piece) {
		piece++
	}
	// verified is the contiguous start on disk: only this may make the file ready or count as ahead.
	verified := max(int64(0), min(fileLength, int64(piece)*pieceLength-offset))

	// The start progress also counts what has arrived of unfinished head pieces, which load side by side. Where in a
	// piece those bytes lie is unknown, so any that could belong to a neighbouring file are left out.
	var received int64
	if pieceMissing != nil {
		for p := first; p <= headEnd; p++ {
			start := max(offset, int64(p)*pieceLength)
			inFile := min(offset+fileLength, int64(p+1)*pieceLength) - start
			inHead := min(offset+headTarget, int64(p+1)*pieceLength) - start
			received += max(0, min(inHead, inFile-pieceMissing(p)))
		}
	}

	tailReady := true
	for p := tailStart; p <= last; p++ {
		if !pieceDone(p) {
			tailReady = false
			break
		}
	}

	completed := 0
	totalPieces := last - first + 1
	for p := first; p <= last; p++ {
		if pieceDone(p) {
			completed++
		}
	}

	var downloadedRanges [][2]float64
	if totalPieces > 0 {
		const maxBuckets = 100
		bucketCount := min(totalPieces, maxBuckets)
		inSpan := false
		spanStart := 0
		for b := 0; b < bucketCount; b++ {
			pStart := first + (b*totalPieces)/bucketCount
			pEnd := first + ((b+1)*totalPieces)/bucketCount - 1
			if pEnd < pStart {
				pEnd = pStart
			}
			anyDone := false
			for p := pStart; p <= pEnd; p++ {
				if pieceDone(p) {
					anyDone = true
					break
				}
			}
			if anyDone && !inSpan {
				inSpan = true
				spanStart = b
			} else if !anyDone && inSpan {
				inSpan = false
				downloadedRanges = append(downloadedRanges, [2]float64{
					math.Round((float64(spanStart)/float64(bucketCount))*1000) / 1000,
					math.Round((float64(b)/float64(bucketCount))*1000) / 1000,
				})
			}
		}
		if inSpan {
			downloadedRanges = append(downloadedRanges, [2]float64{
				math.Round((float64(spanStart)/float64(bucketCount))*1000) / 1000,
				1.0,
			})
		}
	}

	aheadBytes := verified
	from := max(int64(0), min(fromByte, fileLength-1))
	if from > 0 {
		startPiece := int((offset + from) / pieceLength)
		p := startPiece
		for p <= last && pieceDone(p) {
			p++
		}
		if p == startPiece {
			aheadBytes = 0
		} else {
			aheadBytes = max(int64(0), min(fileLength, int64(p)*pieceLength-offset)-from)
		}
	}

	complete := completed == totalPieces
	ready := (verified >= headTarget && tailReady) ||
		verified >= noTailHeadFor(fileLength) ||
		complete

	state := "buffering"
	if ready {
		state = "ready"
	}

	return BufferStatus{
		State:            state,
		FileName:         fileName,
		FileSize:         fileLength,
		HeadBytes:        max(verified, received),
		HeadTarget:       headTarget,
		TailReady:        tailReady,
		AheadBytes:       aheadBytes,
		Complete:         complete,
		Peers:            peers,
		DownloadSpeed:    downloadSpeed,
		Progress:         float64(completed) / float64(totalPieces),
		DownloadedRanges: downloadedRanges,
	}
}

var videoExtensions = map[string]bool{
	".mp4":  true,
	".mkv":  true,
	".webm": true,
	".avi":  true,
	".mov":  true,
	".m4v":  true,
	".wmv":  true,
	".flv":  true,
	".ts":   true,
}

var mimeByExt = map[string]string{
	".mp4":  "video/mp4",
	".m4v":  "video/mp4",
	".mov":  "video/mp4",
	".webm": "video/webm",
	".ogv":  "video/ogg",
	".mkv":  "video/x-matroska",
	".avi":  "video/x-msvideo",
	".ts":   "video/mp2t",
}

func isVideoFile(name string) bool { return videoExtensions[strings.ToLower(filepath.Ext(name))] }

// SelectTargetVideoFileIndex selects either explicitIdx (if in bounds) or the largest video file (falling back to largest file overall).
// Providers sometimes point at a cover or subtitle (FCT-0020). Then the largest video is taken if the torrent holds one
// clear main film; in a pack of episodes a guess could be the wrong episode, so there the index stands and the player moves on.
func SelectTargetVideoFileIndex(files []types.TorrentFileMeta, explicitIdx *int) int {
	if len(files) == 0 {
		return -1
	}
	explicit := explicitIdx != nil && *explicitIdx >= 0 && *explicitIdx < len(files)
	if explicit && isVideoFile(files[*explicitIdx].Name) {
		return *explicitIdx
	}
	bestVideoIdx := -1
	var bestVideoLen int64 = -1
	bestAnyIdx := 0
	var bestAnyLen int64 = -1

	for i, f := range files {
		if f.Length > bestAnyLen {
			bestAnyLen = f.Length
			bestAnyIdx = i
		}
		if isVideoFile(f.Name) && f.Length > bestVideoLen {
			bestVideoLen = f.Length
			bestVideoIdx = i
		}
	}
	if explicit {
		for i, f := range files {
			if i != bestVideoIdx && isVideoFile(f.Name) && f.Length > bestVideoLen/4 {
				return *explicitIdx
			}
		}
		if bestVideoIdx < 0 {
			return *explicitIdx
		}
	}
	if bestVideoIdx >= 0 {
		return bestVideoIdx
	}
	return bestAnyIdx
}

type managedSwarm struct {
	infoHash         string
	magnet           string
	t                *torrent.Torrent
	selectedIdx      int
	askedIdx         int // the file number a caller gave, which need not be the file that was chosen
	startingSince    time.Time
	filling          bool // the rest of the file is requested too
	lastAccessed     time.Time
	ready            bool
	errMsg           string
	readyCh          chan struct{}
	lastSampleTime   time.Time
	lastDownloadByte int64
	downloadSpeed    float64
	cacheSubdir      string
}

// TorrentEngineManager manages active BitTorrent swarms, piece prioritization, and idle cleanup.
type TorrentEngineManager struct {
	mu       sync.Mutex
	client   *torrent.Client
	swarms   map[string]*managedSwarm
	cacheDir string
	stopCh   chan struct{}
	// holds counts the cast links that need a swarm; dropAfter marks swarms a player released meanwhile (REQ-0015).
	holds     map[string]int
	dropAfter map[string]bool
}

// NewTorrentEngineManager creates a new TorrentEngineManager using cacheDir (defaults to os.TempDir()/lumen-torrents).
func NewTorrentEngineManager(cacheDir string) *TorrentEngineManager {
	if cacheDir == "" {
		cacheDir = filepath.Join(os.TempDir(), "lumen-torrents")
	}
	_ = os.RemoveAll(cacheDir)
	_ = os.MkdirAll(cacheDir, 0o755)
	mgr := &TorrentEngineManager{
		swarms:    make(map[string]*managedSwarm),
		cacheDir:  cacheDir,
		stopCh:    make(chan struct{}),
		holds:     make(map[string]int),
		dropAfter: make(map[string]bool),
	}
	go mgr.periodicCleanupLoop()
	return mgr
}

var DefaultTorrentManager = NewTorrentEngineManager("")

func (m *TorrentEngineManager) periodicCleanupLoop() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			m.EvictIdleSwarms(time.Now(), MaxIdleTime)
		case <-m.stopCh:
			return
		}
	}
}

func (m *TorrentEngineManager) ensureClientLocked() (*torrent.Client, error) {
	if m.client != nil {
		return m.client, nil
	}
	_ = os.MkdirAll(m.cacheDir, 0o755)
	cfg := torrent.NewDefaultClientConfig()
	cfg.DataDir = m.cacheDir
	cfg.Seed = false
	cfg.NoUpload = false
	cfg.ListenPort = 0 // OS-assigned ephemeral port
	// The network's chatter about malformed messages from strangers would bury our own log.
	cfg.Slogger = slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	// A film cannot start before enough peers are found. By default 25 attempts wait up to 20 seconds each, and most
	// addresses of a swarm are dead, so the search for the living ones would take most of a minute (FCT-0022).
	cfg.NominalDialTimeout = 6 * time.Second
	cfg.HalfOpenConnsPerTorrent = 80
	cfg.TotalHalfOpenConns = 160
	cfg.DialRateLimiter = rate.NewLimiter(60, 60)
	cl, err := torrent.NewClient(cfg)
	if err != nil {
		return nil, err
	}
	m.client = cl
	return cl, nil
}

// RegisterMockSwarm registers a mock/synthetic swarm entry for deterministic unit testing of idle eviction.
func (m *TorrentEngineManager) RegisterMockSwarm(hash string, lastAccessed time.Time, cacheSubdir string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ch := make(chan struct{})
	close(ch)
	m.swarms[strings.ToLower(hash)] = &managedSwarm{
		infoHash:     strings.ToLower(hash),
		lastAccessed: lastAccessed,
		ready:        true,
		readyCh:      ch,
		cacheSubdir:  cacheSubdir,
	}
}

// EvictIdleSwarms stops and removes any swarm whose lastAccessed timestamp is older than maxIdle.
func (m *TorrentEngineManager) EvictIdleSwarms(now time.Time, maxIdle time.Duration) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var evicted []string
	for key, sw := range m.swarms {
		if m.holds[key] == 0 && now.Sub(sw.lastAccessed) > maxIdle {
			if sw.t != nil {
				sw.t.Drop()
			}
			if sw.cacheSubdir != "" {
				_ = os.RemoveAll(sw.cacheSubdir)
			}
			delete(m.swarms, key)
			evicted = append(evicted, key)
		}
	}
	if len(m.swarms) == 0 && len(evicted) > 0 {
		entries, _ := os.ReadDir(m.cacheDir)
		for _, e := range entries {
			_ = os.RemoveAll(filepath.Join(m.cacheDir, e.Name()))
		}
	}
	return evicted
}

// SelectedFile returns the index of the file the swarm of magnetURI serves by default.
func (m *TorrentEngineManager) SelectedFile(magnetURI string) (int, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sw := m.swarms[ExtractInfoHash(magnetURI)]
	if sw == nil || !sw.ready || sw.selectedIdx < 0 {
		return 0, false
	}
	return sw.selectedIdx, true
}

// Hold keeps the swarm of magnetURI alive until the returned func is called, whatever players and the idle
// cleanup do. When the last hold ends, a swarm its player already released is dropped.
func (m *TorrentEngineManager) Hold(magnetURI string) func() {
	key := ExtractInfoHash(magnetURI)
	if key == "" {
		return func() {}
	}
	m.mu.Lock()
	m.holds[key]++
	m.mu.Unlock()
	return sync.OnceFunc(func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.holds[key]--; m.holds[key] > 0 {
			return
		}
		delete(m.holds, key)
		if m.dropAfter[key] {
			m.dropLocked(key)
		} else if sw := m.swarms[key]; sw != nil {
			sw.lastAccessed = time.Now()
		}
	})
}

// Release stops a torrent swarm and cleans up its temporary files, unless a cast still needs it.
func (m *TorrentEngineManager) Release(magnetURI string) bool {
	key := ExtractInfoHash(magnetURI)
	if key == "" {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.holds[key] > 0 {
		m.dropAfter[key] = true
		return false
	}
	return m.dropLocked(key)
}

func (m *TorrentEngineManager) dropLocked(key string) bool {
	delete(m.dropAfter, key)
	sw, ok := m.swarms[key]
	if !ok {
		return false
	}
	delete(m.swarms, key)
	if sw.t != nil {
		sw.t.Drop()
	}
	if sw.cacheSubdir != "" {
		_ = os.RemoveAll(sw.cacheSubdir)
	}
	return true
}

func (m *TorrentEngineManager) startSwarmLocked(magnetURI string, fileIndex *int) (*managedSwarm, error) {
	cleanMagnet := strings.TrimSpace(magnetURI)
	key := ExtractInfoHash(cleanMagnet)
	if key == "" {
		return nil, errors.New("Invalid magnet URI: missing valid BitTorrent infoHash.")
	}

	if existing, ok := m.swarms[key]; ok {
		if existing.errMsg != "" {
			if existing.t != nil {
				existing.t.Drop()
			}
			delete(m.swarms, key)
		} else {
			existing.lastAccessed = time.Now()
			return existing, nil
		}
	}

	cl, err := m.ensureClientLocked()
	if err != nil {
		return nil, err
	}

	t, err := cl.AddMagnet(cleanMagnet)
	if err != nil {
		var ih infohash.T
		if hexErr := ih.FromHexString(key); hexErr != nil {
			return nil, err
		}
		t, _ = cl.AddTorrentInfoHash(ih)
	}
	allTrackers := Dedupe(append(MagnetTrackers(cleanMagnet), KnownTrackers()...))
	t.AddTrackers([][]string{allTrackers})

	selected := -1
	if fileIndex != nil {
		selected = *fileIndex
	}
	sw := &managedSwarm{
		infoHash:       key,
		magnet:         cleanMagnet,
		t:              t,
		selectedIdx:    selected,
		askedIdx:       selected,
		lastAccessed:   time.Now(),
		readyCh:        make(chan struct{}),
		lastSampleTime: time.Now(),
	}
	m.swarms[key] = sw

	go func() {
		// Also asynchronously fetch fresh trackers
		trs := GetTrackers(context.Background())
		t.AddTrackers([][]string{trs})

		timer := time.NewTimer(45 * time.Second)
		defer timer.Stop()

		select {
		case <-t.GotInfo():
			m.mu.Lock()
			sw.ready = true
			m.applyFileSelectionAndPrioritiesLocked(sw, fileIndex)
			close(sw.readyCh)
			m.mu.Unlock()
		case <-timer.C:
			m.mu.Lock()
			if !sw.ready {
				sw.errMsg = "Could not reach any peers for this torrent. Try a source with more seeds."
				t.Drop()
				close(sw.readyCh)
			}
			m.mu.Unlock()
		}
	}()

	return sw, nil
}

func (m *TorrentEngineManager) applyFileSelectionAndPrioritiesLocked(sw *managedSwarm, explicitIdx *int) {
	if sw.t == nil || sw.t.Info() == nil {
		return
	}
	tFiles := sw.t.Files()
	if len(tFiles) == 0 {
		return
	}
	metas := make([]types.TorrentFileMeta, len(tFiles))
	for i, f := range tFiles {
		metas[i] = types.TorrentFileMeta{
			Index:  i,
			Name:   filepath.Base(f.DisplayPath()),
			Length: f.Length(),
			Path:   f.DisplayPath(),
		}
	}
	idx := explicitIdx
	if idx == nil && sw.selectedIdx >= 0 {
		idx = &sw.selectedIdx
	}
	chosen := SelectTargetVideoFileIndex(metas, idx)
	if chosen < 0 || chosen >= len(tFiles) {
		return
	}
	sw.selectedIdx = chosen
	if explicitIdx != nil {
		sw.askedIdx = *explicitIdx
	}

	// Only the start and the end at first (REQ-0003): nothing else helps playback to begin (FCT-0022).
	for _, f := range tFiles {
		f.SetPriority(torrent.PiecePriorityNone)
	}
	sw.filling = false
	sw.startingSince = time.Now()

	targetFile := tFiles[chosen]
	pieceLen := sw.t.Info().PieceLength
	if pieceLen <= 0 {
		return
	}
	first, headEnd, tailStart, last, _ := CalculatePriorityPieceRanges(targetFile.Offset(), targetFile.Length(), pieceLen)
	numPieces := sw.t.NumPieces()
	for p := first; p <= headEnd && p < numPieces; p++ {
		sw.t.Piece(p).SetPriority(torrent.PiecePriorityNow)
	}
	for p := tailStart; p <= last && p < numPieces; p++ {
		// Playback waits for the tail as much as for the head: a file may keep its index there (FCT-0004).
		sw.t.Piece(p).SetPriority(torrent.PiecePriorityNow)
	}
}

// startAloneFor is how long the start and end of a file have the swarm to themselves. If they are not in by then, a piece
// may be missing from the swarm, and a longer stretch of the start can still make the file playable.
const startAloneFor = 40 * time.Second

// fillLocked requests the rest of the chosen file.
func (m *TorrentEngineManager) fillLocked(sw *managedSwarm) {
	if sw.filling || sw.t == nil || sw.t.Info() == nil {
		return
	}
	files := sw.t.Files()
	if sw.selectedIdx < 0 || sw.selectedIdx >= len(files) {
		return
	}
	files[sw.selectedIdx].Download()
	sw.filling = true
}

func (m *TorrentEngineManager) sampleSpeedLocked(sw *managedSwarm) {
	if sw.t == nil {
		return
	}
	now := time.Now()
	elapsed := now.Sub(sw.lastSampleTime).Seconds()
	if elapsed < 1.0 {
		return
	}
	st := sw.t.Stats()
	downloaded := st.BytesReadUsefulData.Int64()
	sw.downloadSpeed = max(0, float64(downloaded-sw.lastDownloadByte)/elapsed)
	sw.lastDownloadByte = downloaded
	sw.lastSampleTime = now
}

// GetBufferStatus returns the non-blocking BufferStatus for magnetURI, starting the swarm on first call.
func (m *TorrentEngineManager) GetBufferStatus(magnetURI string, fileIndex *int, fromByte int64) BufferStatus {
	key := ExtractInfoHash(magnetURI)
	if key == "" {
		return BufferStatus{
			State: "error",
			Error: "Invalid magnet URI: missing valid BitTorrent infoHash.",
		}
	}

	m.mu.Lock()
	delete(m.dropAfter, key) // a player is using it again
	sw, exists := m.swarms[key]
	if !exists {
		var err error
		sw, err = m.startSwarmLocked(magnetURI, fileIndex)
		if err != nil {
			m.mu.Unlock()
			return BufferStatus{State: "error", Error: err.Error()}
		}
	}
	sw.lastAccessed = time.Now()
	if sw.errMsg != "" {
		errMsg := sw.errMsg
		m.mu.Unlock()
		return BufferStatus{State: "error", Error: errMsg}
	}
	if !sw.ready || sw.t == nil || sw.t.Info() == nil {
		peers := 0
		if sw.t != nil {
			peers = sw.t.Stats().ActivePeers
		}
		m.mu.Unlock()
		return BufferStatus{State: "connecting", Peers: peers}
	}

	if fileIndex != nil && *fileIndex >= 0 && *fileIndex < len(sw.t.Files()) && *fileIndex != sw.askedIdx {
		m.applyFileSelectionAndPrioritiesLocked(sw, fileIndex)
	}

	tFiles := sw.t.Files()
	if sw.selectedIdx < 0 || sw.selectedIdx >= len(tFiles) {
		m.mu.Unlock()
		return BufferStatus{State: "connecting"}
	}
	targetFile := tFiles[sw.selectedIdx]
	pieceLen := sw.t.Info().PieceLength
	peers := sw.t.Stats().ActivePeers
	m.sampleSpeedLocked(sw)
	speed := sw.downloadSpeed
	tRef := sw.t
	offset := targetFile.Offset()
	fileLen := targetFile.Length()
	fileName := filepath.Base(targetFile.DisplayPath())
	m.mu.Unlock()

	numPieces := tRef.NumPieces()
	status := ComputeBufferMetrics(offset, fileLen, pieceLen, fromByte, peers, speed, fileName, func(p int) bool {
		if p < 0 || p >= numPieces {
			return false
		}
		return tRef.PieceState(p).Complete
	}, func(p int) int64 {
		if p < 0 || p >= numPieces {
			return pieceLen
		}
		return tRef.PieceBytesMissing(p)
	})
	m.mu.Lock()
	if status.State == "ready" || time.Since(sw.startingSince) > startAloneFor {
		m.fillLocked(sw)
	}
	m.mu.Unlock()
	return status
}

// GetStats returns the current TorrentStats (including file metadata list) for magnetURI.
func (m *TorrentEngineManager) GetStats(magnetURI string) *types.TorrentStats {
	key := ExtractInfoHash(magnetURI)
	if key == "" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	sw, ok := m.swarms[key]
	if !ok || sw.t == nil {
		return nil
	}
	var filesMeta []types.TorrentFileMeta
	var totalLength int64
	name := "Torrent Stream"
	if sw.ready && sw.t.Info() != nil {
		tFiles := sw.t.Files()
		filesMeta = make([]types.TorrentFileMeta, len(tFiles))
		for i, f := range tFiles {
			fName := filepath.Base(f.DisplayPath())
			filesMeta[i] = types.TorrentFileMeta{
				Index:  i,
				Name:   fName,
				Length: f.Length(),
				Path:   f.DisplayPath(),
			}
			totalLength += f.Length()
		}
		if sw.selectedIdx >= 0 && sw.selectedIdx < len(tFiles) {
			totalLength = tFiles[sw.selectedIdx].Length()
			name = filepath.Base(tFiles[sw.selectedIdx].DisplayPath())
		}
	}
	if filesMeta == nil {
		filesMeta = []types.TorrentFileMeta{}
	}
	st := sw.t.Stats()
	downloaded := st.BytesReadUsefulData.Int64()
	uploaded := st.BytesWrittenData.Int64()
	progress := 0.0
	if totalLength > 0 {
		progress = min(1.0, float64(downloaded)/float64(totalLength))
	}
	return &types.TorrentStats{
		InfoHash:      sw.infoHash,
		Name:          name,
		TotalSize:     totalLength,
		Downloaded:    downloaded,
		Uploaded:      uploaded,
		DownloadSpeed: sw.downloadSpeed,
		UploadSpeed:   0,
		Peers:         st.ActivePeers,
		Progress:      progress,
		Files:         filesMeta,
	}
}

// ServeStream serves the selected video file from a torrent swarm over HTTP with full 206 Partial Content Range support.
func (m *TorrentEngineManager) ServeStream(w http.ResponseWriter, r *http.Request, magnetURI string, fileIndex *int) {
	key := ExtractInfoHash(magnetURI)
	if key == "" {
		writeJSONError(w, http.StatusBadRequest, "Missing or invalid magnet parameter")
		return
	}

	m.mu.Lock()
	sw, err := m.startSwarmLocked(magnetURI, fileIndex)
	m.mu.Unlock()
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, err.Error())
		return
	}

	select {
	case <-sw.readyCh:
	case <-r.Context().Done():
		return
	}

	m.mu.Lock()
	if sw.errMsg != "" {
		errMsg := sw.errMsg
		m.mu.Unlock()
		writeJSONError(w, http.StatusBadGateway, errMsg)
		return
	}
	if fileIndex != nil && *fileIndex >= 0 && *fileIndex < len(sw.t.Files()) && *fileIndex != sw.askedIdx {
		m.applyFileSelectionAndPrioritiesLocked(sw, fileIndex)
	}
	tFiles := sw.t.Files()
	if sw.selectedIdx < 0 || sw.selectedIdx >= len(tFiles) {
		m.mu.Unlock()
		writeJSONError(w, http.StatusNotFound, "No streamable video file found in torrent")
		return
	}
	targetFile := tFiles[sw.selectedIdx]
	sw.lastAccessed = time.Now()
	m.fillLocked(sw) // someone is watching
	m.mu.Unlock()

	total := targetFile.Length()
	ext := strings.ToLower(filepath.Ext(targetFile.DisplayPath()))
	contentType := mimeByExt[ext]
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")

	rangeHeader := r.Header.Get("Range")
	var start int64 = 0
	var end int64 = total - 1
	status := http.StatusOK

	if rangeHeader != "" && strings.HasPrefix(rangeHeader, "bytes=") {
		spec := strings.TrimPrefix(rangeHeader, "bytes=")
		parts := strings.SplitN(spec, ",", 2)[0]
		bounds := strings.SplitN(parts, "-", 2)
		if len(bounds) == 2 {
			sStr, eStr := strings.TrimSpace(bounds[0]), strings.TrimSpace(bounds[1])
			if sStr != "" {
				if parsedS, err := strconv.ParseInt(sStr, 10, 64); err == nil {
					start = parsedS
				}
				if eStr != "" {
					if parsedE, err := strconv.ParseInt(eStr, 10, 64); err == nil {
						end = min(parsedE, total-1)
					}
				}
			} else if eStr != "" {
				if suffixLen, err := strconv.ParseInt(eStr, 10, 64); err == nil {
					start = max(int64(0), total-suffixLen)
					end = total - 1
				}
			}
		}
		if start >= total || start > end || start < 0 {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", total))
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		status = http.StatusPartialContent
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, total))
	}

	contentLength := end - start + 1
	w.Header().Set("Content-Length", strconv.FormatInt(contentLength, 10))
	w.WriteHeader(status)

	if r.Method == http.MethodHead {
		return
	}

	reader := targetFile.NewReader()
	defer func() { _ = reader.Close() }()
	reader.SetResponsive()
	reader.SetReadahead(16 * 1024 * 1024)

	if _, err := reader.Seek(start, io.SeekStart); err != nil {
		return
	}

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-r.Context().Done():
			_ = reader.Close()
		case <-done:
		}
	}()

	_, _ = io.CopyN(w, reader, contentLength)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `{"error":%q}`, msg)
}
