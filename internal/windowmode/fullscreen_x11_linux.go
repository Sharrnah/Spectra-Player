//go:build cgo && (!wayland || x11)

package windowmode

/*
#cgo LDFLAGS: -lxcb
#include <stdlib.h>
#include <string.h>
#include <xcb/xcb.h>

static xcb_atom_t find_atom(xcb_connection_t *c, const char *name) {
	xcb_intern_atom_reply_t *r = xcb_intern_atom_reply(c,
		xcb_intern_atom(c, 1, strlen(name), name), NULL);
	xcb_atom_t atom = r ? r->atom : XCB_ATOM_NONE;
	free(r);
	return atom;
}

static int request_fullscreen(xcb_window_t window, int enabled) {
	xcb_connection_t *c = xcb_connect(NULL, NULL);
	int result = -1;
	if (xcb_connection_has_error(c))
		goto end;

	xcb_get_geometry_reply_t *geom = xcb_get_geometry_reply(c, xcb_get_geometry(c, window), NULL);
	if (!geom)
		goto end;
	xcb_window_t root = geom->root;
	free(geom);

	xcb_atom_t supported = find_atom(c, "_NET_SUPPORTED");
	xcb_atom_t state = find_atom(c, "_NET_WM_STATE");
	xcb_atom_t fullscreen = find_atom(c, "_NET_WM_STATE_FULLSCREEN");
	result = 0;
	if (!supported || !state || !fullscreen)
		goto end;

	xcb_get_property_reply_t *prop = xcb_get_property_reply(c,
		xcb_get_property(c, 0, root, supported, XCB_ATOM_ATOM, 0, 4096), NULL);
	if (!prop) {
		result = -1;
		goto end;
	}
	int can_fullscreen = 0;
	if (prop->type == XCB_ATOM_ATOM && prop->format == 32) {
		xcb_atom_t *atoms = xcb_get_property_value(prop);
		for (unsigned i = 0; i < prop->value_len; ++i)
			if (atoms[i] == fullscreen) {
				can_fullscreen = 1;
				break;
			}
	}
	free(prop);
	if (!can_fullscreen)
		goto end;

	xcb_client_message_event_t event = {0};
	event.response_type = XCB_CLIENT_MESSAGE;
	event.format = 32;
	event.window = window;
	event.type = state;
	event.data.data32[0] = enabled ? 1 : 0; // EWMH ADD / REMOVE
	event.data.data32[1] = fullscreen;
	event.data.data32[3] = 1; // Normal application
	xcb_generic_error_t *error = xcb_request_check(c, xcb_send_event_checked(c, 0, root,
		XCB_EVENT_MASK_SUBSTRUCTURE_NOTIFY | XCB_EVENT_MASK_SUBSTRUCTURE_REDIRECT, (const char *)&event));
	result = (!error && !xcb_connection_has_error(c)) ? 1 : -1;
	free(error);
end:
	xcb_disconnect(c);
	return result;
}
*/
import "C"

import "errors"

// RequestX11Fullscreen asks the window manager to cover the monitor and
// restore the window on exit. It leaves the GLFW window and RandR mode alone.
// A window manager without EWMH fullscreen support permits the Fyne fallback.
func RequestX11Fullscreen(window uintptr, enabled bool) (bool, error) {
	on := C.int(0)
	if enabled {
		on = 1
	}
	switch C.request_fullscreen(C.xcb_window_t(window), on) {
	case 1:
		return true, nil
	case 0:
		return false, nil
	default:
		return false, errors.New("could not send fullscreen request to the X11 window manager")
	}
}
