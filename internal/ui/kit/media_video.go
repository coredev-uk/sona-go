package kit

import (
	"image"
	"sync/atomic"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/coredev-uk/sona-go/internal/ui/media"
	"github.com/coredev-uk/sona-go/internal/ui/store"
)

// drawnFor is how long after the last time VideoSurface painted the video
// still counts as drawn: pictures are shown only while it is.
const drawnFor = 500 * time.Millisecond

// videoRate is the most frames a second VideoSurface asks the window to paint
// to show pictures: a display's refresh shows them evenly at 60 or at a
// whole division of it (Painter.AnimationFrameRate).
const videoRate = 60

// VideoFeed keeps the picture on show of the playing music video as a bitmap
// for VideoSurface: the latest picture only, in memory only. The CDM host
// child decodes and times the pictures (internal/playback/video.Surface holds
// the one on show); a goroutine takes each and hands it to the main thread,
// which updates one bitmap in place (Bitmap.UpdateYUV: the I420 planes as the
// child sent them, 1.5 bytes a pixel, converted by the GPU as it samples
// them), so the GPU keeps its texture and uploads the new planes. No CPU
// converts the picture: only the chroma planes are interleaved, on the main
// thread, as the GPU takes them. VideoSurface takes each picture as it paints
// (Feed.Poll), so a picture is a frame that paints the video and does not
// build the view; the poster, which builds the view, delivers only the first
// picture and those after a pause. While the video is not being drawn (the
// view is closed, the window hidden or covered) pictures are not handed over
// at all.
type VideoFeed struct {
	feed *media.Feed
	post store.Poster

	// The main thread only.
	bmp     *ui.Bitmap
	picture bool // bmp shows a picture (false before the first and after a clear)
	seq     uint64
	w, h    int    // the picture's size
	shown   uint64 // how many pictures were shown since Start

	drawn atomic.Int64 // when VideoSurface last painted (unix ns)
	// waking is set while a picture skipped for want of a paint waits for the
	// box to be woken (active), until it has painted.
	waking atomic.Bool

	// ver changes when a picture is the first, of another size or gone: what
	// lays the video out by PictureSize follows it.
	ver store.Version
}

// wake tells what follows the feed that the picture came, changed size or
// went, from wherever a signal may not be written (a Draw, a cleanup).
func (v *VideoFeed) wake() { v.post(v.ver.Bump) }

// NewVideoFeed returns a feed of src (*video.Surface) that publishes through
// post (the app's Poster). It takes nothing until Start.
func NewVideoFeed(src media.FrameSource, post store.Poster) *VideoFeed {
	if post == nil {
		post = func(fn func()) { fn() }
	}
	v := &VideoFeed{post: post}
	v.feed = media.NewFeed(src, post, v.show, v.clear, v.active)
	return v
}

// Start begins taking pictures; call it when a video starts playing or the
// view opens. It does nothing when it already has.
func (v *VideoFeed) Start() { v.feed.Start() }

// Stop ends the goroutine, when the view closes or the app quits, and
// forgets the picture.
func (v *VideoFeed) Stop() {
	v.feed.Stop()
	v.clear()
}

// Restart forgets the picture and takes only the pictures shown from now on:
// the one on show now belongs to the item before when the item just changed.
// Main thread.
func (v *VideoFeed) Restart() {
	v.clear()
	v.feed.Restart()
}

// HasPicture reports whether a picture is on show (false before the first
// and after the video ended). Main thread.
// Followed.
func (v *VideoFeed) HasPicture() bool {
	v.ver.Track()
	return v.picture
}

// PictureSize is the size in pixels of the picture on show, 0×0 when there
// is none. Main thread. Followed: it changes with the first picture, one of
// another size and the end of the video, not with each picture.
func (v *VideoFeed) PictureSize() (w, h int) {
	v.ver.Track()
	if !v.picture {
		return 0, 0
	}
	return v.w, v.h
}

