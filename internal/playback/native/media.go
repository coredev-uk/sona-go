//go:build linux || (cgo && (darwin || windows))

package native

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/coredev-uk/sona-go/internal/applemusic"
	"github.com/coredev-uk/sona-go/internal/playback"
	"github.com/coredev-uk/sona-go/internal/playback/cdmhost"
	"github.com/coredev-uk/sona-go/internal/playback/fmp4"
	"github.com/coredev-uk/sona-go/internal/playback/hls"
	"github.com/coredev-uk/sona-go/internal/playback/soundcheck"
	"github.com/coredev-uk/sona-go/internal/playback/widevine"
)

// media is a prepared item: metadata, playlist, init segment and licence.
type media struct {
	id      string
	quality applemusic.Quality // flavor it was (or is being) prepared with
	ready   chan struct{}
	err     error

	info       applemusic.PlaybackInfo
	pl         *hls.Playlist
	key        *hls.Key
	init       []byte
	duration   time.Duration
	segMu      sync.Mutex
	segs       map[int]*segFetch // in-flight or prefetched segments
	lastUsed   time.Time
	licMu      sync.Mutex
	session    string // CDM session holding this item's key …
	sessionGen int    // … on this host generation
	slotToken  string
	// Radio streams (nil stream for songs): live keys rotate, so sessions
	// are kept per key init data (keySessions, on host generation keyGen).
	stream      *stream
	keySessions map[string]string
	keyGen      int
	sessionKeys map[string]*hls.Key // session → key, for renewals
	file        *upload             // a library upload (no playlist, key or licence)
	broadcast   *broadcastMedia     // a local broadcaster's clear live stream (broadcast.go)
	gain        float64             // Sound Check gain (linear; 0 = none known)
	// match levels a Spatial Audio rendition that stands in for the stereo
	// stream with it while Sound Check is off (linear; 0 = none known;
	// spatial.go).
	match float64
	// trim: duration is the audio between the encoder's priming and
	// padding, which the host trims (songs; streams play every sample).
	trim bool
	// clip: a song's preview, whose duration is its movie header's
	// (preview.go): the host's demuxer would report the whole song's.
	clip bool
	// video: a music video's video rendition (video.go); the fields above
	// describe its audio rendition, which plays like a song.
	video *videoTrack
	// wantMix: the mix the Spatial Audio setting and the output asked for
	// when this was prepared (MixStereo: none); spatial is set when it
	// plays the song's Spatial Audio rendition (spatial.go).
	wantMix playback.SpatialMix
	spatial *spatialMedia
	// spatialMiss is why a song prepared with a wantMix plays stereo
	// (playback.Status.SpatialMiss); "" otherwise. With mu held once the
	// media is current.
	spatialMiss string
}

func (m *media) done() bool {
	select {
	case <-m.ready:
		return true
	default:
		return false
	}
}

// outdated reports a prepared song of another bitrate or Spatial Audio
// setting than the current ones that the current item is not playing from;
// with mu held.
func (e *Engine) outdated(m *media) bool {
	return m.stream == nil && m.broadcast == nil && (m.quality != e.quality || m.wantMix != e.wantMixLocked()) && (e.cur == nil || e.cur.m != m)
}

