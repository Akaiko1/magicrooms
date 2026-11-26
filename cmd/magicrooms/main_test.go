package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Akaiko1/magicrooms/internal/catalog"
)

// TestPlannerFolder: the planner finds its own folder however it is started.
func TestPlannerFolder(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "Kitchen_planner")
	elsewhere := filepath.Join(base, "home")
	stray := filepath.Join(base, "stray")
	for _, dir := range []string{filepath.Join(root, "catalog"), filepath.Join(root, "bin"), elsewhere, filepath.Join(stray, "catalog")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path string) {
		if err := os.WriteFile(path, nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "catalog", catalog.ClassesFile))
	write(filepath.Join(root, "bin", "magicrooms"))
	write(filepath.Join(root, "kitchen"))
	write(filepath.Join(elsewhere, "go-build-kitchen"))
	link := filepath.Join(elsewhere, "kitchen")
	if err := os.Symlink(filepath.Join(root, "bin", "magicrooms"), link); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, executable, cwd, want string
	}{
		{"double click: bin/kitchen started from the home folder", filepath.Join(root, "bin", "magicrooms"), elsewhere, root},
		{"started from its own bin folder", filepath.Join(root, "bin", "magicrooms"), filepath.Join(root, "bin"), root},
		{"binary beside the catalog", filepath.Join(root, "kitchen"), elsewhere, root},
		{"a link to the binary in another folder", link, elsewhere, root},
		{"go run: binary elsewhere, started in the planner's folder", filepath.Join(elsewhere, "go-build-kitchen"), root, root},
		{"binary path unknown, started in the planner's folder", "", root, root},
		{"no catalog anywhere", filepath.Join(elsewhere, "go-build-kitchen"), elsewhere, ""},
		{"a catalog folder that is not a planner's", filepath.Join(elsewhere, "go-build-kitchen"), stray, ""},
	}
	for _, c := range cases {
		if got := plannerFolder(c.executable, c.cwd); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

// TestLoadCatalogMissing: a missing catalog says where the planner looks and how to name another one.
func TestLoadCatalogMissing(t *testing.T) {
	_, err := loadCatalog(filepath.Join(t.TempDir(), "catalog"))
	if err == nil || !strings.Contains(err.Error(), "-catalog") {
		t.Fatalf("got %v, want an error that names -catalog", err)
	}
}
