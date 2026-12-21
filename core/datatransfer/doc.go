// Package datatransfer models the WHATWG HTML drag data store that backs
// ClipboardEvent.clipboardData and, later, DragEvent.dataTransfer.
//
// A [DataTransfer] is the public, W3C-shaped object handed to event
// listeners. It exposes an [ItemList] of [Item] values, each of which is a
// string with a MIME-like type or a [blob.File]. Listeners can only do what
// the current [StoreMode] allows.
//
// The store has four modes:
//
//   - [ModeReadWrite]: items can be read, added, replaced and removed. Used
//     while copy and cut events dispatch and for [New].
//   - [ModeReadOnly]: items and payloads can be read but not changed. Used
//     while a paste event dispatches.
//   - [ModeProtected]: only the types are visible. A read-only store enters
//     this mode when the OS clipboard changed during dispatch.
//   - [ModeDisabled]: the zero mode. Every read is empty and every write is
//     a no-op. Used after dispatch finishes.
//
// [DataTransfer.Types] lists the string formats in insertion order, followed
// by "Files" when the store holds files. [DataTransfer.GetData] and
// [DataTransfer.SetData] read and write strings by type, and
// [DataTransfer.Files] lists the files. A copy or cut listener fills the
// store with several formats, such as "text/plain" and "text/html"; a paste
// listener reads them.
//
// The engine controls the store through a [Store] handle returned only by
// [NewStore]. The handle changes the mode, installs the clipboard sequence
// guard, reads the clear-tracking state and snapshots the items. Listeners
// that hold a [DataTransfer] can never reach it, so they cannot raise their
// own privileges.
//
// [DataTransfer.SetDragImage] picks the element painted as the drag preview
// during an in-app drag. It works only in [ModeReadWrite]; the engine reads
// the choice back with [Store.DragImage] after locking the store.
//
// The package imports only the standard library, core/dom, core/geom and
// core/blob.
package datatransfer
