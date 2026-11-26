// Command magicrooms plans rooms (kitchens for now): a web interface to put a kitchen together in a room,
// and the files of a plan.
//
//	magicrooms serve [-addr 127.0.0.1:8095] [-open=false] [-catalog catalog] [-out output]
//	magicrooms new   -shape rectangle [-layout l] [-name kitchen] [-catalog catalog] [-out output]
//	magicrooms save  -plan output/kitchen/kitchen.kitchen.json [-formats glb,svg,ply] [-spacing 10] [-catalog catalog] [-out output]
//	magicrooms catalog [-catalog catalog]
//
// The catalog and output folders default to the planner's own, wherever it is started from, so the
// binary also runs by a double click.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Akaiko1/magicrooms/internal/catalog"
	"github.com/Akaiko1/magicrooms/internal/plan"
	"github.com/Akaiko1/magicrooms/internal/server"
)

// version is the release this binary is: a release build sets it from its tag (-ldflags -X main.version=…).
var version = "dev"

const usage = `magicrooms plans rooms: kitchens for now.

  magicrooms serve     the web interface (the default)
  magicrooms new       an arranged plan of a room shape, saved with its files
  magicrooms save      the files of a plan file: 3D model, drawings, point cloud
  magicrooms catalog   check the catalog folder and list it
  magicrooms version   the release it is

Flags of a command: magicrooms <command> -h
`

func main() {
	command, args := "serve", os.Args[1:]
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command, args = args[0], args[1:]
	}
	commands := map[string]func([]string) error{"serve": serve, "new": newPlan, "save": save, "catalog": checkCatalog,
		"version": func([]string) error { fmt.Println(version); return nil }}
	run, ok := commands[command]
	if !ok {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err := run(args); err != nil {
		fmt.Fprintln(os.Stderr, "magicrooms:", err)
		os.Exit(1)
	}
}

// flags is a command's flag set with its catalog and output folders, which default to the planner's own.
func flags(name string) (*flag.FlagSet, *string, *string) {
	catDir, out := "catalog", "output"
	executable, _ := os.Executable()
	cwd, _ := os.Getwd()
	if folder := plannerFolder(executable, cwd); folder != "" {
		catDir, out = filepath.Join(folder, "catalog"), filepath.Join(folder, "output")
	}
	fs := flag.NewFlagSet("magicrooms "+name, flag.ExitOnError)
	return fs, fs.String("catalog", catDir, "catalog folder"), fs.String("out", out, "folder plans are saved to")
}

// plannerFolder is the folder holding the planner's catalog: the binary's folder or the one above it
// (bin/magicrooms), whatever folder it is started from, else the current folder, as go run builds the
// binary elsewhere. It is "" when none of them holds a catalog.
func plannerFolder(executable, cwd string) string {
	var places []string
	if resolved, err := filepath.EvalSymlinks(executable); executable != "" && err == nil {
		places = append(places, filepath.Dir(resolved), filepath.Dir(filepath.Dir(resolved)))
	}
	if cwd != "" {
		places = append(places, cwd)
	}
	for _, place := range places {
		if _, err := os.Stat(filepath.Join(place, "catalog", catalog.ClassesFile)); err == nil {
			return place
		}
	}
	return ""
}

// loadCatalog loads a catalog folder and, when it is missing, says where the planner looks for it.
func loadCatalog(dir string) (*catalog.Catalog, error) {
	cat, err := catalog.Load(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%w\nthe planner looks for its catalog folder beside its binary, one folder up from it and in the current folder; name it with -catalog", err)
	}
	return cat, err
}

func serve(args []string) error {
	fs, catDir, out := flags("serve")
	addr := fs.String("addr", "127.0.0.1:8095", "address to listen on")
	open := fs.Bool("open", true, "open the planner in the browser; -open=false keeps it closed")
	_ = fs.Parse(args)
	cat, err := loadCatalog(*catDir)
	if err != nil {
		return err
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		if url := "http://" + *addr; answers(url) {
			fmt.Printf("Magic Rooms is already running: %s\n", url)
			if *open {
				browse(url)
			}
			return nil
		}
		return err
	}
	url := fmt.Sprintf("http://%s", listener.Addr())
	fmt.Printf("Magic Rooms %s: %s\nplans are saved to %s\nto stop it, press Ctrl+C or close this window\n", version, url, *out)
	if *open {
		browse(url)
	}
	return http.Serve(listener, server.New(cat, *out, log).Handler())
}

