package preview

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"syscall"

	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/kitex"
)

func Run(name string, width, height float32, component kitex.Node) {
	out := flag.String("out", "", "write the frame as a standalone SVG")
	headless := flag.Bool("headless", false, "print a single frame without opening a window")
	port := flag.Int("pprof-port", 0, "serve heap and allocs profiles on 127.0.0.1 (0 disables)")
	flag.Parse()
	server, err := startProfiler(*port)
	if err != nil {
		log.Fatal(err)
	}
	if server != nil {
		defer server.Close()
	}
	if !*headless && *out == "" {
		cfg := gfx.WindowConfig{Title: name, Width: width, Height: height + devToolsRibbonHeight()}
		err := runWindow(cfg, component)
		switch {
		case err == nil:
			return
		case unsupportedPlatform(err):
			log.Print("Native windows are not supported on this platform; " +
				"rendering a headless frame.")
		default:
			log.Fatal(err)
		}
	}
	if err := render(name, width, height, component, *out); err != nil {
		log.Fatal(err)
	}
}

func runWindow(cfg gfx.WindowConfig, component kitex.Node) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	b, err := newBackend()
	if err != nil {
		return err
	}
	app, err := gfx.New(b, gfx.AppConfig{})
	if err != nil {
		_ = b.Close()
		return err
	}
	w := app.CreateWindow(cfg)
	app.OnStart(func(ctx context.Context) error {
		_, err := w.Open().Await(ctx)
		return err
	})

	rootNode := component
	if addr, ok := installDevTools(w); ok {
		rootNode = wrapWithRibbon(component, addr)
	}
	ui.CreateRoot(w.Body()).Render(rootNode)

	return app.Run(ctx)
}

func startProfiler(port int) (*http.Server, error) {
	if port == 0 {
		return nil, nil
	}
	if port < 0 || port > 65535 {
		return nil, fmt.Errorf("-pprof-port must be between 0 and 65535, got %d", port)
	}
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	listener, err := net.Listen("tcp4", addr)
	if err != nil {
		return nil, fmt.Errorf("-pprof-port: %w", err)
	}
	mux := http.NewServeMux()
	for _, name := range []string{"heap", "allocs"} {
		handler := pprof.Handler(name)
		mux.HandleFunc("/debug/pprof/"+name, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				w.Header().Set("Allow", http.MethodGet)
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			handler.ServeHTTP(w, r)
		})
	}
	server := &http.Server{Addr: addr, Handler: mux}
	serve := func(context.Context) error { return server.Serve(listener) }
	promise.Go(context.Background(), serve).Catch(func(err error) {
		if !errors.Is(err, http.ErrServerClosed) {
			log.Printf("preview profiler: %v", err)
		}
	})
	return server, nil
}

func render(name string, width, height float32, component kitex.Node, path string) error {
	recorder := new(gfxtest.Recorder)
	engine := offscreen.New(offscreen.Config{
		Width:       width,
		Height:      height,
		ScaleFactor: 2,
		Frames:      recorder,
	})
	defer engine.Close()
	ui.CreateRoot(engine.Document().Body()).Render(component)
	engine.Flush()
	if err := engine.Err(); err != nil {
		return err
	}
	frame := recorder.LastScene()
	fmt.Printf(
		"%s: %.0f × %.0f px, %d glyphs, %d drawing commands\n",
		name, width, height, len(frame.Glyphs), frame.CommandCount,
	)
	if path == "" {
		return nil
	}
	return os.WriteFile(path, []byte(recorder.DumpSVG()), 0644)
}
