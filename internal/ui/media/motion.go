package media

import (
	"context"
	"errors"
	"fmt"
)

// ErrNoDecoder is returned where nothing plays motion artwork: the platform
// has no decoder (not Supported), GStreamer lacks the plugins for H.264 and
// HEVC (Linux), or the system has no video framework (a Windows N edition
// without the Media Feature Pack).
var ErrNoDecoder = fmt.Errorf("media: no motion artwork decoder: %w", errors.ErrUnsupported)

// ErrDecode wraps what OpenMotion fails with after it has the file: the
// player did not open (a plugin is missing, the file is not a video). A
// failure before that, the file's download, is not one. A video that opens
// and then fails to decode is the player's Err.
var ErrDecode = errors.New("media: motion artwork did not decode")

// OpenMotion makes a looping player of the motion artwork urlPath names (a
// DTO's "/motion/<key>/<n>.mp4"), the rendition for px device pixels.
// It fetches the file from the motion cache (downloading it when it is not
// there) and opens a player on it, so it blocks: call it off the main thread.
//
// On Linux the player is a Clip: GStreamer decodes in this process, its first
// frame is decoded when it returns, and the cover paints it (Clip.Paint),
// without a build of the view for each frame. On macOS and Windows the
// system's own video framework plays the file (ui/video, muted, a
// *ui.VideoPlayer): the player returns at once, loads in the background, and
// is not Ready, with no Size, until its first picture came, which only a
// ui.Video that shows it builds, as it builds for each frame after it (MyGo's
// engine players hand their pictures to a build only). Its Err says what
// stopped it. The player belongs to the main thread from then on (Close
// releases the decoder).
func OpenMotion(ctx context.Context, files MotionFiles, urlPath string, px int) (Motion, error) {
	path, err := FetchMotion(ctx, files, urlPath, px)
	if err != nil {
		return nil, err
	}
	return openPlayer(path)
}

// FetchMotion is the first half of OpenMotion: the local file of the rendition
// (downloaded when it is not there), which blocks: call it off the main thread.
// ErrNoDecoder where nothing plays motion artwork.
func FetchMotion(ctx context.Context, files MotionFiles, urlPath string, px int) (path string, err error) {
	codec := Codec()
	if codec == "" {
		return "", ErrNoDecoder
	}
	return files.Local(ctx, urlPath, px, codec)
}

// OpenMotionFile is the second half of OpenMotion: the player of a file
// FetchMotion returned. Where MainThreadOpen is true the player is a
// *ui.VideoPlayer, whose signals belong to the main thread: call it there (it
// returns at once). Otherwise it decodes the first frame, which blocks: call it
// off the main thread.
func OpenMotionFile(path string) (Motion, error) { return openPlayer(path) }
