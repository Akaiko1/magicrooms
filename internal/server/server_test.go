package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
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
// and served, the plan's file made for Save As as a save writes it, which opens as it was; wrong requests
// refused with what is wrong.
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
	spec["name"] = "kitchen #1, 50% done"
	// What a plan file keeps that a plan as it comes has not: the other corner, arches flat and round, a shelf hung, a
	// unit set free of the walls, an L-shaped corner unit, an L-shaped bar counter of its own sizes on no legs (0, not
	// its model's), which the documents list.
	spec["measure_from"] = "right"
	room := spec["room"].(map[string]any)
	room["openings"] = append(room["openings"].([]any),
		map[string]any{"kind": "arch", "wall": 2, "offset": 0.2, "width": 0.9, "height": 2.0, "sill": 0, "rise": 0},
		map[string]any{"kind": "arch", "wall": 2, "offset": 1.4, "width": 0.9, "height": 2.0, "sill": 0, "rise": 0.45})
	run := spec["runs"].([]any)[0].(map[string]any)
	run["modules"] = append(run["modules"].([]any), map[string]any{"kind": "wall_shelf", "width": 0.6, "at": 0, "bottom": 2.0})
	spec["runs"] = append(spec["runs"].([]any),
		map[string]any{"wall": -1, "origin": map[string]any{"x": 1.2, "y": 1.6}, "angle": 30.0, "free": true, "modules": []any{map[string]any{"kind": "drawers", "width": 0.6, "at": 0}}},
		map[string]any{"wall": 3, "modules": []any{map[string]any{"kind": "corner_l", "width": 0.9, "at": 0}}})
	bar := map[string]any{"kind": "bar", "model": "bar_l_160", "x": 2.4, "y": 1.2, "angle": 0.0, "height": 1.1, "side": 1.4, "legs": 0, "leg": "post"}
	spec["items"] = append(spec["items"].([]any), bar)
	for _, path := range []string{"/api/build", "/api/model", "/api/arrange"} {
		if status, reply := post(t, server, path, spec); status != http.StatusOK {
			t.Errorf("%s: %d %s", path, status, reply)
		}
	}
	if status, reply := post(t, server, "/api/cloud", map[string]any{"spec": spec, "spacing": 0.03}); status != http.StatusOK || len(reply) < 1000 {
		t.Errorf("cloud: %d, %d bytes", status, len(reply))
	}
	status, reply = post(t, server, "/api/save", map[string]any{"spec": spec, "formats": []string{"json", "pdf", "glb", "svg"}})
	if status != http.StatusOK {
		t.Fatalf("save: %d %s", status, reply)
	}
	var saved struct {
		Files []struct{ Name, URL string } `json:"files"`
	}
	_ = json.Unmarshal(reply, &saved)
	if len(saved.Files) != 2+3+4+1 { // json and glb, the three documents, the four walls' drawings and the plan's
		t.Errorf("saved %d files: %+v", len(saved.Files), saved.Files)
	}
	for _, name := range []string{"kitchen #1, 50% done.glb", "kitchen #1, 50% done_specification.pdf"} {
		if _, err := os.Stat(filepath.Join(out, "kitchen #1, 50% done", name)); err != nil {
			t.Error(err)
		}
	}
	for _, file := range saved.Files {
		response, err := http.Get(server.URL + file.URL)
		if err != nil || response.StatusCode != http.StatusOK {
			t.Errorf("%s is not served: %v", file.URL, err)
		}
		response.Body.Close()
	}
	written, err := os.ReadFile(filepath.Join(out, "kitchen #1, 50% done", "kitchen #1, 50% done.kitchen.json"))
	if err != nil {
		t.Fatal(err)
	}
	if status, file := post(t, server, "/api/file", spec); status != http.StatusOK || !bytes.Equal(file, written) {
		t.Errorf("file: %d, %d bytes where a save writes %d", status, len(file), len(written))
	}
	status, reply = post(t, server, "/api/open", json.RawMessage(written))
	var opened struct {
		Spec map[string]any `json:"spec"`
	}
	if err := json.Unmarshal(reply, &opened); status != http.StatusOK || err != nil {
		t.Fatalf("open: %d %v %s", status, err, reply)
	}
	openings := opened.Spec["room"].(map[string]any)["openings"].([]any)
	rises := []any{openings[len(openings)-2].(map[string]any)["rise"], openings[len(openings)-1].(map[string]any)["rise"]}
	modules := opened.Spec["runs"].([]any)[0].(map[string]any)["modules"].([]any)
	runs := opened.Spec["runs"].([]any)
	free, corner := runs[len(runs)-2].(map[string]any), runs[len(runs)-1].(map[string]any)["modules"].([]any)[0].(map[string]any)
	items := opened.Spec["items"].([]any)
	counter := items[len(items)-1].(map[string]any)
	if shelf := modules[len(modules)-1].(map[string]any); opened.Spec["measure_from"] != "right" || rises[0] != nil || rises[1] != 0.45 || shelf["bottom"] != 2.0 || free["free"] != true || corner["kind"] != "corner_l" ||
		counter["legs"] != 0.0 || counter["height"] != 1.1 || counter["side"] != 1.4 || counter["leg"] != "post" {
		t.Errorf("opened measured from %v, arches rising %v, the shelf %v, the free run %v, the corner unit %v, the bar counter %v", opened.Spec["measure_from"], rises, shelf, free, corner, counter)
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
	// A texture is served recoloured by its id and a colour, nothing else is.
	plain, err := os.ReadFile("../../catalog/textures/floor/floor_oak_planks.jpg")
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]int{"/tinted/3a5a8c/floor_oak_planks": 200, "/tinted/3a5a8/floor_oak_planks": 404, "/tinted/3a5a8c/floor_lava": 404, "/tinted/3a5a8c/..%2fkitchen.yaml": 404} {
		response, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		if response.StatusCode != want || want == http.StatusOK && response.Header.Get("Content-Type") != "image/jpeg" {
			t.Errorf("%s: %d %s, want %d", path, response.StatusCode, response.Header.Get("Content-Type"), want)
		}
		if want == http.StatusOK && bytes.Equal(body, plain) {
			t.Errorf("%s: the texture as it was", path)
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
		if response.StatusCode == http.StatusOK && (strings.Contains(string(body), "module github.com/") || strings.Contains(string(body), "rules:")) {
			t.Errorf("%s served a file outside its folder", path)
		}
	}
}

