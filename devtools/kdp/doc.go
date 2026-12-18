// Package kdp connects to a Kite DevTools Protocol target over loopback.
// Discover targets with List and pass a target URL to Dial. Close the client
// after use. Calls are safe to issue concurrently; drain Events when enabled.
package kdp
