package kitex_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/masterkeysrd/kite/kitex"
)

func TestContextCollectionIdentity(t *testing.T) {
	type item struct{ callback func() }
	s := []item{{func() {}}}
	m := map[int]item{0: s[0]}
	for _, tt := range []struct {
		name string
		a, b any
		want bool
	}{
		{"same slice", s, s, true},
		{"different length", s, s[:0], false},
		{"nil and empty slice", []item(nil), []item{}, false},
		{"same map", m, m, true},
		{"nil and empty map", map[int]item(nil), map[int]item{}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := kitex.InspectContextEqual(tt.a, tt.b, false); got != tt.want {
				t.Errorf("context equality = %t, want %t", got, tt.want)
			}
			if got := kitex.InspectDeepEqual(tt.a, tt.b, 1); got != tt.want {
				t.Errorf("props equality = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestContextCycle(t *testing.T) {
	type link struct {
		Next  *link
		Items []int
	}
	a, b := &link{Items: []int{1}}, &link{Items: []int{1}}
	a.Next = a
	b.Next = b
	if payload, err := json.Marshal(kitex.InspectCleanProps(a)); err != nil || !bytes.Contains(payload, []byte(`"Next":"[Circular]"`)) {
		t.Fatalf("unexpected cyclic snapshot: %s, %v", payload, err)
	}
	ctx := kitex.CreateContext[any](nil)
	old, updated := ctx.Provider(a), ctx.Provider(b)
	old.InitInspectEntry()
	updated.UpdateInspectEntry(old)
	if updated.InspectEntryValue() != a {
		t.Fatal("equal cycles triggered update")
	}
	b.Items = []int{2}
	updated.UpdateInspectEntry(old)
	if updated.InspectEntryValue() != b {
		t.Fatal("changed cyclic value lost")
	}
}

func BenchmarkContextProviderUpdate(b *testing.B) {
	b.Run("comparable", func(b *testing.B) { benchmarkContextUpdate(b, 1, 2) })
	b.Run("composite", func(b *testing.B) {
		benchmarkContextUpdate(b, benchmarkContextData{[]string{"a"}, map[string]int{"n": 1}, benchmarkConstant}, benchmarkContextData{[]string{"a"}, map[string]int{"n": 2}, benchmarkConstant})
	})
}

func benchmarkContextUpdate[T any](b *testing.B, first, second T) {
	ctx := kitex.CreateContext(first)
	prev, next := ctx.Provider(first), ctx.Provider(second)
	prev.InitInspectEntry()
	b.ReportAllocs()
	for b.Loop() {
		next.UpdateInspectEntry(prev)
		prev, next = next, prev
	}
}

type benchmarkContextData struct {
	items    []string
	counts   map[string]int
	callback func() int
}

func benchmarkConstant() int { return 1 }
