package server

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Akaiko1/magicrooms/internal/catalog"
)

func start(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	cat, err := catalog.Load("../../catalog")
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	server := httptest.NewServer(New(cat, out, slog.New(slog.NewTextHandler(io.Discard, nil))).Handler())
	t.Cleanup(server.Close)
	return server, out
}

func post(t *testing.T, server *httptest.Server, path string, body any) (int, []byte) {
	t.Helper()
	data, _ := json.Marshal(body)
	response, err := http.Post(server.URL+path, "application/json", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	reply, _ := io.ReadAll(response.Body)
	return response.StatusCode, reply
}

// The page's path through the API: a new plan, a hand edit built, the model, the cloud, the files saved
// and served; wrong requests refused with what is wrong.
func TestAPI(t *testing.T) {
	server, out := start(t)
	status, reply := post(t, server, "/api/new", map[string]string{"shape": "rectangle"})
	if status != http.StatusOK {
		t.Fatalf("new: %d %s", status, reply)
	}
	var result struct {
		Spec       map[string]any `json:"spec"`
		Plan       string         `json:"plan"`
		Elevations []any          `json:"elevations"`
	}
	if err := json.Unmarshal(reply, &result); err != nil || !strings.HasPrefix(result.Plan, "<svg") || len(result.Elevations) != 4 {
		t.Fatalf("new: %v, %d elevations", err, len(result.Elevations))
	}
	spec := result.Spec
	spec["name"] = "test kitchen"
	for _, path := range []string{"/api/build", "/api/model", "/api/arrange"} {
		if status, reply := post(t, server, path, spec); status != http.StatusOK {
			t.Errorf("%s: %d %s", path, status, reply)
		}
	}
	if status, reply := post(t, server, "/api/cloud", map[string]any{"spec": spec, "spacing": 0.03}); status != http.StatusOK || len(reply) < 1000 {
		t.Errorf("cloud: %d, %d bytes", status, len(reply))
	}
	status, reply = post(t, server, "/api/save", map[string]any{"spec": spec, "formats": []string{"json", "glb", "svg"}})
	if status != http.StatusOK {
		t.Fatalf("save: %d %s", status, reply)
	}
	var saved struct {
		Files []struct{ Name, URL string } `json:"files"`
	}
	_ = json.Unmarshal(reply, &saved)
	if len(saved.Files) != 2+4+1 {
		t.Errorf("saved %d files: %+v", len(saved.Files), saved.Files)
	}
	if _, err := os.Stat(filepath.Join(out, "test kitchen", "test kitchen.glb")); err != nil {
		t.Error(err)
	}
	for _, file := range saved.Files {
		response, err := http.Get(server.URL + strings.ReplaceAll(file.URL, " ", "%20"))
		if err != nil || response.StatusCode != http.StatusOK {
			t.Errorf("%s is not served: %v", file.URL, err)
		}
		response.Body.Close()
	}
	for _, example := range []struct {
		name, path string
		body       any
		want       string
	}{
		{"an unknown field", "/api/build", map[string]any{"name": "k", "colour": "red"}, "unknown field"},
		{"a wall the room lacks", "/api/build", with(spec, func(s map[string]any) {
			s["room"].(map[string]any)["openings"].([]any)[0].(map[string]any)["wall"] = 7
		}), "room.openings[0].wall is 7"},
		{"a spacing too fine", "/api/cloud", map[string]any{"spec": spec, "spacing": 0.0001}, "spacing"},
		{"no format", "/api/save", map[string]any{"spec": spec}, "no format"},
		{"a name that is a path", "/api/save", map[string]any{"spec": with(spec, func(s map[string]any) { s["name"] = "../escape" }), "formats": []string{"json"}}, "a name for the files"},
		{"a name that is the folder above", "/api/save", map[string]any{"spec": with(spec, func(s map[string]any) { s["name"] = ".." }), "formats": []string{"json"}}, "a name for the files"},
	} {
		status, reply := post(t, server, example.path, example.body)
		if status != http.StatusBadRequest || !strings.Contains(string(reply), example.want) {
			t.Errorf("%s: %d %s, want %q", example.name, status, reply, example.want)
		}
	}
	// Files outside the output and the textures' folders are not served.
	for _, path := range []string{"/files/../go.mod", "/textures/../kitchen.yaml", "/textures/%2e%2e/kitchen.yaml"} {
		response, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if response.StatusCode == http.StatusOK && (strings.Contains(string(body), "module kitchenplanner") || strings.Contains(string(body), "rules:")) {
			t.Errorf("%s served a file outside its folder", path)
		}
	}
}

func with(spec map[string]any, change func(map[string]any)) map[string]any {
	data, _ := json.Marshal(spec)
	var copied map[string]any
	_ = json.Unmarshal(data, &copied)
	change(copied)
	return copied
}
