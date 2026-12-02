//go:build !unix

package uv

import (
	"os"

	"github.com/charmbracelet/x/term"
	"github.com/muesli/cancelreader"
)

func (c *customConsole) prepareInput() error {
	f, ok := c.input.(*os.File)
	if !ok {
		return nil
	}
	// On Windows, cancelreader.NewReader(os.Stdin) opens CONIN$ unconditionally
	// even when stdin is a redirected pipe. Only wrap real terminals.
	if term.IsTerminal(f.Fd()) && c.tty == nil {
		var err error
		c.fileReader, err = cancelreader.NewReader(f)
		return err
	}
	return nil
}
