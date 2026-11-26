package server

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The page's placing rule (web/edit.js) on the catalog and a plan as the server sends them: the cases are
// testdata/edit.test.mjs, run by Node. Without Node the test is skipped.
func TestEditScript(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node to run web/edit.js with")
	}
	server, _ := start(t)
	response, err := http.Get(server.URL + "/api/catalog")
	if err != nil {
		t.Fatal(err)
	}
	var catalog struct {
		Catalog json.RawMessage `json:"catalog"`
	}
	if err := json.NewDecoder(response.Body).Decode(&catalog); err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	status, result := post(t, server, "/api/new", map[string]string{"shape": "rectangle"})
	if status != http.StatusOK {
		t.Fatalf("new: %d %s", status, result)
	}
	fixture, _ := json.Marshal(map[string]json.RawMessage{"catalog": catalog.Catalog, "result": result})
	path := filepath.Join(t.TempDir(), "fixture.json")
	if err := os.WriteFile(path, fixture, 0o644); err != nil {
		t.Fatal(err)
	}
	run := exec.Command(node, "--test", "testdata/edit.test.mjs")
	run.Env = append(os.Environ(), "KITCHEN_FIXTURE="+path)
	output, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	t.Logf("%s", output)
}
