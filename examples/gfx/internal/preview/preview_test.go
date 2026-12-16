package preview

import (
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
	"github.com/masterkeysrd/kite/kitex"
)

func TestProfilerPort(t *testing.T) {
	if server, err := startProfiler(0); server != nil || err != nil {
		t.Fatalf("disabled: server=%v err=%v", server, err)
	}
	for _, port := range []int{-1, 65536} {
		if _, err := startProfiler(port); err == nil ||
			!strings.Contains(err.Error(), "-pprof-port") {
			t.Errorf("port %d: got %v, want flag error", port, err)
		}
	}
}

func TestProfilerServer(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	port := listener.Addr().(*net.TCPAddr).Port
	if server, err := startProfiler(port); err == nil {
		server.Close()
		t.Error("unexpectedly bound occupied port")
	} else if !strings.Contains(err.Error(), addr) {
		t.Errorf("bind error %q does not include %s", err, addr)
	}
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	server, err := startProfiler(port)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close() })
	if server.Addr != addr {
		t.Fatalf("bound address %s, want %s", server.Addr, addr)
	}
	client := &http.Client{Timeout: 5 * time.Second}
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{"GET", "heap?gc=1", 200},
		{"GET", "allocs?seconds=1", 200},
		{"GET", "", 404},
		{"GET", "profile", 404},
		{"GET", "goroutine", 404},
		{"POST", "heap", 405},
		{"HEAD", "allocs", 405},
	} {
		req, err := http.NewRequest(tc.method, "http://"+addr+"/debug/pprof/"+tc.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != tc.want {
			t.Errorf("%s %s: status %d, want %d", tc.method, tc.path, resp.StatusCode, tc.want)
		}
	}
	if err := server.Close(); err != nil {
		t.Fatal(err)
	}
	if conn, err := net.DialTimeout("tcp4", addr, time.Second); err == nil {
		conn.Close()
		t.Error("listener remained open after shutdown")
	}
}

func TestDevToolsRibbonRendersShortcuts(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 640, Height: 300},
	})
	uitest.Mount(t, env, wrapWithRibbon(
		ui.Box(ui.BoxProps{ID: "demo-body"}, kitex.Text("Hello")),
		"127.0.0.1:8080",
	))
	env.Flush()

	ribbon := env.GetNodeByID("kite-devtools-ribbon")
	if ribbon == nil {
		t.Fatal("missing kite-devtools-ribbon element")
	}
	got := ribbon.TextContent()
	for _, want := range []string{
		"F12", "Ctrl+D", "Ctrl+G", "Ctrl+Shift+C", "http://127.0.0.1:8080",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("ribbon text %q missing %q", got, want)
		}
	}
}
