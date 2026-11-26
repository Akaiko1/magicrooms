package catalog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The shipped catalog loads.
func TestShippedCatalog(t *testing.T) {
	cat, err := Load("../../catalog")
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Shapes) == 0 || len(cat.Modules) == 0 || cat.Kitchen.WorktopTop() < 0.8 {
		t.Fatalf("a catalog without shapes or modules, or a worktop at %g", cat.Kitchen.WorktopTop())
	}
}

// A wrong value is an error naming the file and the key.
func TestCatalogErrors(t *testing.T) {
	for _, example := range []struct {
		name, file, old, new, want string
	}{
		{"unknown key", KitchenFile, "plinth: 0.10", "plinth: 0.10\n  colour: red", "field colour not found"},
		{"a module of an unknown row", ModulesFile, "row: tall, front: doors,\n     widths: [0.3, 0.4", "row: side, front: doors,\n     widths: [0.3, 0.4", `modules.yaml: modules[9].row: "side" is not one of base, tall, free, wall`},
		{"an upper that is no wall module", ModulesFile, "widths: [0.3, 0.4, 0.45, 0.5, 0.6, 0.8, 0.9], upper: wall_cabinet}", "widths: [0.3, 0.4, 0.45, 0.5, 0.6, 0.8, 0.9], upper: pantry}", `modules.yaml: modules[0].upper: "pantry": none, or a module of row wall`},
		{"an appliance out of the kitchen's zones", AppliancesFile, "zone: cooling", "zone: freezing", `appliances.yaml: appliances.fridge.zone: "freezing" is not one of cooking, washing, cooling`},
		{"an arranged hood that is no hood", KitchenFile, "hood: chimney_hood      #", "hood: wall_cabinet      #", `kitchen.yaml: arrange.units.hood: "wall_cabinet": a unit of modules.yaml that holds the hood`},
		{"an arranged table that is none", KitchenFile, "table: table_120", "table: table_150", `kitchen.yaml: arrange.table: "table_150": none, or a model of dining in appliances.yaml`},
		{"chairs pushed in past their depth", KitchenFile, "  tuck: 0.35                #", "  tuck: 1.2                 #", "kitchen.yaml: chair.tuck: 1.2: a share of the chair's depth, below 1"},
		{"an edit grid of nothing", KitchenFile, "  grid: 0.05                # a dragged module", "  grid: 0                   # a dragged module", "kitchen.yaml: edit.grid: is 0: a number above 0"},
		{"a space the planner cannot plan", SpacesFile, "{id: bathroom, name: Bathroom, ready: false}", "{id: bathroom, name: Bathroom, ready: true}", "spaces.yaml: spaces[1].ready: the planner cannot plan a bathroom yet"},
		{"the kitchen missing", SpacesFile, "  - {id: kitchen, name: Kitchen, ready: true}\n", "", `spaces.yaml: spaces: the space "kitchen" is missing`},
		{"a class missing", ClassesFile, "  - {id: 21, key: chair, name: Chair, colour: \"#c79a64\"}\n", "", `the class "chair" is missing`},
		{"a hob wider than every unit that takes it", AppliancesFile, "module: 0.80, fuel: electric, zones: 4}", "module: 1.00, fuel: electric, zones: 4}", "modules.yaml: modules[3].models[1]: induction_80 takes a 1 m unit: wider than every width of cooking"},
		{"a model of another appliance", ModulesFile, "models: [single_60, single_45, double_80]", "models: [gas_60, single_45, double_80]", `modules.yaml: modules[2].models[0]: "gas_60" is not a model of sink in appliances.yaml`},
		{"a shape's size missing", RoomsFile, "      cut_offset: {label: Niche from the left, default: 0.7, min: 0.2, max: 10}\n", "", "shapes[2].params: the shape takes width, depth, cut_width, cut_depth, cut_offset"},
		{"a default colour that is not one", MaterialsFile, `default: {colour: "#e8e2d6"}`, `default: {colour: "brown"}`, `finishes.walls.default: "brown" is not a colour`},
		{"a default texture of another use", MaterialsFile, `default: {texture: floor_oak_planks}`, `default: {texture: front_walnut}`, `finishes.floor.default: the texture "front_walnut" is for front`},
		{"a door wall past the shape's", RoomsFile, "{kind: door, wall: 0, offset: 0.25}\n      - {kind: window, wall: 2", "{kind: door, wall: 4, offset: 0.25}\n      - {kind: window, wall: 2", "shapes[0].openings[0].wall: 4: the shape has walls 0 to 3"},
	} {
		dir := t.TempDir()
		textures, err := filepath.Abs("../../catalog/textures")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(textures, filepath.Join(dir, "textures")); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{ClassesFile, KitchenFile, ModulesFile, AppliancesFile, MaterialsFile, TexturesFile, RoomsFile, SpacesFile} {
			data, err := os.ReadFile(filepath.Join("../../catalog", name))
			if err != nil {
				t.Fatal(err)
			}
			text := string(data)
			if name == example.file {
				if !strings.Contains(text, example.old) {
					t.Fatalf("%s: %s lacks %q", example.name, name, example.old)
				}
				text = strings.Replace(text, example.old, example.new, 1)
			}
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), example.want) {
			t.Errorf("%s: %v, want %q", example.name, err, example.want)
		}
	}
}
