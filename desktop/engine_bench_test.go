package desktop_test

import (
	"testing"

	"github.com/masterkeysrd/kite/desktop"
	"github.com/masterkeysrd/kite/desktop/element"
	"github.com/masterkeysrd/kite/desktop/style"
)

type benchmarkDriver struct{}

var _ desktop.Driver = (*benchmarkDriver)(nil)

func (*benchmarkDriver) Resize(int, int, float32) error          { return nil }
func (*benchmarkDriver) UploadAtlas([]desktop.AtlasUpload) error { return nil }
func (*benchmarkDriver) Render(*desktop.Scene) error             { return nil }
func (*benchmarkDriver) Close() error                            { return nil }
func BenchmarkDesktopEngine_RealisticApp_500Nodes(b *testing.B) {
	eng := desktop.New(&benchmarkDriver{}, desktop.WithViewport(800, 600))
	b.Cleanup(eng.Close)
	root := element.ScrollView().Style(style.S().Height(style.Px(600)))
	for range 100 {
		root.AddChild(element.View(element.Text("Status"), element.Button("Update")).Style(style.S().Display(style.DisplayFlex)))
	}
	eng.Mount(root)
	eng.Flush()
	b.ReportAllocs()
	for b.Loop() {
		eng.Flush()
	}
}
