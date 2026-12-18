package osdrive

import "testing"

func TestSettingsPage(t *testing.T) {
	for _, tc := range []struct {
		name string
		p    Permissions
		want string
	}{
		{"both missing", Permissions{}, settingsPrivacy + "Privacy_Accessibility"},
		{"screen recording granted", Permissions{ScreenRecording: true},
			settingsPrivacy + "Privacy_Accessibility"},
		{"accessibility granted", Permissions{Accessibility: true},
			settingsPrivacy + "Privacy_ScreenCapture"},
		{"both granted", Permissions{Accessibility: true, ScreenRecording: true}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := settingsPage(tc.p); got != tc.want {
				t.Errorf("settingsPage(%+v) = %q, want %q", tc.p, got, tc.want)
			}
		})
	}
}
