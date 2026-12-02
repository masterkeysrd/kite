//go:build unix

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
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if term.IsTerminal(f.Fd()) || info.Mode()&(os.ModeNamedPipe|os.ModeSocket) != 0 {
		c.fileReader, err = cancelreader.NewReader(f)
		return err
	}
	return nil
}