// media returns the prepared item id, preparing it (or waiting for a
// concurrent preparation) as needed. withSeg0 also fetches segment 0.
func (e *Engine) media(ctx context.Context, id string, withSeg0 bool) (*media, error) {
	e.refreshOutputIfStale()
	for attempt := 0; ; attempt++ {
		e.mu.Lock()
		m := e.cache[id]
		if m != nil && m.done() && (m.stale() || e.outdated(m)) {
			e.dropLocked(m)
			m = nil
		}
		owner := m == nil
		if owner {
			m = &media{id: id, quality: e.quality, wantMix: e.wantMixLocked(), ready: make(chan struct{})}
			e.cache[id] = m
			e.evict()
		}
		m.lastUsed = time.Now()
		e.mu.Unlock()
		if owner {
			m.err = e.prepare(ctx, m)
			if m.err != nil {
				e.mu.Lock()
				if e.cache[id] == m {
					delete(e.cache, id)
				}
				e.mu.Unlock()
			}
			close(m.ready)
		} else {
			select {
			case <-m.ready:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		if m.err != nil {
			// A preparation abandoned by another caller's context is retried.
			if !owner && attempt == 0 && ctx.Err() == nil && (errors.Is(m.err, context.Canceled) || errors.Is(m.err, context.DeadlineExceeded)) {
				continue
			}
			return nil, m.err
		}
		if withSeg0 && m.pl != nil {
			if _, err := e.segment(ctx, m, 0); err != nil {
				return nil, err
			}
		}
		return m, nil
	}
}

// evict drops the least recently used prepared items beyond maxCached,
// never the current one; with mu held.
func (e *Engine) evict() {
	for len(e.cache) > maxCached {
		var victim *media
		for _, m := range e.cache {
			if (e.cur != nil && e.cur.id == m.id) || !m.done() {
				continue
			}
			if victim == nil || m.lastUsed.Before(victim.lastUsed) {
				victim = m
			}
		}
		if victim == nil {
			return
		}
		e.dropLocked(victim)
	}
}

// dropLocked forgets prepared item m and closes its CDM sessions; with mu
// held.
func (e *Engine) dropLocked(m *media) {
	if e.cache[m.id] == m {
		delete(e.cache, m.id)
	}
	if m.file != nil {
		m.file.cancel()
	}
	sids := map[string]int{}
	if m.session != "" {
		sids[m.session] = m.sessionGen
	}
	for _, sid := range m.keySessions {
		sids[sid] = m.keyGen
	}
	if m.video != nil && m.video.session != "" {
		sids[m.video.session] = m.video.sessionGen
	}
	for sid, gen := range sids {
		delete(e.sessions, sid)
		if h := e.h; h != nil && gen == e.hostGen {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = h.CloseSession(ctx, sid)
			}()
		}
	}
}

// prepare fetches playback info, the playlist and the init segment.
func (e *Engine) prepare(ctx context.Context, m *media) error {
	if e.api == nil {
		return errors.New("native: no Apple Music client")
	}
	if playback.IsVideo(m.id) {
		return e.prepareVideo(ctx, m)
	}
	if e.preview {
		return e.preparePreview(ctx, m)
	}
	if IsStation(m.id) {
		return e.prepareStream(ctx, m)
	}
	t0 := time.Now()
	// A catalogue song's traits are looked up while webPlayback answers; a
	// library song's catalogue ID comes with its answer.
	var assets *songAssets
	if m.wantMix != playback.MixStereo && !applemusic.IsLibrarySongID(m.id) {
		assets = e.assetsOf(m.id)
	}
	info, err := e.api.WebPlayback(ctx, m.id, m.quality)
	if err != nil {
		return err
	}
	if !info.Protected() {
		return e.prepareUpload(ctx, m, info)
	}
	tInfo := time.Now()
	if m.wantMix != playback.MixStereo {
		err := e.prepareSpatial(ctx, m, info, assets)
		var fb *spatialFallback
		if !errors.As(err, &fb) {
			if err == nil {
				e.log.Info("prepared", "id", m.id, "rendition", m.spatial.rendition, "mix", m.spatial.mix, "keys", len(m.spatial.keys), "soundCheckGain", m.gain, "webPlayback", tInfo.Sub(t0), "spatial", time.Since(tInfo))
			}
			return err
		}
		m.spatialMiss = fb.code
		if fb.quiet {
			e.log.Debug("spatial audio: playing the stereo stream", "id", m.id, "why", fb)
		} else {
			e.log.Info("spatial audio unavailable; playing the stereo stream", "id", m.id, "why", fb)
		}
	}
	body, err := e.fetch(ctx, info.PlaylistURL, hls.ByteRange{})
	if err != nil {
		return fmt.Errorf("native: playlist: %w", err)
	}
	pl, err := hls.Parse(body)
	if err != nil {
		return err
	}
	first := pl.Segments[0]
	if first.Key == nil || first.Key.Method != "ISO-23001-7" || first.Key.KID == nil {
		return fmt.Errorf("native: %s: playlist has no ISO-23001-7 key with an inline key ID: %w", m.id, applemusic.ErrNotPlayable)
	}
	if first.Map == nil {
		return fmt.Errorf("native: %s: playlist has no EXT-X-MAP", m.id)
	}
	for i, s := range pl.Segments {
		if s.Map == nil || *s.Map != *first.Map || s.Key == nil || !bytes.Equal(s.Key.KID, first.Key.KID) {
			return fmt.Errorf("native: %s: segment %d changes init segment or key, which is not supported", m.id, i)
		}
	}
	initURL, err := hls.Resolve(info.PlaylistURL, first.Map.URI)
	if err != nil {
		return err
	}
	tList := time.Now()
	init, err := e.fetch(ctx, initURL, first.Map.Range)
	if err != nil {
		return fmt.Errorf("native: init segment: %w", err)
	}
	in, err := fmp4.ParseInit(init)
	if err != nil {
		return fmt.Errorf("native: init segment: %w", err)
	}
	// The playlist counts the encoder's priming, not its end padding: the
	// track's audio is what follows the priming.
	m.info, m.pl, m.key, m.init, m.duration = info, pl, first.Key, init, pl.Duration()-in.Priming()
	m.trim = true
	if l, ok := fmp4.LoudnessOf(init); ok {
		m.gain = soundcheck.FromLoudness(l)
	}
	e.log.Info("prepared", "id", m.id, "flavor", info.Flavor, "webPlayback", tInfo.Sub(t0), "playlist", tList.Sub(tInfo), "init", time.Since(tList))
	return nil
}

// segFetch is one segment download that several callers may wait for.
type segFetch struct {
	done chan struct{}
	data []byte
	err  error
}

// segment returns segment i of m, joining a prefetch of it if one is under
// way. Segment 0 stays cached (Preload, replays); others are dropped once
// delivered.
func (e *Engine) segment(ctx context.Context, m *media, i int) ([]byte, error) {
	f := e.prefetch(m, i)
	select {
	case <-f.done:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	m.segMu.Lock()
	if i != 0 || f.err != nil {
		if m.segs[i] == f {
			delete(m.segs, i)
		}
	}
	m.segMu.Unlock()
	return f.data, f.err
}

// prefetch starts downloading segment i of m unless that is under way.
func (e *Engine) prefetch(m *media, i int) *segFetch {
	m.segMu.Lock()
	defer m.segMu.Unlock()
	if f := m.segs[i]; f != nil {
		return f
	}
	if m.segs == nil {
		m.segs = map[int]*segFetch{}
	}
	f := &segFetch{done: make(chan struct{})}
	m.segs[i] = f
	go func() {
		defer close(f.done)
		ctx, cancel := context.WithTimeout(e.bg, time.Minute)
		defer cancel()
		s := m.pl.Segments[i]
		u, err := hls.Resolve(m.info.PlaylistURL, s.URI)
		if err == nil {
			f.data, err = e.fetch(ctx, u, s.Range)
		}
		if err != nil {
			f.err = fmt.Errorf("native: segment %d: %w", i, err)
		}
	}()
	return f
}

// retryDelays are the default waits between attempts on 429, 5xx and
// network errors.
var retryDelays = []time.Duration{250 * time.Millisecond, 500 * time.Millisecond, time.Second, 2 * time.Second, 4 * time.Second}

// httpError is a non-2xx CDN response.
type httpError struct {
	url  string
	code int
}

func (e *httpError) Error() string { return fmt.Sprintf("GET %s: HTTP %d", e.url, e.code) }

func retryable(err error) bool {
	if errors.Is(err, errTooLarge) {
		return false
	}
	var he *httpError
	if errors.As(err, &he) {
		return he.code == http.StatusTooManyRequests || he.code >= 500
	}
	return !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded)
}

// retrying runs op until it succeeds, retrying transient failures after
// the delays in e.retry. onRetry sees each failure that will be retried
// and returns the delay to wait. A ctx that ends, during op or the wait,
// returns ctx.Err(); any other failure is op's last error.
func (e *Engine) retrying(ctx context.Context, op func() error, onRetry func(err error, delay time.Duration) time.Duration) error {
	for attempt := 0; ; attempt++ {
		err := op()
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if attempt >= len(e.retry) || !retryable(err) {
			return err
		}
		t := time.NewTimer(onRetry(err, e.retry[attempt]))
		select {
		case <-t.C:
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		}
	}
}

// fetch GETs a CDN resource (or byte range of it), retrying transient
// failures. A server that ignores Range is tolerated by slicing.
func (e *Engine) fetch(ctx context.Context, url string, r hls.ByteRange) (b []byte, err error) {
	err = e.retrying(ctx, func() (err error) {
		b, err = e.fetchOnce(ctx, url, r)
		return err
	}, func(err error, delay time.Duration) time.Duration {
		var he *httpError
		if errors.As(err, &he) && he.code == http.StatusTooManyRequests {
			delay = max(delay, time.Second)
		}
		e.log.Debug("retrying fetch", "url", url, "err", err, "in", delay)
		return delay
	})
	if err != nil {
		return nil, err
	}
	return b, nil
}

// maxFetchBytes bounds one fetched resource (a segment, init, key or
// playlist). Apple's largest segments are a few MiB; the playlist lengths and
// Content-Length the server declares must not pick the parent's allocation.
const maxFetchBytes = 64 << 20

// errTooLarge reports a response or declared length past its limit; it is
// not worth retrying.
var errTooLarge = errors.New("native: response too large")

func (e *Engine) fetchOnce(ctx context.Context, url string, r hls.ByteRange) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if r.Length > maxFetchBytes {
		return nil, fmt.Errorf("GET %s: byte range of %d bytes: %w", url, r.Length, errTooLarge)
	}
	if h := r.Header(); h != "" {
		req.Header.Set("Range", h)
	}
	// Apple's CDN refuses a share of requests with Go's default agent.
	req.Header.Set("User-Agent", applemusic.UserAgent)
	resp, err := e.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, &httpError{url: url, code: resp.StatusCode}
	}
	size := r.Length
	if resp.StatusCode == http.StatusOK && r.Length > 0 {
		// Range ignored: skip to the offset.
		if _, err := io.CopyN(io.Discard, resp.Body, r.Offset); err != nil {
			return nil, err
		}
	}
	var body []byte
	if size > 0 {
		body = make([]byte, size)
		if _, err := io.ReadFull(resp.Body, body); err != nil {
			return nil, fmt.Errorf("GET %s: %w", url, err)
		}
		return body, nil
	}
	if resp.ContentLength > maxFetchBytes {
		return nil, fmt.Errorf("GET %s: %d bytes: %w", url, resp.ContentLength, errTooLarge)
	}
	if resp.ContentLength > 0 {
		body = make([]byte, 0, resp.ContentLength)
	}
	buf := bytes.NewBuffer(body)
	if _, err := buf.ReadFrom(io.LimitReader(resp.Body, maxFetchBytes+1)); err != nil {
		return nil, fmt.Errorf("GET %s: %w", url, err)
	}
	if buf.Len() > maxFetchBytes {
		return nil, fmt.Errorf("GET %s: more than %d bytes: %w", url, maxFetchBytes, errTooLarge)
	}
	return buf.Bytes(), nil
}

