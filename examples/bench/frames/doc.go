// Package frames defines the Kite benchmark workloads and records frame submissions.
// The first submission emits READY. The duration is measured from that point.
// For startup, stop immediately after that first successful call. On every exit
// call recorder.Close() and check its error. Neither method exits the process.
// Except for a completed startup, Close writes -out as a single JSON array of
// Unix nanoseconds (at most the first 1<<20 frames). An empty -out disables it.
// BENCH_PROFILE optionally names the prefix for .cpu and .heap (allocs) profiles.
package frames
