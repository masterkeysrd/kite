// Package clipboard defines the W3C asynchronous Clipboard API contract and
// the raw provider behind it.
//
// The public layer matches the Clipboard API IDL. [Clipboard] is a
// dom.EventTarget with [Clipboard.Read], [Clipboard.ReadWith],
// [Clipboard.ReadText], a variadic [Clipboard.Write] and
// [Clipboard.WriteText]. [Item] is an interface: authors build one with
// [NewItem] from [ItemData] representations ([NewItemWithOptions] adds
// [ItemOptions]), and the engine hands out lazy ones from [Clipboard.Read]
// that load no payload before [Item.GetType]. [Item.Types] lists the types,
// [Item.HasType] tests one, and [Supports] answers ClipboardItem.supports:
// text/plain, text/html and image/png are mandatory, text/uri-list and
// image/svg+xml optional.
//
// Any other MIME type travels as a "web " custom format. [CustomType] adds
// the [CustomPrefix] to a MIME type, and [ParseCustomType] removes it.
//
// The engine sanitizes text/html on every read and write. A read keeps
// markup raw only when [ReadOptions.Unsanitized] names "text/html"; any other
// entry rejects the read with dom.NotAllowedError.
//
// A host fires clipboardchange on its [Clipboard] when the system clipboard
// changes while the host has system focus. The event is an
// event.ClipboardChangeEvent that carries the mandatory Types of the new
// content and a 128-bit ChangeID. The host decides which calls it allows. By
// default it trusts the application and grants every call. A strict host
// follows the W3C permission model: every call needs system focus, a read or
// write needs transient user activation, clipboardchange needs sticky
// activation, and a refused call rejects with dom.NotAllowedError. Apps pick
// the policy with gfx.AppConfig.StrictClipboard or term.WithStrictClipboard.
//
// The machinery layer is [Provider], the raw system clipboard that the
// operating system, a terminal link or [Memory] supply. A provider knows
// nothing of promises, events or permissions. The engine wraps one in the
// per-host [Clipboard] implementation, which owns validation, change-count
// protection against stale items and settling promises on the host loop.
// That implementation lives in the engine, so this package imports only the
// standard library, core/blob, core/dom and core/promise.
//
// [Memory] is an isolated provider for tests. Its zero value keeps all
// formats; use [NewMemory] with [SingleFormat] to simulate a provider that
// keeps just one. [Memory.Seed] and [Memory.SeedText] simulate another
// program copying, [Memory.RawItems] reads the stored items back,
// [Memory.Calls] logs provider calls and [Memory.Fail] injects failures. The
// change count advances on every write, clear and seed.
package clipboard
