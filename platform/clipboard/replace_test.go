package clipboard

import (
	"bytes"
	"context"
	"maps"
	"slices"
	"testing"

	coreclip "github.com/masterkeysrd/kite/core/clipboard"
)

type countingBoard struct {
	fakePlatformBackend
	opens, empties int
	sets           []string
	fail           string
}

func (b *countingBoard) write(ctx context.Context, item payloads) ([]string, error) {
	r := replacement{
		open: func(commit func() error) error {
			b.opens++

			return commit()
		},
		empty: func() error {
			b.empties++
			b.items = make(payloads)

			return nil
		},
		prepare: b.prepare,
	}

	return r.write(ctx, item)
}

func (b *countingBoard) prepare(mime string, data []byte) (func() error, error) {
	if mime != "text/plain" && mime != "text/html" {
		return nil, ErrUnsupported
	}

	return func() error {
		b.sets = append(b.sets, mime)
		if mime == b.fail {
			return ErrUnsupported
		}
		b.items[mime] = data

		return nil
	}, nil
}

func TestItemReplacement(t *testing.T) {
	both := payloads{"text/plain": []byte("a"), "text/html": []byte("<b>a</b>")}
	plain := payloads{"text/plain": []byte("a")}
	prior := payloads{"image/png": {1}}
	formats := []string{"text/html", "text/plain"}
	for _, tc := range []struct {
		name, fail string
		item, want payloads
		sets, kept []string
		opens      int
	}{
		{name: "both", item: both, want: both, sets: formats, kept: formats, opens: 1},
		{name: "unsupported", item: payloads{"x/y": {2}}, want: prior},
		{name: "empty", want: prior},
		{
			name:  "partial",
			item:  both,
			fail:  "text/html",
			want:  plain,
			sets:  formats,
			kept:  []string{"text/plain"},
			opens: 1,
		},
		{
			name:  "failed after clear",
			item:  plain,
			fail:  "text/plain",
			sets:  []string{"text/plain"},
			opens: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			board := &countingBoard{fail: tc.fail}
			board.items = prior.clone()
			got, err := board.write(t.Context(), tc.item.clone())
			if !slices.Equal(got, tc.kept) || (err != nil) != (len(tc.kept) == 0) {
				t.Fatalf("write = %v, %v; want %v", got, err, tc.kept)
			}
			if board.opens != tc.opens || board.empties != tc.opens {
				t.Errorf("opens/clears %d/%d, want %d", board.opens, board.empties, tc.opens)
			}
			if !slices.Equal(board.sets, tc.sets) {
				t.Errorf("sets %v, want %v", board.sets, tc.sets)
			}
			if !maps.EqualFunc(board.items, tc.want, bytes.Equal) {
				t.Errorf("item %v, want %v", board.items, tc.want)
			}
		})
	}
}

func TestWriteOne(t *testing.T) {
	for _, tc := range []struct {
		name string
		item payloads
		want string
	}{
		{
			name: "plain preferred",
			item: payloads{"text/html": {1}, "text/plain": {2}},
			want: "text/plain",
		},
		{
			name: "lexical fallback",
			item: payloads{"text/html": {1}, "image/png": {2}},
			want: "image/png",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			got, err := writeOne(tc.item, func(mime string, data []byte) error {
				calls = append(calls, mime)
				if !bytes.Equal(data, tc.item[tc.want]) {
					t.Errorf("wrong payload: %v", data)
				}

				return nil
			})
			if err != nil || !slices.Equal(got, []string{tc.want}) || !slices.Equal(got, calls) {
				t.Fatalf("kept %v, err %v, calls %v; want only %s", got, err, calls, tc.want)
			}
		})
	}
}

func TestTextWriteReplacement(t *testing.T) {
	for _, text := range []string{"", "雪"} {
		t.Run("text="+text, func(t *testing.T) {
			board := &countingBoard{}
			provider := &SystemProvider{backend: board}
			ctx := t.Context()
			item := coreclip.WriteItem{
				Representations: []coreclip.WriteRepresentation{
					{MIME: "text/plain", Data: []byte(text)},
				},
			}
			if err := provider.Write(ctx, []coreclip.WriteItem{item}); err != nil {
				t.Fatal(err)
			}
			first := board.items
			board.items = payloads{"text/html": {1}}
			if err := provider.Write(ctx, []coreclip.WriteItem{item}); err != nil {
				t.Fatal(err)
			}
			if !maps.EqualFunc(first, board.items, bytes.Equal) || board.empties != 2 {
				t.Fatalf("first: %v, second: %v, clears: %d", first, board.items, board.empties)
			}
		})
	}
}
