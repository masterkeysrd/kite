package frames

import (
	"testing"
	"time"
)

func TestParseWith(t *testing.T) {
	d := Defaults{ReadyFD: 3}
	got, err := ParseWith([]string{"-scenario", "idle"}, d)
	if err != nil || got != (Flags{Scenario: "idle", Duration: 10 * time.Second, ReadyFD: 3}) {
		t.Fatal(got, err)
	}
	got, err = ParseWith([]string{"-scenario", "idle", "-ready-fd", "7"}, d)
	if err != nil || got.ReadyFD != 7 {
		t.Fatal(got, err)
	}
	if _, err := ParseWith([]string{"-ready-fd=-1"}, d); err == nil {
		t.Error("accepted a negative descriptor")
	}
	if _, err := Parse([]string{"-ready-fd=3"}); err == nil {
		t.Error("Parse registered -ready-fd")
	}
}
