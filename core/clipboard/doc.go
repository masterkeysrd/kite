// Package clipboard implements the W3C asynchronous Clipboard API in two
// layers.
//
// The public layer matches the Clipboard API IDL: [Clipboard] reads and
// writes [Item] values, [NewItem] builds an item from [ItemData]
// representations ([NewItemWithOptions] adds [ItemOptions]), [Item.HasType]
// tests a type, [CustomType] and [ParseCustomType] map "web " custom types,
// [Supports] answers ClipboardItem.supports, and
// [HostClipboard] is the per-host implementation. It owns every W3C rule:
// validation, lazy reads that load no payload before [Item.GetType],
// change-count protection against stale items, and settling promises on the
// host loop.
//
// The machinery layer is [Provider], the raw system clipboard that the
// operating system, a terminal link or [Memory] supply. A provider knows
// nothing of promises, events or permissions; [NewHost] wraps one for a
// host.
//
// [Memory] is an isolated provider for tests. Its zero value keeps all
// formats; use [NewMemory] with [SingleFormat] to simulate a provider that
// keeps just one. It logs calls, injects failures and advances its change
// count on every write, clear and seed.
package clipboard
