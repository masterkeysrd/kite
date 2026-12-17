package osdrive

const settingsPrivacy = "x-apple.systempreferences:com.apple.preference.security?"

// settingsPage returns the macOS Settings page for the first missing
// permission, or "" when both are granted.
func settingsPage(p Permissions) string {
	switch {
	case !p.Accessibility:
		return settingsPrivacy + "Privacy_Accessibility"
	case !p.ScreenRecording:
		return settingsPrivacy + "Privacy_ScreenCapture"
	default:
		return ""
	}
}
