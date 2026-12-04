package main

import (
	"reflect"
	"testing"

	"github.com/masterkeysrd/kite/ports/tui/style"
	"github.com/masterkeysrd/kite/ports/tui/tuitest"
)

func TestAppRendersControls(t *testing.T) {
	env := tuitest.New(t, 120, 40)
	defer env.Close()
	env.Mount(App())
	env.Flush()

	tuitest.ExpectScreen(t, env).
		ToContainText("Run Animation (Forward)").
		ToContainText("Status: Idle (At Start)")
}

func TestAnimationStyles(t *testing.T) {
	for _, tc := range []struct {
		property string
		from, to style.Style
	}{
		{"Width", style.S().Width(style.Cells(20)), style.S().Width(style.Cells(60))},
		{"Height", style.S().Height(style.Cells(3)), style.S().Height(style.Cells(10))},
		{"Color", style.S().Background(style.RGB(138, 43, 226)), style.S().Background(style.RGB(0, 206, 209))},
		{"All",
			style.S().Width(style.Cells(20)).Height(style.Cells(3)).Background(style.RGB(138, 43, 226)),
			style.S().Width(style.Cells(60)).Height(style.Cells(10)).Background(style.RGB(0, 206, 209)),
		},
	} {
		t.Run(tc.property, func(t *testing.T) {
			from, to := animationStyles(tc.property, true)
			if !reflect.DeepEqual(from, tc.from) || !reflect.DeepEqual(to, tc.to) {
				t.Error("forward animation did not use the expected sparse endpoints")
			}
			from, to = animationStyles(tc.property, false)
			if !reflect.DeepEqual(from, tc.to) || !reflect.DeepEqual(to, tc.from) {
				t.Error("reverse animation did not swap the sparse endpoints")
			}
		})
	}
}
