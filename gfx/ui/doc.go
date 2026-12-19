// Package ui binds Kitex to GFX windows and panels. Pass the document body
// to [CreateRoot] for a tree that survives close and unmounts on destruction.
// For a root on an application-owned element, call Unmount before removal.
//
// Tags such as [Box] and [Button] take typed props and child nodes. Use
// [UseWindow] for local controls and [UseWindowState] for reactive state.
// Pass a tray handle through props or context to [UseTray] and [UseTrayMenu].
// [KitexMenu] and [KitexTitleBar] adapt component renderers to the imperative
// interfaces in [github.com/masterkeysrd/kite/gfx/chrome].
package ui
