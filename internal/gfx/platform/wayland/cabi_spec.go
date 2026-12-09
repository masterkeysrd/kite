//go:build ignore

package wayland

import "unsafe"

//gencabi:lib libwayland-client.so.0 libwayland-client.so
//gencabi:flags RTLD_LAZY|RTLD_LOCAL
//gencabi:struct wlClientLib
type wlClientABI interface {
	//gencabi:sym wl_display_connect
	displayConnect(name *byte) uintptr
	//gencabi:sym wl_display_disconnect
	displayDisconnect(display uintptr)
	//gencabi:sym wl_display_get_fd
	displayGetFD(display uintptr) int32
	//gencabi:sym wl_display_roundtrip
	displayRoundtrip(display uintptr) int32
	//gencabi:sym wl_display_dispatch_pending
	displayDispatchPending(display uintptr) int32
	//gencabi:sym wl_display_prepare_read
	displayPrepareRead(display uintptr) int32
	//gencabi:sym wl_display_read_events
	displayReadEvents(display uintptr) int32
	//gencabi:sym wl_display_cancel_read
	displayCancelRead(display uintptr)
	//gencabi:sym wl_display_flush
	displayFlush(display uintptr) int32
	//gencabi:sym wl_display_get_error
	displayGetError(display uintptr) int32
	//gencabi:sym wl_display_get_protocol_error
	//gencabi:optional
	displayGetProtocolError(display uintptr, iface ***byte, id *uint32) uint32

	//gencabi:sym wl_proxy_marshal_array_flags
	//gencabi:optional
	proxyMarshalArrayFlags(proxy uintptr, opcode uint32, iface *wlInterface, version, flags uint32, args *wlArg) uintptr
	//gencabi:sym wl_proxy_marshal_array
	//gencabi:optional
	proxyMarshalArray(proxy uintptr, opcode uint32, args *wlArg)
	//gencabi:sym wl_proxy_marshal_array_constructor
	//gencabi:optional
	proxyMarshalArrayCtor(proxy uintptr, opcode uint32, args *wlArg, iface *wlInterface) uintptr
	//gencabi:sym wl_proxy_get_version
	proxyGetVersion(proxy uintptr) uint32
	//gencabi:sym wl_proxy_add_listener
	proxyAddListener(proxy uintptr, impl unsafe.Pointer, data uintptr) int32
	//gencabi:sym wl_proxy_destroy
	proxyDestroy(proxy uintptr)
}

//gencabi:lib libwayland-cursor.so.0 libwayland-cursor.so
//gencabi:flags RTLD_LAZY|RTLD_LOCAL
//gencabi:struct wlCursorLib
type wlCursorABI interface {
	//gencabi:sym wl_cursor_theme_load
	//gencabi:optional
	cursorThemeLoad(name *byte, size int32, shm uintptr) uintptr
	//gencabi:sym wl_cursor_theme_destroy
	//gencabi:optional
	cursorThemeDestroy(theme uintptr)
	//gencabi:sym wl_cursor_theme_get_cursor
	//gencabi:optional
	cursorThemeGetCursor(theme uintptr, name *byte) *wlCursor
	//gencabi:sym wl_cursor_image_get_buffer
	//gencabi:optional
	cursorImageGetBuffer(image uintptr) uintptr
}

//gencabi:lib libdecor-0.so.0 libdecor-0.so
//gencabi:flags RTLD_LAZY|RTLD_LOCAL
//gencabi:struct libdecorLib
type libdecorABI interface {
	//gencabi:sym libdecor_new
	new(display uintptr, iface *libdecorInterface) uintptr
	//gencabi:sym libdecor_unref
	unref(context uintptr)
	//gencabi:sym libdecor_get_fd
	getFD(context uintptr) int32
	//gencabi:sym libdecor_decorate
	decorate(context, surface uintptr, iface *libdecorFrameInterface, userData uintptr) uintptr
	//gencabi:sym libdecor_frame_unref
	frameUnref(frame uintptr)
	//gencabi:sym libdecor_frame_set_title
	frameSetTitle(frame uintptr, title *byte)
	//gencabi:sym libdecor_frame_set_app_id
	frameSetAppID(frame uintptr, appID *byte)
	//gencabi:sym libdecor_frame_set_min_content_size
	frameSetMinContentSize(frame uintptr, width, height int32)
	//gencabi:sym libdecor_frame_set_max_content_size
	frameSetMaxContentSize(frame uintptr, width, height int32)
	//gencabi:sym libdecor_frame_set_visibility
	//gencabi:optional
	frameSetVisibility(frame uintptr, visible bool)
	//gencabi:sym libdecor_frame_unset_capabilities
	frameUnsetCapabilities(frame uintptr, capabilities uint32)
	//gencabi:sym libdecor_frame_map
	frameMap(frame uintptr)
	//gencabi:sym libdecor_frame_commit
	frameCommit(frame, state, configuration uintptr)
	//gencabi:sym libdecor_configuration_get_content_size
	configurationGetContentSize(configuration, frame uintptr, width, height *int32) bool
	//gencabi:sym libdecor_state_new
	stateNew(width, height int32) uintptr
	//gencabi:sym libdecor_state_free
	stateFree(state uintptr)
	//gencabi:sym libdecor_dispatch
	dispatch(context uintptr, timeout int32) int32

	//gencabi:sym libdecor_frame_get_xdg_surface
	//gencabi:optional
	frameGetXdgSurface(frame uintptr) uintptr
	//gencabi:sym libdecor_frame_translate_coordinate
	//gencabi:optional
	frameTranslateCoordinate(frame uintptr, sx, sy int32, fx, fy *int32)
	//gencabi:sym libdecor_frame_popup_grab
	//gencabi:optional
	framePopupGrab(frame uintptr, seatName *byte)
	//gencabi:sym libdecor_frame_popup_ungrab
	//gencabi:optional
	framePopupUngrab(frame uintptr, seatName *byte)
	//gencabi:sym libdecor_frame_move
	//gencabi:optional
	frameMove(frame, seat uintptr, serial uint32)
	//gencabi:sym libdecor_frame_resize
	//gencabi:optional
	frameResize(frame, seat uintptr, serial, edge uint32)
	//gencabi:sym libdecor_frame_set_minimized
	//gencabi:optional
	frameSetMinimized(frame uintptr)
	//gencabi:sym libdecor_frame_set_maximized
	//gencabi:optional
	frameSetMaximized(frame uintptr)
	//gencabi:sym libdecor_frame_unset_maximized
	//gencabi:optional
	frameUnsetMaximized(frame uintptr)
	//gencabi:sym libdecor_frame_show_window_menu
	//gencabi:optional
	frameShowWindowMenu(frame, seat uintptr, serial uint32, x, y int32)
	//gencabi:sym libdecor_frame_get_xdg_toplevel
	//gencabi:optional
	frameGetXdgToplevel(frame uintptr) uintptr
	//gencabi:sym libdecor_configuration_get_window_state
	//gencabi:optional
	configurationGetWindowState(configuration uintptr, state *uint32) bool
}
