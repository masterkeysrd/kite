package frames

import (
	"bytes"
	"regexp"
	"testing"
	"time"
)

var heapLine = regexp.MustCompile(`^HEAP live=(\d+) gc=(\d+)\n$`)

func TestReportHeapWritesOneLine(t *testing.T) {
	var stdout bytes.Buffer
	r := &Recorder{stdout: &stdout}
	r.reportHeap()
	m := heapLine.FindStringSubmatch(stdout.String())
	if m == nil {
		t.Fatalf("got %q, want a HEAP line", stdout.String())
	}
	if m[1] == "0" || m[2] == "0" {
		t.Fatalf("empty heap sizes in %q", stdout.String())
	}
}

func TestReportHeapSkipsClosedRecorder(t *testing.T) {
	var stdout bytes.Buffer
	r := &Recorder{stdout: &stdout, closed: true}
	r.reportHeap()
	if stdout.Len() != 0 {
		t.Fatalf("closed recorder wrote %q", stdout.String())
	}
}

func TestReadyAnnouncesHeapSupport(t *testing.T) {
	for _, tc := range []struct {
		heap bool
		want string
	}{{false, "READY\n"}, {true, "READY heap\n"}} {
		var stdout bytes.Buffer
		r := &Recorder{stdout: &stdout, heap: tc.heap}
		if err := r.Record(time.Unix(1, 0)); err != nil {
			t.Fatal(err)
		}
		if stdout.String() != tc.want {
			t.Fatalf("heap=%v: got %q, want %q", tc.heap, stdout.String(), tc.want)
		}
	}
}
