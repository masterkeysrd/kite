// Package clipboard is the engine plumbing behind the public clipboard
// contract in core/clipboard.
//
// [Host] is the per-host implementation of the W3C asynchronous Clipboard
// API. It owns every W3C rule: validation, lazy reads that load no payload
// before Item.GetType, change-count protection against stale items, and
// settling promises on the host loop. [NewHost] wraps one system clipboard
// provider for one host.
//
// [Hub] joins the hosts of one application so that a write through any host
// reaches all of them, and so that they derive the same clipboardchange
// identifier from a shared [Partition] ([ChangeIDFor]). [MandatoryTypes]
// picks the formats a clipboardchange event reports.
//
// Host sanitizes text/html on the way in and out: [Host.Write] cleans it
// before it reaches the provider and Item.GetType cleans it unless the read
// asked for it unsanitized. [Policy] and [Activation] add the W3C permission
// model: a strict host needs system focus and user activation for reads and
// writes, and sticky activation for clipboardchange. The zero Policy trusts the
// application like a native app.
//
// The package lives under internal/ because only the port runtimes create
// hosts; applications use core/clipboard.Clipboard.
package clipboard
