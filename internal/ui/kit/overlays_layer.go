package kit

// OverlayLayer is what the shell mounts once for the kit's global overlays:
// the confirm dialog Confirm asks through and the Toaster the toast helpers
// show in. Everything else (menus, popovers, dialogs of a page) is built
// where it is used.
func OverlayLayer() {
	ConfirmHost()
	Toaster()
}
