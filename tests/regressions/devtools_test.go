// Regression tests for DevTools — covers PROD-005 hotkey capture and server opt-out.
package regressions

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestDevToolsXRayWithoutServer(t *testing.T) {
	tests := []struct {
		name     string
		disabled bool
	}{
		{name: "default", disabled: false},
		{name: "disabled", disabled: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
			defer env.Close()

			box := element.Box()
			env.Mount(box)
			env.Flush()

			eng := env.Engine
			insp, err := devtools.Install(eng, devtools.Options{
				DisableServer: true,
				DisableXRay:   tc.disabled,
			})
			if err != nil {
				t.Fatalf("Install returned unexpected error: %v", err)
			}
			if insp == nil {
				t.Fatal("Install returned nil Inspector")
			}
			if addr := insp.ServerAddr(); addr != "" {
				t.Fatalf("expected empty server address, got %q", addr)
			}
			if devtools.DefaultXRayHotkey != "ctrl+d" {
				t.Fatalf("unexpected DefaultXRayHotkey: %q", devtools.DefaultXRayHotkey)
			}

			targetEvents := 0
			renderedFrames := 0

			box.AddEventListener(event.EventKeyDown, func(event.Event) {
				targetEvents++
			})
			eng.OnFrameRendered(func() {
				renderedFrames++
			})

			for press := 1; press <= 2; press++ {
				keyEvent := event.NewKeyEvent(event.EventKeyDown, key.Key{
					Code: 'd',
					Mod:  key.ModCtrl,
				})
				box.DispatchEvent(keyEvent)

				wantXRay := !tc.disabled && press == 1
				if got := eng.DebugXRay(); got != wantXRay {
					t.Fatalf("press %d: DebugXRay() = %t, want %t", press, got, wantXRay)
				}

				eng.Frame()

				if tc.disabled {
					if targetEvents != press {
						t.Fatalf("press %d: targetEvents = %d, want %d", press, targetEvents, press)
					}
					continue
				}

				if targetEvents != 0 {
					t.Fatalf("press %d: expected hotkey propagation to stop, got %d target events", press, targetEvents)
				}
				if renderedFrames != press {
					t.Fatalf("press %d: renderedFrames = %d, want %d", press, renderedFrames, press)
				}
			}
		})
	}
}