// Pictures counts the pictures shown since the feed was made: a playing video
// whose count stops moving has stalled. Main thread.
func (v *VideoFeed) Pictures() uint64 { return v.shown }

// drawnLately reports whether VideoSurface painted the video within drawnFor.
func (v *VideoFeed) drawnLately() bool {
	return time.Since(time.Unix(0, v.drawn.Load())) < drawnFor
}

// active is the feed's: pictures are handed over only while the video is drawn.
// A picture skipped for want of a paint is shown when the box paints again
// (Feed.Refresh), and a retained box paints only when it is told to: so the
// feed has it woken, once until it has painted, instead of leaving the picture
// waiting for a paint that nothing asks for (a video that starts more than
// drawnFor after its view was built).
func (v *VideoFeed) active() bool {
	if v.drawnLately() {
		return true
	}
	if v.waking.CompareAndSwap(false, true) {
		v.wake()
	}
	return false
}

// show is the main thread's, as a posted function: the next picture goes into
// the bitmap, and what follows the feed is woken if it is the first or of
// another size.
func (v *VideoFeed) show(p media.Picture) {
	if v.take(p) {
		v.ver.Bump()
	}
}

// take puts the picture into the bitmap, and reports whether it is the first or
// of another size than the one on show.
func (v *VideoFeed) take(p media.Picture) (resized bool) {
	img := p.YUV()
	if img == nil {
		return false // the feed hands over whole pictures only
	}
	resized = !v.picture || p.Width != v.w || p.Height != v.h
	if v.bmp == nil {
		// UpdateYUV gives the bitmap its picture and its size.
		v.bmp = ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1, 1)))
	}
	v.bmp.UpdateYUV(img)
	v.picture, v.seq = true, p.Seq
	v.w, v.h = p.Width, p.Height
	v.shown++
	return resized
}

// polled shows a picture that painting took, which no build follows: the view
// is built for one that is the first or of another size (PictureSize is what
// it lays the video out by).
func (v *VideoFeed) polled(p media.Picture) {
	if v.take(p) {
		v.wake()
	}
}

// clear is the main thread's: the video ended, the picture comes down.
func (v *VideoFeed) clear() {
	had := v.picture
	v.picture, v.bmp, v.w, v.h = false, nil, 0, 0
	if had {
		v.wake()
	}
}

// VideoOpts are the options of VideoSurface.
type VideoOpts struct {
	// A11yLabel names the video for assistive technology ("Music video").
	A11yLabel string
}

// VideoSurface shows the playing music video's picture, as large as fits the
// box it is built in with its own shape (letterboxed, never cropped or
// stretched). Nothing shows until the first picture arrives. Painting it marks
// the video as drawn, which is what lets the feed show pictures at all, and
// takes the picture waiting (Feed.Poll): while pictures keep coming it asks
// to be painted again at up to 60 a second, so each picture is a frame that
// paints the video and builds nothing. The first picture, one after a pause,
// and one of another size wake what follows the feed (PictureSize, which lays
// the video out), and the view updates for them. The box fills its parent: size the parent.
func VideoSurface(v *VideoFeed, o VideoOpts) ui.Element {
	box := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill))
	if o.A11yLabel != "" {
		box.Label(o.A11yLabel)
	}
	ui.Effect(func() {
		v.ver.Track()
		box.Repaint()
	})
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		// Painting: the video is on screen. Pictures skipped while it
		// was not are shown now.
		resumed := !v.drawnLately()
		v.drawn.Store(time.Now().UnixNano())
		if resumed {
			v.waking.Store(false)
			v.feed.Refresh()
		}
		pic, ok, again := v.feed.Poll()
		if ok {
			v.polled(pic)
		}
		if v.picture && v.bmp != nil {
			p.Image(v.bmp, r, ui.Contain)
		}
		if again {
			p.AnimationFrameRate(videoRate)
		}
	})
	return box
}
