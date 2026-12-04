//go:build !unix && !windows

package uv

import (
	"os"

	"github.com/charmbracelet/x/term"
	"github.com/muesli/cancelreader"
)

func (c *customConsole) prepareInput(f *os.File) error {
	if term.IsTerminal(f.Fd()) {
		var err error
		c.fileReader, err = cancelreader.NewReader(f)
		return err
	}
	return nil
}
