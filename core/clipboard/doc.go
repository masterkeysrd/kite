// Package clipboard defines the W3C asynchronous Clipboard API contract and
// the raw provider behind it.
//
// The public layer matches the Clipboard API IDL: [Clipboard] reads and
// writes [Item] values, [NewItem] builds an item from [ItemData]
// representations ([NewItemWithOptions] adds [ItemOptions]), [Item.HasType]
// tests a type, [CustomType] and [ParseCustomType] map "web " custom types,
// and [Supports] answers ClipboardItem.supports. [Item] is an interface:
// authors build one with [NewItem], and the engine hands out lazy ones from
// [Clipboard.Read] that load no payload before [Item.GetType].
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
// keeps just one. It logs calls, injects failures and advances its change
// count on every write, clear and seed.
package clipboard
