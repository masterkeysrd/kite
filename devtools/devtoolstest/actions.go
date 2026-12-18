package devtoolstest

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/devtools/kdp"
)

// Actions connects a test to a plugin through the real KDP endpoint.
func Actions(t *testing.T, mux http.Handler, id string) func(string, any, int) {
	t.Helper()

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	client, err := kdp.Dial(t.Context(), "ws"+strings.TrimPrefix(server.URL, "http")+"/kdp")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)

	return func(action string, params any, code int) {
		t.Helper()

		data, err := json.Marshal(params)
		if err != nil {
			t.Fatal(err)
		}

		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		result, err := client.ExtensionsAction(ctx, kdp.ExtensionsActionParams{
			ID:     id,
			Action: action,
			Params: data,
		})
		if code == 0 {
			if err != nil || !result.OK {
				t.Fatalf("%s: result=%+v error=%v", action, result, err)
			}

			return
		}

		var failure *kdp.Error
		if result.OK || !errors.As(err, &failure) || failure.Code != code || failure.Message == "" {
			t.Fatalf("%s: expected error %d, got %+v, %v", action, code, result, err)
		}
	}
}