// Every kind of room goes the page's way through the API in the shape it comes in and in one of its own: a corner moved, a
// thing of its tray put in, its files saved, the plan's named after the room and opening as it was.
func TestRooms(t *testing.T) {
	server, out := start(t)
	type reply struct {
		Spec   map[string]any `json:"spec"`
		Checks []struct{ Severity, Message string }
	}
	ask := func(path string, body any) (got reply) {
		t.Helper()
		status, data := post(t, server, path, body)
		if err := json.Unmarshal(data, &got); err != nil || status != http.StatusOK {
			t.Fatalf("%s: %d %.300s", path, status, data)
		}
		return got
	}
	for space, thing := range map[string]string{"kitchen": "", "bathroom": "plant", "living_room": "pouf", "bedroom": "plant"} {
		for _, shape := range []string{"rectangle", catalog.ShapeCustom} {
			name := space + " " + shape
			spec := ask("/api/new", map[string]string{"space": space, "shape": shape}).Spec
			if shape == catalog.ShapeCustom {
				var was map[string]any
				spec = with(spec, func(s map[string]any) { was = with(s, func(map[string]any) {})["room"].(map[string]any) })
				corner := spec["room"].(map[string]any)["outline"].([]any)[2].(map[string]any)
				corner["x"], corner["y"] = corner["x"].(float64)+0.7, corner["y"].(float64)+0.4
				spec = ask("/api/refit", map[string]any{"spec": spec, "was": was, "arrange": true}).Spec
			}
			body := map[string]any{"near": -1, "spec": with(spec, func(s map[string]any) {
				if thing != "" {
					s["items"] = append(s["items"].([]any), map[string]any{"kind": "piece", "model": thing, "x": 0, "y": 0, "angle": 0})
				}
			})}
			if thing == "" { // a kitchen's furniture is not of that kind
				if status, data := post(t, server, "/api/place", body); status != http.StatusBadRequest {
					t.Errorf("%s: placed nothing: %d %.200s", name, status, data)
				}
			} else {
				placed := ask("/api/place", body)
				for _, check := range placed.Checks {
					if check.Severity == "error" {
						t.Errorf("%s: %s", name, check.Message)
					}
				}
				spec = placed.Spec
			}
			spec["name"] = name
			ask("/api/model", spec)
			ask("/api/save", map[string]any{"spec": spec, "formats": []string{"json", "pdf", "svg", "glb"}})
			folder := name // a room that is no kitchen has its own, beside a kitchen's of its name
			if space != "kitchen" {
				folder += "." + space
			}
			file, err := os.ReadFile(filepath.Join(out, folder, name+"."+space+".json"))
			if err != nil {
				t.Error(err)
				continue
			}
			opened := ask("/api/open", json.RawMessage(file)).Spec
			if missing := lacks(opened, spec, "") + lacks(spec, opened, ""); missing != "" {
				t.Errorf("%s: opened again otherwise: %s", name, missing)
			}
		}
	}
}

