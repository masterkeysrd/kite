package osdrive

import (
	"fmt"
	"os"
	"time"
)

const (
	atspiCallTimeout = 2 * time.Second  // Bounds each call so a hung app cannot block.
	atspiReadLimit   = 20 * time.Second // Bounds one whole Window.Read.
)

// read copies the window's accessibility tree through AT-SPI2. It reports
// ErrUnsupported when the accessibility bus is not running.
func read(w Window, opts ReadOptions) (*Tree, error) {
	live, err := w.refresh()
	if err != nil {
		return nil, err
	}
	d, err := x11Desktop()
	if err != nil {
		return nil, err
	}

	conn, err := dialAccessibility()
	if err != nil {
		return nil, err
	}
	defer conn.close()

	return readAtspi(conn, live, d, opts)
}

func x11Desktop() (desktop, error) {
	c, err := connectX()
	if err != nil {
		return desktop{}, err
	}
	defer c.close()

	return c.desktop()
}

// dialAccessibility connects to the AT-SPI2 bus with an overall deadline.
func dialAccessibility() (*dbusConn, error) {
	conn, err := connectAccessibility(os.Getenv, dialSocket)
	if err != nil {
		return nil, fmt.Errorf("AT-SPI2 bus: %w: %w", ErrUnsupported, err)
	}
	conn.limit = time.Now().Add(atspiReadLimit)

	return conn, nil
}

func dialSocket(address string) (*dbusConn, error) {
	return dialDBus(address, os.Getuid(), atspiCallTimeout)
}
