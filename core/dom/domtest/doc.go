// Package domtest queries the public logical DOM, checks node state and
// observes events. Use Within for a subtree or a port environment's embedded
// Queries for its document and overlays. Expect stops on a missing node;
// mismatches report errors without interrupting the assertion chain.
package domtest