// prefetchCert fetches the default service certificate in the background so
// the first licence does not wait for it.
func (e *Engine) prefetchCert() {
	if e.api == nil || e.preview {
		return
	}
	go func() {
		e.certMu.Lock()
		defer e.certMu.Unlock()
		if e.cert != nil {
			return
		}
		ctx, cancel := context.WithTimeout(e.bg, 30*time.Second)
		defer cancel()
		if cert, err := e.api.WidevineCert(ctx, applemusic.WidevineCertURL); err == nil {
			e.cert, e.certURL = cert, applemusic.WidevineCertURL
		}
	}()
}

// certificate installs the Widevine service certificate on host generation
// gen. The certificate is fetched once per process (per URL).
func (e *Engine) certificate(ctx context.Context, h host, gen int, url string) error {
	e.certMu.Lock()
	defer e.certMu.Unlock()
	if url == "" {
		url = applemusic.WidevineCertURL
	}
	if e.cert == nil || e.certURL != url {
		cert, err := e.api.WidevineCert(ctx, url)
		if err != nil {
			return err
		}
		e.cert, e.certURL, e.certGen = cert, url, 0
	}
	if e.certGen == gen {
		return nil
	}
	if err := h.SetServerCertificate(ctx, e.cert); err != nil {
		return err
	}
	e.certGen = gen
	return nil
}

