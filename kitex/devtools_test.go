package kitex_test

import (
	"reflect"
	"runtime"
	"testing"

	"github.com/masterkeysrd/kite/kitex"
)

func namedEffectHandler() {}

type sampleReceiver struct{}

func (sampleReceiver) onMount() {}

func TestExtractFuncNameFromFull(t *testing.T) {
	tests := []struct {
		name string
		full string
		want string
	}{
		{
			name: "named package func",
			full: "github.com/masterkeysrd/kite/examples/app.handleSubmit",
			want: "handleSubmit",
		},
		{
			name: "named method value",
			full: "main.(*App).onClick-fm",
			want: "onClick",
		},
		{
			name: "named value receiver method",
			full: "main.sampleReceiver.onMount-fm",
			want: "onMount",
		},
		{
			name: "anonymous closure inside glob",
			full: "main.glob..func1.4",
			want: "",
		},
		{
			name: "anonymous closure inside component",
			full: "main.AutocompleteApp.func1.5",
			want: "",
		},
		{
			name: "single closure",
			full: "main.App.func1",
			want: "",
		},
		{
			name: "deferwrap",
			full: "main.App.func1.deferwrap1",
			want: "",
		},
		{
			name: "gowrap",
			full: "main.App.gowrap1",
			want: "",
		},
		{
			name: "numeric suffix",
			full: "main.init.0",
			want: "",
		},
		{
			name: "no dot",
			full: "main",
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := kitex.InspectFuncNameFromFull(tt.full); got != tt.want {
				t.Errorf("extractFuncNameFromFull(%q) = %q, want %q", tt.full, got, tt.want)
			}
		})
	}
}

func TestExtractFuncName_Reflect(t *testing.T) {
	anon := func() {}
	if got := kitex.InspectFuncName(reflect.ValueOf(anon)); got != "" {
		t.Errorf("expected empty name for anonymous closure, got %q", got)
	}
	if got := kitex.InspectFuncName(reflect.ValueOf(namedEffectHandler)); got != "namedEffectHandler" {
		t.Errorf("expected 'namedEffectHandler', got %q", got)
	}
	var recv sampleReceiver
	if got := kitex.InspectFuncName(reflect.ValueOf(recv.onMount)); got != "onMount" {
		t.Errorf("expected 'onMount', got %q", got)
	}
}

func TestDevToolsSourceLines_FC_And_FCC(t *testing.T) {
	kitex.EnableDevMode = true
	defer func() { kitex.EnableDevMode = false }()

	type P struct{ V string }
	_, _, expectedFCDeclLine, _ := runtime.Caller(0)
	Comp := kitex.FC("LineComp", func(p P) kitex.Node {
		return kitex.Text(p.V)
	})
	_, _, expectedFCCDeclLine, _ := runtime.Caller(0)
	Cont := kitex.FCC("LineCont", func(p P, children ...kitex.Node) kitex.Node {
		return boxWith(testProps{ID: p.V}, children...)
	})

	_, _, expectedCompCallLine, _ := runtime.Caller(0)
	n1 := Comp()
	_, _, expectedCompPropsLine, _ := runtime.Caller(0)
	n2 := Comp.Props(P{V: "hi"})
	_, _, expectedContCallLine, _ := runtime.Caller(0)
	n3 := Cont(kitex.Text("c1"))
	_, _, expectedContPropsLine, _ := runtime.Caller(0)
	n4 := Cont.Props(P{V: "id"}, kitex.Text("c2"))

	cases := []struct {
		name          string
		node          kitex.Node
		checkDeclLine bool
		declLine      int
		instLine      int
	}{
		{"Comp()", n1, true, expectedFCDeclLine + 1, expectedCompCallLine + 1},
		{"Comp.Props()", n2, true, expectedFCDeclLine + 1, expectedCompPropsLine + 1},
		{"Cont()", n3, true, expectedFCCDeclLine + 1, expectedContCallLine + 1},
		{"Cont.Props()", n4, true, expectedFCCDeclLine + 1, expectedContPropsLine + 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := tc.node
			declFile, declLine, instFile, instLine := kitex.SourceOf(st)
			if declFile == "" || instFile == "" {
				t.Fatalf("expected non-empty files, got decl=%q inst=%q", declFile, instFile)
			}
			if tc.checkDeclLine && declLine != tc.declLine {
				t.Errorf("declLine = %d, want %d", declLine, tc.declLine)
			}
			if instLine != tc.instLine {
				t.Errorf("instLine = %d, want %d", instLine, tc.instLine)
			}
		})
	}
}

func TestBuildDevToolsSnapshot(t *testing.T) {

	kitex.EnableDevMode = true
	defer func() { kitex.EnableDevMode = false }()

	h := newTestRoot(t)

	type MyProps struct {
		Val string
	}

	MyComp := kitex.FC("MyComp", func(props MyProps) kitex.Node {
		state, _ := kitex.UseState(props.Val)
		return boxWith(testProps{ID: "child-box"}, kitex.Text(state()))
	})

	h.Render(MyComp.Props(MyProps{Val: "test-vdom"}))

	var roots []*kitex.VDOMSnapshot
	for _, snapshot := range kitex.BuildDevToolsSnapshot(nil) {
		if snapshot.Name == "MyComp" {
			roots = append(roots, snapshot)
		}
	}

	if len(roots) != 1 {
		t.Fatalf("expected 1 root, got %d", len(roots))
	}

	root := roots[0]
	if root.Name != "MyComp" {
		t.Errorf("expected root name MyComp, got %s", root.Name)
	}

	propsMap, ok := root.Props.(map[string]any)
	if !ok {
		t.Fatalf("expected props to be map[string]any, got %T", root.Props)
	}
	if propsMap["Val"] != "test-vdom" {
		t.Errorf("expected prop Val to be 'test-vdom', got %v", propsMap["Val"])
	}

	if len(root.State) != 1 {
		t.Errorf("expected 1 state hook, got %d", len(root.State))
	} else {
		stateVal := root.State[0]
		if stateVal != "test-vdom" {
			t.Errorf("expected state hook value to be 'test-vdom', got %v", stateVal)
		}
	}

	if len(root.Hooks) != 1 {
		t.Errorf("expected 1 typed hook, got %d", len(root.Hooks))
	} else if root.Hooks[0].Kind != "State" || root.Hooks[0].Index != 0 || root.Hooks[0].Value != "test-vdom" {
		t.Errorf("unexpected hook snapshot: %+v", root.Hooks[0])
	}

	if root.DeclFile == "" {
		t.Errorf("expected DeclFile to be populated")
	}
	if root.DeclLine == 0 {
		t.Errorf("expected DeclLine to be non-zero")
	}
	if root.InstFile == "" {
		t.Errorf("expected InstFile to be populated")
	}
	if root.InstLine == 0 {
		t.Errorf("expected InstLine to be non-zero")
	}

	if len(root.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(root.Children))
	}

	child := root.Children[0]
	if child.Name != "box" {
		t.Errorf("expected child name box, got %s", child.Name)
	}
	if child.DomID != "child-box" {
		t.Errorf("expected child DomID child-box, got %s", child.DomID)
	}
}
