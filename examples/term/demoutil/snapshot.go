package demoutil

import (
	"flag"
	"os"

	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui/uitest"
)

// SnapshotOnRequest handles the -out flag shared by terminal examples. When
// -out is set it renders app once, headlessly, at width by height cells,
// writes the frame as a standalone SVG to that path and reports true. Without
// the flag it reports false and the caller runs interactively. It parses the
// command line, so call it once, before any other flag handling.
func SnapshotOnRequest(app kx.Node, width, height int) (bool, error) {
	out := flag.String("out", "", "write one frame as a standalone SVG instead of running")
	flag.Parse()
	if *out == "" {
		return false, nil
	}
	return true, Snapshot(*out, app, width, height)
}

// Snapshot renders app headlessly at width by height cells and writes the
// frame as a standalone SVG to path.
func Snapshot(path string, app kx.Node, width, height int) error {
	h := uitest.Render(nil, app, termtest.Config{Width: width, Height: height})
	defer h.Env.Close()
	defer h.Unmount()
	return os.WriteFile(path, []byte(h.Env.DumpSVG()), 0o644)
}
