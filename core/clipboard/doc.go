// Package clipboard defines asynchronous access to one [Item] at a time.
// Include text/plain alongside richer formats for text-only providers.
// [Clipboard.Write] replaces the entire item and reports the formats kept.
//
// [Memory] provides an isolated clipboard for tests. Its zero value keeps all
// formats. Use [NewMemory] with [SingleFormat] to simulate a provider that
// keeps just one. Promise callbacks use the loop in the caller's context.
package clipboard
