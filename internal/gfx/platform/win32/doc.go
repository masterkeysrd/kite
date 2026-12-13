// Package win32 implements native Windows Win32 windows with Per-Monitor DPI v2
// and IMM32 IME input, translating Win32 messages into Kite events.
//
// # Threads
//
// A worker receives DXGI latency signals after presentation. Without a
// usable wait handle a one-shot timer uses the display refresh rate.
// Window.Present runs on the renderer and reports the result there.
// Native window operations run on the thread that created the HWND.
// BeginFrame and EndFrame belong to the window's host goroutine. Each window
// posts its events to the backend.Inbox it was created with, straight from
// its window procedure. That includes the messages Windows dispatches inside
// its modal loops (moving, sizing, menu tracking), where PollEvents does not
// return, so hosts keep running while the main thread is inside the loop; no
// timer is needed to keep them alive. Post never blocks and does not wake
// PollEvents.
//
// The swap chain of a window is created for its HWND and presented by the GPU
// goroutine, not by this thread.
package win32
