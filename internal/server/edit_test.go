package server

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The page's own rules (web/*.js) against a server: the cases are testdata/*.test.mjs, run by Node. Without
// Node the test is skipped.
func TestPageScripts(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node to run the page's scripts with")
	}
	cases, err := filepath.Glob("testdata/[a-z]*.test.mjs")
	if err != nil || len(cases) == 0 {
		t.Fatalf("no cases: %v", err)
	}
	server, _ := start(t)
	run := exec.Command(node, append([]string{"--test"}, cases...)...)
	run.Env = append(os.Environ(), "KITCHEN_SERVER="+server.URL)
	output, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	t.Logf("%s", output)
}
