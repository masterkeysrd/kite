package kitedrive

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestEvents(t *testing.T) {
	a := &App{desktop: &desktop{}}
	a.log.changed = make(chan struct{})
	const row = `{"type":"input","input":"日本"}`
	stream := strings.Repeat("data: "+row+"\n\n", 260)
	a.log.read(io.NopCloser(strings.NewReader(stream)))
	for _, tc := range []struct {
		since uint64
		count int
	}{
		{0, 256}, {4, 256}, {259, 1}, {260, 0}, {261, 0},
	} {
		got, next := a.Events(tc.since)
		if next != 260 || len(got) != tc.count {
			t.Fatalf("since %d: got %d events, next %d", tc.since, len(got), next)
		}
		for i, e := range got {
			if e.Seq != 261-uint64(tc.count-i) || e.Type != "input" || string(e.Data) != row {
				t.Fatalf("since %d: event %d: %+v", tc.since, i, e)
			}
		}
	}
	if err := a.deliver(t.Context(), "keydown", 1, func() error {
		t.Error("sent after stream closed")

		return nil
	}); err == nil {
		t.Error("expected stream error")
	}
}

type idleTransport struct{ calls int }

var _ http.RoundTripper = (*idleTransport)(nil)

func (tr *idleTransport) RoundTrip(*http.Request) (*http.Response, error) {
	tr.calls++

	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(`{"idle":true}`)),
	}, nil
}

func TestDelivery(t *testing.T) {
	for _, tc := range []struct {
		typ   string
		count int
		want  error
	}{
		{"keydown", 1, nil}, {"keydown", 2, context.Canceled},
		{"keyup", 1, nil}, {"mouseup", 1, context.Canceled},
	} {
		tr := &idleTransport{}
		a := &App{desktop: &desktop{client: http.Client{Transport: tr}}}
		l := &a.log
		l.changed = make(chan struct{})
		l.entries[0], l.next = Event{Seq: 1, Type: tc.typ}, 1
		ctx, cancel := context.WithCancel(t.Context())
		err := a.deliver(ctx, tc.typ, tc.count, func() error {
			l.entries[1] = Event{Seq: 2, Type: "keydown"}
			l.entries[2] = Event{Seq: 3, Type: "keyup"}
			l.next = 3
			if tc.want != nil {
				cancel()
			}

			return nil
		})
		cancel()
		if !errors.Is(err, tc.want) || (tr.calls == 1) != (tc.want == nil) {
			t.Errorf("%+v: err %v, idle calls %d", tc, err, tr.calls)
		}
	}
}
