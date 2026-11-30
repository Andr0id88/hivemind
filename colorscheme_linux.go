//go:build !server

package main

/*
#cgo pkg-config: gtk4
#include <gtk/gtk.h>

// hm_color_scheme sets GTK's own colour scheme for this app: 1 dark,
// 2 light, 0 back to what the desktop says. GTK 4.20 takes the desktop
// portal's scheme over settings.ini, so the app sets it itself.
static void hm_color_scheme(int scheme) {
	GtkSettings *s = gtk_settings_get_default();
	if (!s) return;
#if GTK_CHECK_VERSION(4, 20, 0)
	if (scheme == 0) gtk_settings_reset_property(s, "gtk-interface-color-scheme");
	else g_object_set(s, "gtk-interface-color-scheme",
		scheme == 1 ? GTK_INTERFACE_COLOR_SCHEME_DARK : GTK_INTERFACE_COLOR_SCHEME_LIGHT, NULL);
#endif
	if (scheme == 0) gtk_settings_reset_property(s, "gtk-application-prefer-dark-theme");
	else g_object_set(s, "gtk-application-prefer-dark-theme", scheme == 1, NULL);
}
*/
import "C"

// setColorScheme is GTK's colour scheme for a theme's: "dark", "light", or
// "" to follow the desktop. It runs on GTK's thread.
func setColorScheme(scheme string) {
	n := C.int(0)
	switch scheme {
	case "dark":
		n = 1
	case "light":
		n = 2
	}
	C.hm_color_scheme(n)
}
