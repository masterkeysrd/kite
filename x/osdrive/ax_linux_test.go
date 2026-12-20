package osdrive

import (
	"errors"
	"testing"
)

func TestDialAccessibilityUnavailable(t *testing.T) {
	t.Setenv("AT_SPI_BUS_ADDRESS", "unix:path=/nonexistent/at-spi/bus")

	conn, err := dialAccessibility()
	if conn != nil || !errors.Is(err, ErrUnsupported) {
		t.Errorf("dialAccessibility = %v, %v; want ErrUnsupported", conn, err)
	}
}

func TestDialAccessibilityWithoutSessionBus(t *testing.T) {
	t.Setenv("AT_SPI_BUS_ADDRESS", "")
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	t.Setenv("XDG_RUNTIME_DIR", "")

	if _, err := dialAccessibility(); !errors.Is(err, ErrUnsupported) {
		t.Errorf("error %v, want ErrUnsupported", err)
	}
}