// license makes sure host generation gen holds m's keys.
func (e *Engine) license(ctx context.Context, m *media, h host, gen int) error {
	if m.file != nil || m.broadcast != nil {
		return nil // plain file or clear stream: no licence
	}
	if m.spatial != nil {
		return e.licenseSpatial(ctx, m, h, gen)
	}
	if m.stream != nil {
		return e.streamLicense(ctx, m, m.key, h, gen)
	}
	m.licMu.Lock()
	defer m.licMu.Unlock()
	if m.session == "" || m.sessionGen != gen {
		if err := e.licenseAudio(ctx, m, h, gen); err != nil {
			return err
		}
	}
	if m.video != nil {
		return e.licenseVideo(ctx, m, h, gen)
	}
	return nil
}

// licenseAudio licenses m's (audio) key on host generation gen; with
// m.licMu held.
func (e *Engine) licenseAudio(ctx context.Context, m *media, h host, gen int) error {
	if err := e.certificate(ctx, h, gen, m.info.CertURL); err != nil {
		return err
	}
	t0 := time.Now()
	kid := m.key.KID
	if m.video != nil {
		kid = m.key.InitData // a music video's playlists carry a whole pssh box
	}
	sid, challenge, err := h.CreateSession(ctx, kid)
	if err != nil {
		return err
	}
	tChallenge := time.Now()
	lic, err := e.api.AcquireLicense(ctx, applemusic.LicenseRequest{
		URL: m.info.LicenseURL, Challenge: challenge, KeyURI: m.key.URI,
		AdamID: m.info.SongID, IsLibrary: m.info.IsLibrary,
	})
	if err == nil {
		err = h.UpdateSession(ctx, sid, lic.Data)
	}
	if err != nil {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = h.CloseSession(closeCtx, sid)
		cancel()
		return err
	}
	m.session, m.sessionGen, m.slotToken = sid, gen, lic.SlotToken
	e.log.Debug("licensed", "id", m.id, "challenge", tChallenge.Sub(t0), "licence+update", time.Since(tChallenge))
	e.mu.Lock()
	e.sessions[sid] = m
	e.mu.Unlock()
	return nil
}

