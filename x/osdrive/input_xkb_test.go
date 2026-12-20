package osdrive

import (
	"errors"
	"slices"
	"testing"
)

func TestXKBKind(t *testing.T) {
	tests := []struct {
		name string
		want Kind
	}{
		{name: "", want: Current},
		{name: "English (US)", want: Default},
		{name: "English (US, intl., with dead keys)", want: Default},
		{name: "us", want: Default},
		{name: "English (UK)", want: Current},
		{name: "Russian", want: Current},
		{name: "Japanese", want: Japanese},
		{name: "Japanese (Kana)", want: Japanese},
		{name: "jp", want: Japanese},
		{name: "Korean (101/104-key compatible)", want: Korean},
		{name: "kr", want: Korean},
		{name: "Chinese", want: Pinyin},
		{name: "cn", want: Pinyin},
		{name: "Spanish", want: Current},
		{name: "  Japanese  ", want: Japanese},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := xkbKind(tt.name); got != tt.want {
				t.Errorf("xkbKind(%q) = %v, want %v", tt.name, got, tt.want)
			}
		})
	}
}

func TestXKBSource(t *testing.T) {
	got := xkbSource(2, "Japanese")
	want := InputSource{ID: "xkb:2", Kind: Japanese}
	if got != want {
		t.Errorf("xkbSource = %+v, want %+v", got, want)
	}
}

// fakeXKB tracks the active group of an in-memory keyboard.
type fakeXKB struct {
	active uintptr
}

func (f *fakeXKB) runtime(names [xkbGroupCount]string) layoutRuntime {
	return xkbRuntime(
		names,
		func() (uintptr, error) { return f.active, nil },
		func(group uintptr) error {
			f.active = group

			return nil
		},
	)
}

func TestXKBRuntimeSources(t *testing.T) {
	names := [xkbGroupCount]string{"English (US)", "", "Japanese", "Korean"}
	keyboard := &fakeXKB{}
	runtime := keyboard.runtime(names)

	all, err := runtime.sources(InputSource{})
	if err != nil {
		t.Fatal(err)
	}
	want := []InputSource{
		{ID: "xkb:0", Kind: Default},
		{ID: "xkb:2", Kind: Japanese},
		{ID: "xkb:3", Kind: Korean},
	}
	if !slices.Equal(all, want) {
		t.Errorf("sources = %+v, want %+v", all, want)
	}
}

func TestXKBRuntimeSelectAndRestore(t *testing.T) {
	names := [xkbGroupCount]string{"English (US)", "", "Japanese", "Korean"}
	tests := []struct {
		name   string
		want   InputSource
		active uintptr
		err    error
	}{
		{name: "kind", want: InputSource{Kind: Japanese}, active: 2},
		{name: "id", want: InputSource{ID: "xkb:3"}, active: 3},
		{name: "id wins over kind", want: InputSource{ID: "xkb:3", Kind: Japanese}, active: 3},
		{name: "empty group", want: InputSource{ID: "xkb:1"}, active: 0, err: ErrNotFound},
		{name: "missing kind", want: InputSource{Kind: Pinyin}, active: 0, err: ErrNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			keyboard := &fakeXKB{}
			runtime := keyboard.runtime(names)

			restore, err := runtime.restore()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := runtime.sources(tt.want); !errors.Is(err, tt.err) {
				t.Errorf("select %+v: %v, want %v", tt.want, err, tt.err)
			}
			if keyboard.active != tt.active {
				t.Errorf("active group %d, want %d", keyboard.active, tt.active)
			}
			if err := restore(); err != nil || keyboard.active != 0 {
				t.Errorf("restore: group %d, err %v", keyboard.active, err)
			}
		})
	}
}

func TestXKBRuntimeNoGroups(t *testing.T) {
	keyboard := &fakeXKB{}
	runtime := keyboard.runtime([xkbGroupCount]string{})

	if _, err := runtime.sources(InputSource{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("no groups: %v, want ErrNotFound", err)
	}
}