// TestOldPlans: a plan file of an earlier version opens as it was saved, with what is wrong in it as issues of the plan
// and what its version did not write filled in, and one that says something wrong is refused; session.test.mjs works on
// them.
func TestOldPlans(t *testing.T) {
	server, _ := start(t)
	saved := func(file string) map[string]any {
		data, err := os.ReadFile(filepath.Join("testdata", "saves", file+".kitchen.json"))
		var spec map[string]any
		if err == nil {
			err = json.Unmarshal(data, &spec)
		}
		if err != nil {
			t.Fatal(err)
		}
		return spec
	}
	var fresh struct {
		Spec struct{ Finishes map[string]any }
	}
	if status, reply := post(t, server, "/api/new", map[string]string{"shape": "rectangle"}); status != http.StatusOK || json.Unmarshal(reply, &fresh) != nil {
		t.Fatalf("new: %d %s", status, reply)
	}
	for file, want := range map[string]struct {
		issues []string
		now    string // what of the plan its version wrote another way
	}{
		"0.1.0-tangled":  {issues: []string{"The cut-out does not fit the room", "The table stands outside the room"}},
		"0.1.0-openings": {issues: []string{"Door 4071 mm from the left of wall F has no height"}},
		"before-0.1.0": {now: `{"space": "kitchen", "appliances": null,
			"runs": [{"wall": 0, "modules": [{"kind": "fridge", "width": 0.7, "at": 0.1, "model": "free_70"}, {"kind": "drawers", "width": 0.6, "at": 0.8},
				{"kind": "sink", "width": 0.6, "at": 1.4, "model": "single_60"}, {"kind": "dishwasher", "width": 0.6, "at": 2, "model": "built_in_60"},
				{"kind": "cooking_oven", "width": 0.6, "at": 2.6, "model": "gas_60"}]}],
			"items": [{"kind": "dining", "x": 1.4, "y": 2, "angle": 0, "model": "table_80"}]}`},
	} {
		was := saved(file)
		status, reply := post(t, server, "/api/open", was)
		var opened struct {
			Spec map[string]any `json:"spec"`
		}
		if err := json.Unmarshal(reply, &opened); err != nil || status != http.StatusOK {
			t.Errorf("%s: %d %.200s", file, status, reply)
			continue
		}
		if want.now != "" {
			if err := json.Unmarshal([]byte(want.now), &was); err != nil {
				t.Fatal(err)
			}
			for surface, finish := range fresh.Spec.Finishes {
				if finishes := was["finishes"].(map[string]any); finishes[surface] == nil {
					finishes[surface] = finish
				}
			}
		}
		if finishes := was["finishes"].(map[string]any); finishes["panels"] == nil { // a bar's end panels, as its worktop then
			finishes["panels"] = finishes["worktop"]
		}
		for what, missing := range map[string]string{"without its": lacks(opened.Spec, was, ""), "with another": lacks(was, opened.Spec, "")} {
			if missing != "" {
				t.Errorf("%s: opened %s %s", file, what, missing)
			}
		}
		for _, issue := range want.issues {
			if !strings.Contains(string(reply), issue) {
				t.Errorf("%s: no issue %q", file, issue)
			}
		}
		if status, reply := post(t, server, "/api/model", opened.Spec); status != http.StatusOK {
			t.Errorf("%s: model: %d %s", file, status, reply)
		}
	}
	for want, change := range map[string]func(map[string]any){
		"finishes":             func(s map[string]any) { s["finishes"] = "oak" },
		"model":                func(s map[string]any) { s["items"].([]any)[0].(map[string]any)["model"] = 7 },
		`unknown field \"from`: func(s map[string]any) { s["runs"].([]any)[0].(map[string]any)["from"] = "0.1" },
		`unknown field \"appl`: func(s map[string]any) { s["appliances"].(map[string]any)["hob"] = 60 },
		`unknown field \"deph`: func(s map[string]any) {
			s["runs"].([]any)[0].(map[string]any)["modules"].([]any)[0].(map[string]any)["deph"] = 0.73
		},
	} {
		status, reply := post(t, server, "/api/open", with(saved("before-0.1.0"), change))
		if status != http.StatusBadRequest || !strings.Contains(string(reply), want) {
			t.Errorf("opened with a wrong %s: %d %.200s", want, status, reply)
		}
	}
}

// lacks is the first place where a JSON value does not have all another has, a null being nothing, "" for none.
func lacks(is, was any, at string) string {
	switch was := was.(type) {
	case map[string]any:
		object, _ := is.(map[string]any)
		for key, value := range was {
			if found := lacks(object[key], value, at+"."+key); found != "" {
				return found
			}
		}
	case []any:
		list, _ := is.([]any)
		if len(list) != len(was) {
			return at
		}
		for i, value := range was {
			if found := lacks(list[i], value, fmt.Sprintf("%s[%d]", at, i)); found != "" {
				return found
			}
		}
	case float64:
		if number, ok := is.(float64); !ok || math.Abs(number-was) > 1e-9 {
			return at
		}
	default:
		if is != was {
			return at
		}
	}
	return ""
}

func with(spec map[string]any, change func(map[string]any)) map[string]any {
	data, _ := json.Marshal(spec)
	var copied map[string]any
	_ = json.Unmarshal(data, &copied)
	change(copied)
	return copied
}