// renew answers a CDM message (licence renewal) for one of our sessions.
// Apple's licences last 15 minutes and Chrome's CDM asks for a renewal at
// 13, so a session older than that renews; every round trip is logged.
func (e *Engine) renew(h host, gen int, ev cdmhost.Event) {
	e.mu.Lock()
	m := e.sessions[ev.Session]
	e.mu.Unlock()
	if m == nil {
		return // the session closed while the message waited
	}
	t0 := time.Now()
	e.log.Info("licence renewal requested", "id", m.id, "session", ev.Session, "type", widevine.MessageType(ev.Type), "bytes", len(ev.Data))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	m.licMu.Lock()
	defer m.licMu.Unlock()
	var (
		lic applemusic.License
		err error
	)
	switch {
	case m.spatial != nil:
		var ok bool
		if lic, ok, err = e.renewSpatial(ctx, m, gen, ev.Session, ev.Data); !ok {
			return
		}
	case m.stream != nil:
		if m.sessionKeys[ev.Session] == nil || m.keyGen != gen {
			return
		}
		lic, err = e.renewStream(ctx, m, ev.Session, ev.Data)
	default:
		video := m.video != nil && m.video.session == ev.Session
		switch {
		case video && m.video.sessionGen == gen:
		case !video && m.session == ev.Session && m.sessionGen == gen:
		default:
			return
		}
		keyURI, slot := m.key.URI, m.slotToken
		if video {
			keyURI, slot = m.video.key.URI, m.video.slotToken
		}
		lic, err = e.api.AcquireLicense(ctx, applemusic.LicenseRequest{
			URL: m.info.LicenseURL, Challenge: ev.Data, KeyURI: keyURI,
			AdamID: m.info.SongID, IsLibrary: m.info.IsLibrary, Renewal: true, SlotToken: slot,
		})
	}
	if err == nil {
		if lic.SlotToken != "" && m.spatial == nil {
			if m.video != nil && m.video.session == ev.Session {
				m.video.slotToken = lic.SlotToken
			} else {
				m.slotToken = lic.SlotToken
			}
		}
		err = h.UpdateSession(ctx, ev.Session, lic.Data)
	}
	if err != nil {
		e.log.Warn("licence renewal failed", "id", m.id, "err", err)
		if errors.Is(err, applemusic.ErrUnauthorized) {
			e.mu.Lock()
			e.emit(playback.EventAuth)
			e.mu.Unlock()
		}
		return
	}
	e.log.Info("licence renewed", "id", m.id, "session", ev.Session, "took", time.Since(t0))
}

