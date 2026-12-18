package osdrive

import (
	"strconv"
	"testing"
)

func TestSnapshot(t *testing.T) {
	for _, tc := range []struct {
		opts      ReadOptions
		roles     []string
		truncated bool
	}{
		{roles: []string{"window", "group", "textfield", "button"}},
		{opts: ReadOptions{MaxNodes: 1}, roles: []string{"window"}, truncated: true},
		{
			opts:      ReadOptions{MaxDepth: 1},
			roles:     []string{"window", "group", "button"},
			truncated: true,
		},
		{
			opts:  ReadOptions{MaxNodes: 4, MaxDepth: 2},
			roles: []string{"window", "group", "textfield", "button"},
		},
	} {
		tree := snapshot(1, tc.opts, fakeNode)
		if tree.Truncated != tc.truncated {
			t.Errorf("%+v: truncated=%t", tc.opts, tree.Truncated)
		}
		for i, role := range tc.roles {
			node, ok := tree.Find("e" + strconv.Itoa(i+1))
			if !ok || node == nil || node.Role != role {
				t.Fatalf("%s: %+v", role, node)
			}
			checkNode(t, node)
		}
		if _, ok := tree.Find("e" + strconv.Itoa(len(tc.roles)+1)); ok {
			t.Error("extra node")
		}
	}
}

func TestMatchAX(t *testing.T) {
	target := Window{
		Owner:  App{PID: 1},
		Title:  "A",
		Bounds: Rect{Size: Size{Width: 10, Height: 10}},
	}
	other, hidden, moved, renamed := target, target, target, target
	other.Owner.PID = 2
	hidden.Title = ""
	moved.Bounds.Origin.X++
	renamed.Title = "B"
	suffixed, suffixedAlso := target, target
	suffixed.Title = "A - Browser - Profile"
	suffixedAlso.Title = "A - Browser - Other"

	for _, tc := range []struct {
		name       string
		candidates []Window
		want       int
	}{
		{
			name:       "other owner and moved bounds never match",
			candidates: []Window{other, moved},
			want:       -1,
		},
		{
			name:       "unique geometry match ignores a different title",
			candidates: []Window{other, moved, renamed},
			want:       2,
		},
		{
			name:       "unique geometry match ignores a title suffix",
			candidates: []Window{moved, suffixed},
			want:       1,
		},
		{
			name:       "exact title breaks a tie",
			candidates: []Window{hidden, renamed, target},
			want:       2,
		},
		{
			name:       "unique geometry match with an empty title",
			candidates: []Window{moved, hidden},
			want:       1,
		},
		{
			name:       "title prefix breaks a tie",
			candidates: []Window{renamed, suffixed},
			want:       1,
		},
		{
			name:       "ambiguous prefixes match nothing",
			candidates: []Window{suffixed, suffixedAlso},
			want:       -1,
		},
		{
			name:       "tie without a usable title matches nothing",
			candidates: []Window{hidden, renamed},
			want:       -1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := matchAX(target, tc.candidates); got != tc.want {
				t.Errorf("matchAX = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestContainingDisplay(t *testing.T) {
	size := Size{Width: 100, Height: 100}
	displays := []Display{
		{ID: 1, Main: true, Bounds: Rect{Size: size}},
		{ID: 2, Bounds: Rect{Origin: Point{X: -100}, Size: size}},
	}

	for _, tc := range []struct {
		x    float64
		want DisplayID
	}{
		{x: -80, want: 2},
		{x: -50, want: 1},
		{x: -20, want: 1},
		{x: 100, want: 0},
	} {
		r := Rect{Origin: Point{X: tc.x}, Size: size}
		if got := r.display(displays); got != tc.want {
			t.Errorf("%+v: display %d, want %d", r, got, tc.want)
		}
	}
}

func fakeNode(id uintptr, visit func(uintptr) bool) Node {
	switch id {
	case 1:
		if visit(2) {
			visit(4)
		}

		return Node{Role: "AXWindow"}
	case 2:
		visit(3)

		return Node{Role: "AXGroup"}
	case 3:
		return Node{Role: "AXTextField", Subrole: "AXSecureTextField", Value: "secret"}
	default:
		return Node{
			Role:   "AXButton",
			Value:  "7",
			Bounds: Rect{Origin: Point{X: -10, Y: 5}, Size: Size{Width: 6, Height: 9}},
		}
	}
}

func checkNode(t *testing.T, n *Node) {
	t.Helper()
	if n.Role == "textfield" && (n.Value != "" || n.Subrole != "securetextfield") {
		t.Error("invalid secure field")
	}
	if n.Role == "button" && (n.Value != "7" || n.Center() != (Point{X: -7, Y: 9.5})) {
		t.Errorf("bad button %+v", n)
	}
}
