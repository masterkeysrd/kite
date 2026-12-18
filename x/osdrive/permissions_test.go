package osdrive

import "testing"

type fakeGuard struct{ remaining int }

var _ Guard = (*fakeGuard)(nil)

func (g *fakeGuard) Frontmost() (bool, error) {
	g.remaining--

	return g.remaining >= 0, nil
}

func TestGuard(t *testing.T) {
	if _, err := Open(Config{}); err == nil {
		t.Fatal("accepted missing guard")
	}
	for _, tc := range []struct {
		limit int
		run   func(*Session) error
	}{
		{0, func(s *Session) error { return s.Key(Key{Code: 'a'}, Press) }},
		{1, func(s *Session) error { return s.Mouse(MouseEvent{}) }},
		{2, func(s *Session) error { return s.Type("ab", Keys) }},
		{3, func(s *Session) error { return s.Type("日本", Unicode) }},
	} {
		sent, restored := 0, 0
		s := &Session{
			guard: &fakeGuard{tc.limit},
			send: func(event) error {
				sent++

				return nil
			},
			restore: func() error {
				restored++

				return nil
			},
		}
		if err := tc.run(s); err == nil || sent != tc.limit {
			t.Errorf("limit %d: %d sent, %v", tc.limit, sent, err)
		}
		for range 2 {
			if err := s.Close(); err != nil {
				t.Error(err)
			}
		}
		if restored != 1 {
			t.Error("restore must run once")
		}
	}
}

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
