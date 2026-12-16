package devtools

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/internal/gfx/host"
)

func TestInstallWindows(t *testing.T) {
	first := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 300, Height: 200},
	})
	second := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 300, Height: 200},
	})
	windows := map[string]gfx.Window{"Main": first.Window, "Other": second.Window}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	targets, err := InstallWindows(ctx, windows, Options{ServerAddr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	if targets["Main"] == nil || targets["Other"] == nil || targets["Main"] == targets["Other"] {
		t.Fatal("expected two distinct inspectors")
	}
	addr := targets["Main"].ServerAddr()
	if addr == "" || addr != targets["Other"].ServerAddr() {
		t.Fatal("inspectors did not share a listener")
	}
	resp, err := http.Get("http://" + addr + "/targets")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var routes []targetRoute
	if err := json.NewDecoder(resp.Body).Decode(&routes); err != nil {
		t.Fatal(err)
	}
	if len(routes) != 2 || routes[0].Name != "Main" || routes[1].Name != "Other" {
		t.Fatalf("targets: %v", routes)
	}
	for _, route := range routes {
		t.Run(route.Name, func(t *testing.T) {
			page, err := http.Get("http://" + addr + route.Path)
			if err != nil {
				t.Fatal(err)
			}
			defer page.Body.Close()
			if page.StatusCode != http.StatusOK || page.Request.URL.Path != route.Path {
				t.Errorf("dashboard: %s %s", page.Status, page.Request.URL.Path)
			}
		})
	}
}

func TestTargetHub(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var opened string
		hub := &targetHub{ctx: t.Context(), open: func(_ context.Context, url string) {
			opened = url
		}}
		first := gfxtest.New(t, gfxtest.Config{
			Offscreen: offscreen.Config{Width: 300, Height: 200},
		})
		second := gfxtest.New(t, gfxtest.Config{
			Offscreen: offscreen.Config{Width: 300, Height: 200},
		})
		popup := gfxtest.New(t, gfxtest.Config{
			Offscreen: offscreen.Config{Width: 200, Height: 100},
		})
		resolve := func(env *gfxtest.Environment) *host.Window {
			t.Helper()
			eng, err := windowHost(env.Window)
			if err != nil {
				t.Fatal(err)
			}
			return eng
		}
		hub.attach("Main", resolve(first))
		hub.attach("Other", resolve(second))
		first.Window.InspectPopup(resolve(popup))
		if len(hub.routes) != 3 {
			t.Fatalf("got %d targets, want 3", len(hub.routes))
		}
		for i, env := range []*gfxtest.Environment{first, second, popup} {
			env.Window.SendKey(key.Key{Code: key.KeyF12})
			if opened != hub.routes[i].Path {
				t.Errorf("F12 opened %q, want %q", opened, hub.routes[i].Path)
			}
		}
		popup.Close()
		if len(hub.routes) != 2 {
			t.Fatalf("targets after popup close: %v", hub.routes)
		}
		request := func(path string) <-chan *httptest.ResponseRecorder {
			reply := make(chan *httptest.ResponseRecorder, 1)
			body := strings.NewReader(`{"enabled":true}`)
			r := httptest.NewRequest(http.MethodPost, path+"debug/xray", body)
			go func() {
				w := httptest.NewRecorder()
				hub.ServeHTTP(w, r)
				reply <- w
			}()
			synctest.Wait()
			return reply
		}
		pending := request(hub.routes[0].Path)
		other := request(hub.routes[1].Path)
		second.Flush()
		synctest.Wait()
		if len(other) != 1 || len(pending) != 0 {
			t.Fatal("second window did not respond independently")
		}
		if (<-other).Code != http.StatusOK || !second.Window.DebugXRay() {
			t.Error("second window did not apply the request")
		}
		<-time.After(inspectionTimeout)
		synctest.Wait()
		if len(pending) != 1 {
			t.Fatal("blocked window did not time out")
		}
		blocked := <-pending
		if blocked.Code != http.StatusGatewayTimeout ||
			strings.TrimSpace(blocked.Body.String()) != "not responding" {
			t.Errorf("blocked: %d %s", blocked.Code, blocked.Body)
		}
		first.Flush()
		if first.Window.DebugXRay() {
			t.Error("expired request applied after the first window resumed")
		}
	})
}
