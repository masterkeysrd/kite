// Package inspector captures snapshots of a running Kite application's DOM,
// layout fragments, and element styles for the DevTools inspector.
// Mini-plugins implement [Extension] and register with [Inspector.RegisterExtension]
// to contribute data to each snapshot.
package inspector
