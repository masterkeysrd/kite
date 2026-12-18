package osdrive

import "testing"

func TestPhysical(t *testing.T) {
	for _, tc := range []struct {
		r    Code
		code uint16
		mod  Mod
		ok   bool
	}{
		{'a', 0, 0, true}, {'Z', 6, Shift, true}, {'!', 18, Shift, true},
		{'i', 34, 0, true}, {'n', 45, 0, true}, {'m', 46, 0, true}, {'?', 44, Shift, true},
		{' ', 49, 0, true}, {Enter, 36, 0, true}, {ArrowLeft, 123, 0, true}, {'日', 0, 0, false},
	} {
		c, m, ok := physical(tc.r)
		if c != tc.code || m != tc.mod || ok != tc.ok {
			t.Errorf("%q: got %d %v %v", tc.r, c, m, ok)
		}
	}
}

func TestSources(t *testing.T) {
	for _, tc := range []struct {
		want  InputSource
		id    string
		match bool
	}{
		{InputSource{Kind: Japanese}, "com.apple.inputmethod.Kotoeri.RomajiTyping.Japanese", true},
		{InputSource{Kind: Japanese}, "com.apple.inputmethod.Kotoeri.RomajiTyping.Roman", false},
		{InputSource{Kind: Default}, "com.apple.keylayout.ABC", true},
		{InputSource{Kind: Pinyin}, "com.apple.inputmethod.SCIM.ITABC", true},
		{InputSource{Kind: Korean}, "com.apple.inputmethod.Korean.2SetKorean", true},
		{InputSource{ID: "x"}, "x", true}, {InputSource{}, "x", false},
	} {
		if tc.want.matches(tc.id) != tc.match {
			t.Errorf("%+v vs %s", tc.want, tc.id)
		}
	}
}

type fakeGuard struct{ remaining int }

var _ Guard = (*fakeGuard)(nil)

func (g *fakeGuard) Frontmost() (bool, error) { g.remaining--; return g.remaining >= 0, nil }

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
		s := &Session{guard: &fakeGuard{tc.limit}, send: func(event) error { sent++; return nil },
			restore: func() error { restored++; return nil }}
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
