package miniplayer

import (
	"time"

	"github.com/coredev-uk/sona-go/internal/services"
	"github.com/coredev-uk/sona-go/internal/ui/i18n"
)

// noticeFor is how long a failed command's message replaces the third line.
const noticeFor = 4 * time.Second

// failed is the transport's failure hook (any thread): the notice is said
// from the main thread.
func (m *mini) failed(what string, err error) {
	m.env.Post(func() { m.fail(what, services.CodeOf(err)) })
}

// fail says a command failed, on the third line for noticeFor (a repeated
// failure starts it again) and announced once. Signing in again is the one
// thing the user can do about two of the codes, and says it in the app's own
// words.
func (m *mini) fail(what string, code services.ErrorCode) {
	c := m.win
	why := i18n.ErrorText(code)
	if code == services.CodeNotSignedIn || code == services.CodeMUTRejected {
		why = i18n.T("sign in to Apple Music in Sona")
	}
	text := what + ": " + why
	m.noticeID++
	id := m.noticeID
	m.notice.Set(text)
	c.Announce(text)
	if m.cancelNotice != nil {
		m.cancelNotice()
	}
	m.cancelNotice = c.After(noticeFor, func() {
		if m.noticeID == id {
			m.notice.Set("")
		}
	})
}

// expand brings the main window back (and closes the mini player). The
// window calls run off the main thread: the service waits for the main one.
func (m *mini) expand() {
	go m.desk.ShowMainWindow()
}

// close is the window's own close button: Sona keeps playing in the
// background or quits, as closing the main window does.
func (m *mini) close() {
	go m.desk.CloseMiniPlayer()
}