// answers tells whether a planner already serves its catalog at url.
func answers(url string) bool {
	client := http.Client{Timeout: 2 * time.Second}
	response, err := client.Get(url + "/api/catalog")
	if err != nil {
		return false
	}
	response.Body.Close()
	return response.StatusCode == http.StatusOK
}

func browse(url string) {
	opener := map[string]string{"darwin": "open", "windows": "explorer"}[runtime.GOOS]
	if opener == "" {
		opener = "xdg-open"
	}
	if err := exec.Command(opener, url).Start(); err != nil {
		fmt.Fprintf(os.Stderr, "magicrooms: could not open the browser (%v); open %s\n", err, url)
	}
}

func newPlan(args []string) error {
	fs, catDir, out := flags("new")
	shape := fs.String("shape", "rectangle", "room shape (kitchen catalog lists them)")
	layout := fs.String("layout", plan.LayoutL, "layout: "+strings.Join(plan.Layouts, ", "))
	name := fs.String("name", "kitchen", "name of the plan and its files")
	formats := fs.String("formats", "json,glb,svg", "files to write: "+strings.Join(server.Formats, ", "))
	spacing := fs.String("spacing", "10", "point spacing of a cloud, mm")
	_ = fs.Parse(args)
	cat, err := loadCatalog(*catDir)
	if err != nil {
		return err
	}
	spec, err := plan.NewSpec(cat, *shape)
	if err != nil {
		return err
	}
	spec.Name, spec.Layout = *name, *layout
	if err := spec.Check(cat); err != nil {
		return err
	}
	for _, note := range plan.Arrange(cat, spec) {
		fmt.Println("note:", note)
	}
	return write(cat, spec, *out, *formats, *spacing)
}

func save(args []string) error {
	fs, catDir, out := flags("save")
	planFile := fs.String("plan", "", "plan file (.kitchen.json)")
	formats := fs.String("formats", "glb,svg", "files to write: "+strings.Join(server.Formats, ", "))
	spacing := fs.String("spacing", "10", "point spacing of a cloud, mm")
	_ = fs.Parse(args)
	if *planFile == "" {
		return errors.New("-plan is required")
	}
	cat, err := loadCatalog(*catDir)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(*planFile)
	if err != nil {
		return err
	}
	var spec plan.Spec
	if err := json.Unmarshal(data, &spec); err != nil {
		return fmt.Errorf("%s: %w", *planFile, err)
	}
	if err := spec.Check(cat); err != nil {
		return fmt.Errorf("%s: %w", *planFile, err)
	}
	return write(cat, &spec, *out, *formats, *spacing)
}

func write(cat *catalog.Catalog, spec *plan.Spec, out, formats, spacingMM string) error {
	spacing, err := server.Spacing(spacingMM)
	if err != nil {
		return err
	}
	files, err := server.Save(cat, spec, out, strings.Split(formats, ","), spacing)
	for _, file := range files {
		fmt.Println(file)
	}
	if err != nil {
		return err
	}
	a := plan.Analyse(cat, spec)
	for _, check := range a.Checks {
		fmt.Printf("%s: %s\n", check.Severity, check.Message)
	}
	return nil
}

func checkCatalog(args []string) error {
	fs, catDir, _ := flags("catalog")
	_ = fs.Parse(args)
	cat, err := loadCatalog(*catDir)
	if err != nil {
		return err
	}
	fmt.Printf("%-11s %d\n", "classes", len(cat.Classes))
	fmt.Printf("%-11s %d\n", "modules", len(cat.Modules))
	for _, kind := range catalog.ApplianceKinds {
		fmt.Printf("%-11s %d options\n", kind, len(cat.Appliances.Values[kind].Options))
	}
	fmt.Printf("%-11s %d\n", "textures", len(cat.Textures))
	var shapes []string
	for _, shape := range cat.Shapes {
		shapes = append(shapes, shape.ID)
	}
	fmt.Printf("%-11s %s\n", "shapes", strings.Join(shapes, ", "))
	fmt.Printf("%-11s worktop at %.3f m, wall cabinets %.3f–%.3f m\n", "kitchen", cat.Kitchen.WorktopTop(), cat.Kitchen.WallBottom(), cat.Kitchen.TopLine())
	return nil
}
