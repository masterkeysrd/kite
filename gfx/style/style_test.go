package style

import "testing"

func TestSparseStyles(t *testing.T) {
	unset := None[float32]()
	zero := Some(float32(0))
	if unset.IsSet() || !zero.IsSet() || unset.UnwrapOr(9) != 9 {
		t.Fatal("unset and explicit zero must remain distinct")
	}
	base := S().Width(Px(12.5)).Opacity(1)
	merged := base.Merge(S().Opacity(0))
	c := merged.Apply(DefaultStyle())
	if c.Width != Px(12.5) ||
		c.Opacity != 0 ||
		c.FontFamily != "sans-serif" ||
		base.OpacityOpt().Value() != 1 {
		t.Fatalf("unexpected merged style: %+v", c)
	}
}

func TestHex(t *testing.T) {
	for _, tc := range []struct {
		hex  string
		want Color
	}{
		{"#abc", RGB(170, 187, 204)},
		{"#abcd", RGBA(170, 187, 204, 221)},
		{"#112233", RGB(17, 34, 51)},
		{"#11223344", RGBA(17, 34, 51, 68)},
		{"invalid", Transparent},
	} {
		t.Run(tc.hex, func(t *testing.T) {
			if got := Hex(tc.hex); got != tc.want {
				t.Errorf("got %v; want %v", got, tc.want)
			}
		})
	}
}

func TestInterpolate(t *testing.T) {
	from := S().
		Width(Px(10)).
		Height(Percent(20)).
		Border(BorderRounded(1, Black, 2)).
		Padding(EdgesAll(2)).
		FontSize(12).
		Opacity(0).
		BoxShadow(BoxShadow{})
	to := S().
		Width(Px(15)).
		Height(Percent(80)).
		Border(BorderRounded(3, White, 6)).
		Padding(EdgesAll(6)).
		FontSize(20).
		Opacity(1).
		BoxShadow(BoxShadow{Blur: 8})

	c := Interpolate(from, to, 0.5).Apply(DefaultStyle())
	if c.Width != Px(12.5) ||
		c.Height != Percent(50) ||
		c.Border != BorderRounded(2, RGB(128, 128, 128), 4) ||
		c.Padding != EdgesAll(4) ||
		c.FontSize != 16 ||
		c.Opacity != 0.5 ||
		c.BoxShadow.Blur != 4 {
		t.Errorf("unexpected midpoint: %+v", c)
	}
}
