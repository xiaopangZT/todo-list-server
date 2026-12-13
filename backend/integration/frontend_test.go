package integration

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"todolist/internal/testenv"
)

func TestRootServesFrontendEntry(t *testing.T) {
	srv := testenv.StartApp(t, testenv.NewDatabase(t))

	resp, body := get(t, srv, "/")

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("content-type = %q, want text/html", ct)
	}
	if !strings.Contains(body, `<div id="root">`) {
		t.Fatalf("body is not the frontend entry page:\n%s", body)
	}
}

func TestClientSideRoutesFallBackToFrontendEntry(t *testing.T) {
	srv := testenv.StartApp(t, testenv.NewDatabase(t))
	_, entry := get(t, srv, "/")

	for _, path := range []string{"/login", "/lists/42", "/some/deep/client/route"} {
		resp, body := get(t, srv, path)
		if resp.StatusCode != http.StatusOK {
			t.Errorf("GET %s: status = %d, want 200", path, resp.StatusCode)
		}
		if body != entry {
			t.Errorf("GET %s: did not return the frontend entry page", path)
		}
	}
}

func TestMissingStaticAssetIsNotFoundNotAPage(t *testing.T) {
	srv := testenv.StartApp(t, testenv.NewDatabase(t))

	resp, body := get(t, srv, "/assets/missing-file.js")

	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
	if strings.Contains(body, `<div id="root">`) {
		t.Fatal("a missing asset must not be answered with the frontend page")
	}
}

func TestUnknownAPIPathReturnsAPIError(t *testing.T) {
	srv := testenv.StartApp(t, testenv.NewDatabase(t))

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		req, _ := http.NewRequest(method, srv.URL+"/api/no-such-endpoint", nil)
		resp, err := srv.Client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var got struct {
			Error struct{ Code, Message string }
		}
		decodeErr := json.NewDecoder(resp.Body).Decode(&got)
		resp.Body.Close()

		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404", method, resp.StatusCode)
		}
		if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			t.Errorf("%s: content-type = %q, want application/json", method, ct)
		}
		if decodeErr != nil || got.Error.Code != "not_found" || got.Error.Message == "" {
			t.Errorf("%s: body is not the unified error format (err=%v, got=%+v)", method, decodeErr, got)
		}
	}
}

func TestAPIHealthIsReachableWithoutLogin(t *testing.T) {
	srv := testenv.StartApp(t, testenv.NewDatabase(t))

	resp, body := get(t, srv, "/api/health")

	if resp.StatusCode != http.StatusOK || !strings.Contains(body, `"ok"`) {
		t.Fatalf("status = %d, body = %q", resp.StatusCode, body)
	}
}