// segResult is one fetched segment, or why it could not be.
type segResult struct {
	data []byte
	err  error
}

// readAhead runs get for segments from..to-1 in a goroutine and delivers
// the results in order, up to n ahead of the consumer. It stops after the
// first error or when ctx ends, and closes the channel.
func readAhead(ctx context.Context, n, from, to int, get func(i int) ([]byte, error)) <-chan segResult {
	ch := make(chan segResult, n)
	go func() {
		defer close(ch)
		for i := from; i < to; i++ {
			b, err := get(i)
			select {
			case ch <- segResult{b, err}:
			case <-ctx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()
	return ch
}

// feed streams m's segments from index from to the host for track tok,
// fetching up to readAhead segments ahead.
func (e *Engine) feed(ctx context.Context, it *item, tok uint64, h host, m *media, from int) {
	i := from
	for r := range readAhead(ctx, e.readAhead, from, len(m.pl.Segments), func(n int) ([]byte, error) { return e.segment(ctx, m, n) }) {
		err := r.err
		switch {
		case err != nil:
		case m.video != nil:
			// A video's audio init segment may carry no usable key ID
			// (the playlist's is the one), and its timestamps start at
			// an offset.
			err = h.FeedStream(ctx, tok, cdmhost.StreamFragment{Data: r.data, KID: m.key.KID, Shift: m.video.offset})
		case m.spatial != nil:
			// The binaural init segment's default key ID is zero, and
			// the key changes after the first segment: each segment is
			// decrypted with its own playlist key's.
			err = h.FeedStream(ctx, tok, cdmhost.StreamFragment{Data: r.data, KID: m.pl.Segments[i].Key.KID})
		default:
			err = h.Feed(ctx, tok, r.data)
		}
		if err != nil {
			e.feedFailed(ctx, it, err)
			return
		}
		i++
	}
	if ctx.Err() == nil {
		if err := h.EndOfTrack(ctx, tok); err != nil {
			e.feedFailed(ctx, it, err)
			return
		}
		e.fed(it, tok)
	}
}

// hostMedia describes m for Host.Load and Host.Next.
func (m *media) hostMedia(init []byte) cdmhost.Media {
	hm := cdmhost.Media{Init: init, Gain: m.gain, Match: m.match}
	if m.trim {
		hm.Duration = m.duration
	}
	return hm
}
