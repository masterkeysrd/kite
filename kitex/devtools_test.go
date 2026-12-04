package kitex

import (
	"reflect"
	"testing"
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
			if got := extractFuncNameFromFull(tt.full); got != tt.want {
				t.Errorf("extractFuncNameFromFull(%q) = %q, want %q", tt.full, got, tt.want)
			}
		})
	}
}

func TestExtractFuncName_Reflect(t *testing.T) {
	anon := func() {}
	if got := extractFuncName(reflect.ValueOf(anon)); got != "" {
		t.Errorf("expected empty name for anonymous closure, got %q", got)
	}
	if got := extractFuncName(reflect.ValueOf(namedEffectHandler)); got != "namedEffectHandler" {
		t.Errorf("expected 'namedEffectHandler', got %q", got)
	}
	var recv sampleReceiver
	if got := extractFuncName(reflect.ValueOf(recv.onMount)); got != "onMount" {
		t.Errorf("expected 'onMount', got %q", got)
	}
}
