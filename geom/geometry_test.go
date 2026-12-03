package geom

import "testing"

func TestRectOperations(t *testing.T) {
	t.Run("int", testRectOperations[int])
	t.Run("int32", testRectOperations[int32])
	t.Run("float32", testRectOperations[float32])
}

func testRectOperations[T Scalar](t *testing.T) {
	r := RectOf[T]{Origin: PointOf[T]{1, 2}, Size: SizeOf[T]{5, 4}}
	if !r.Contains(r.Origin) || r.Contains(PointOf[T]{6, 2}) || r.Contains(PointOf[T]{1, 6}) {
		t.Error("Contains must include the origin and exclude the right and bottom edges")
	}
	other := RectOf[T]{Origin: PointOf[T]{4, 3}, Size: r.Size}
	wantIntersection := RectOf[T]{Origin: other.Origin, Size: SizeOf[T]{2, 3}}
	if got := r.Intersect(other); got != wantIntersection {
		t.Errorf("Intersect = %v, want %v", got, wantIntersection)
	}
	if !r.Overlaps(other) {
		t.Error("Overlaps returned false for intersecting rectangles")
	}
	touching := r.Translate(PointOf[T]{5, -1})
	if want := (RectOf[T]{PointOf[T]{6, 1}, r.Size}); touching != want {
		t.Errorf("Translate = %v, want %v", touching, want)
	}
	if r.Overlaps(touching) || r.Intersect(touching) != (RectOf[T]{}) {
		t.Error("rectangles that only touch must have an empty intersection")
	}
	inset := r.Inset(EdgesOf[T]{Top: 1, Right: 2, Bottom: 5, Left: 1})
	if want := (RectOf[T]{PointOf[T]{2, 3}, SizeOf[T]{2, 0}}); inset != want {
		t.Errorf("Inset = %v, want %v", inset, want)
	}
}

func BenchmarkRectIntersect(b *testing.B) {
	r := RectOf[int32]{Size: SizeOf[int32]{80, 24}}
	clip := RectOf[int32]{Origin: PointOf[int32]{4, 2}, Size: SizeOf[int32]{32, 40}}
	for b.Loop() {
		r.Intersect(clip)
	}
}

func TestFractionalTranslation(t *testing.T) {
	r := RectOf[float32]{Origin: PointOf[float32]{0.5, 1.25}}
	if got := r.Translate(PointOf[float32]{0.25, -0.5}).Origin; got != (PointOf[float32]{0.75, 0.75}) {
		t.Errorf("translated origin = %v, want (0.75, 0.75)", got)
	}
}
