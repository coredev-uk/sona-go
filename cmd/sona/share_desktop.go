//go:build darwin || windows

package main

import "github.com/egoist/mygo"

// shareLink shows the system's share sheet for a link over the focused
// window (services.Platform's Share): NSSharingServicePicker on macOS, in the
// middle of the window, and the share window on Windows, which shows title.
func shareLink(title, url string) error {
	return mygo.Share(mygo.ShareOptions{Title: title, URL: url})
}
