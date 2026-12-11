// Package dbusmenu implements a pure-Go com.canonical.dbusmenu server,
// monochrome template icon tinting, and KDE AppMenu window menu-bar export
// (org_kde_kwin_appmenu on Wayland and _KDE_NET_WM_APPMENU_* /
// com.canonical.AppMenu.Registrar on X11). A [RegistrarWatcher] follows the
// Global Menu registrar appearing and disappearing while windows are open.
package dbusmenu
