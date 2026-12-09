//go:build linux

package main

import (
	"log/slog"

	"github.com/ebitengine/purego"
)

// setApplicationID gives GLib the program and application names GTK reports
// as the Wayland app_id, the X11 WM_CLASS (GTK 4 derives the class from the
// program name, its first letter in upper case) and the application's name on
// the accessibility bus: the desktop file is dev.coredev.Sona.desktop, which
// the shell matches the window to by them, and Orca keys its per-application
// scripts on the accessibility name. Call it before mygo.App.Run: MyGo names
// the program after the executable (sona; sona-e2e in the end-to-end build)
// only when the app has not named it, and GTK takes the name as it starts.
// It loads GLib by the soname MyGo loads, so one copy serves the process.
func setApplicationID(log *slog.Logger) {
	glib, err := purego.Dlopen("libglib-2.0.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		log.Warn("application id", "err", err)
		return
	}
	var setPrgname, setApplicationName func(string)
	purego.RegisterLibFunc(&setPrgname, glib, "g_set_prgname")
	purego.RegisterLibFunc(&setApplicationName, glib, "g_set_application_name")
	setPrgname(AppID)
	setApplicationName("Sona")
}
