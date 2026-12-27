package catalog

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// The shipped catalog loads.
func TestShippedCatalog(t *testing.T) {
	cat, err := Load("../../catalog")
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Shapes) == 0 || len(cat.Modules) == 0 || cat.Kitchen.WorktopTop() < 0.8 || !cat.Bars() {
		t.Fatalf("a catalog without shapes, modules or bar counters, or a worktop at %g", cat.Kitchen.WorktopTop())
	}
	for _, space := range cat.Spaces {
		if !space.Ready || len(space.Shapes) != len(cat.Shapes) || !slices.Contains(space.Surfaces, "walls") {
			t.Errorf("the space %s: ready %v, %d shapes of %d, finished on %v", space.ID, space.Ready, len(space.Shapes), len(cat.Shapes), space.Surfaces)
		}
	}
}

// A corner unit's shape reads as modules.yaml says it, true as a blind one: as it said before there were others.
func TestCornerShape(t *testing.T) {
	for text, want := range map[string]CornerShape{"true": CornerBlind, "false": "", "blind": CornerBlind, "l": CornerL, "diagonal": CornerDiagonal} {
		var module Module
		if err := yaml.Unmarshal([]byte("corner: "+text), &module); err != nil || module.Corner != want {
			t.Errorf("corner: %s reads as %q (%v), want %q", text, module.Corner, err, want)
		}
	}
}

// A wrong value is an error naming the file and the key.
func TestCatalogErrors(t *testing.T) {
	for _, example := range []struct {
		name, file, old, new, want string
	}{
		{"unknown key", KitchenFile, "plinth: 0.10", "plinth: 0.10\n  colour: red", "field colour not found"},
		{"a module of an unknown row", ModulesFile, "row: tall, front: doors,\n     widths: [0.3, 0.4", "row: side, front: doors,\n     widths: [0.3, 0.4", `modules.yaml: modules[11].row: "side" is not one of base, tall, free, wall`},
		{"a corner of no shape", ModulesFile, "corner: l,", "corner: round,", `modules.yaml: modules[8].corner: "round" is not one of blind, l, diagonal`},
		{"a corner unit of two walls too narrow for its doors", ModulesFile, "corner: l,\n     widths: [0.9, 1.0]", "corner: l,\n     widths: [0.7, 1.0]", "modules.yaml: modules[8].widths: [0.7 1]: a corner unit of two walls 0.6 deep is 0.8 wide or more"},
		{"corner units of two walls with no front for their doors", KitchenFile, "  corner_front: 0.20 ", "  # corner_front: 0.20 ", "kitchen.yaml: sizes.corner_front: is 0: a number above 0, for corner_l of modules.yaml"},
		{"a corner unit holding an appliance", ModulesFile, "corner: diagonal, widths", "corner: diagonal, holds: sink, models: [single_60], widths", "modules.yaml: modules[20].corner: a corner unit holds no appliance and has doors"},
		{"an upper that is no wall module", ModulesFile, "widths: [0.3, 0.4, 0.45, 0.5, 0.6, 0.8, 0.9], upper: wall_cabinet}", "widths: [0.3, 0.4, 0.45, 0.5, 0.6, 0.8, 0.9], upper: pantry}", `modules.yaml: modules[0].upper: "pantry": none, or a module of row wall`},
		{"an appliance out of the kitchen's zones", AppliancesFile, "zone: cooling", "zone: freezing", `appliances.yaml: appliances.fridge.zone: "freezing" is not one of cooking, washing, cooling`},
		{"an arranged hood that is no hood", KitchenFile, "hood: chimney_hood      #", "hood: wall_cabinet      #", `kitchen.yaml: arrange.units.hood: "wall_cabinet": a unit of modules.yaml that holds the hood`},
		{"an arranged table that is none", KitchenFile, "table: table_120", "table: table_150", `kitchen.yaml: arrange.table: "table_150": none, or a model of dining in appliances.yaml`},
		{"chairs pushed in past their middles", KitchenFile, "  tuck: 0.35                #", "  tuck: 0.6                 #", "kitchen.yaml: chair.tuck: 0.6: a share of the chair's depth, up to half"},
		{"an edit grid of nothing", KitchenFile, "  grid: 0.05                # a dragged module", "  grid: 0                   # a dragged module", "kitchen.yaml: edit.grid: is 0: a number above 0"},
		{"a size range upside down", KitchenFile, "free: {width: [0.20, 1.50]", "free: {width: [1.50, 0.20]", "kitchen.yaml: sizes.free.width"},
		{"an explicit invalid base height", KitchenFile, "height: [0.50, 2.40]", "height: [0, 0]", "kitchen.yaml: sizes.base.height"},
		{"a model larger than a unit can be", AppliancesFile, `name: "Freestanding, 70 cm", width: 0.70, depth: 0.68`, `name: "Freestanding, 70 cm", width: 0.70, depth: 1.68`, "is outside sizes.free of kitchen.yaml"},
		{"a table of no shape", AppliancesFile, "shape: round, width: 1.00", "shape: star, width: 1.00", `"star" is not one of round, oval, rectangle`},
		{"a round table that is not round", AppliancesFile, "shape: round, width: 1.00", "shape: round, width: 1.40", "appliances.yaml: appliances.dining.options[2]: a round table is as deep as it is wide: 1.4 x 1"},
		{"no table of a shape", AppliancesFile, "shape: oval,", "shape: rectangle,", "appliances.yaml: appliances.dining.options: a table of shape oval is missing"},
		{"a texture from nowhere", TexturesFile, "source: https://", "source: the ", "textures.yaml: textures[0]: source, the whole address it is from"},
		{"a zone left out", AppliancesFile, "  heating: Heating\n", "", `appliances.yaml: appliances.boiler.zone: "heating" is not one of`},
		{"a zone without a name", AppliancesFile, "  heating: Heating\n", "  heating: \"\"\n", "appliances.yaml: zones.heating"},
		{"a unit width for a fridge on its own", AppliancesFile, "height: 1.85, doors: 1}", "height: 1.85, module: 0.60, doors: 1}", "free_60 stands or hangs on its own"},
		{"a built-in appliance of no unit width", AppliancesFile, "height: 0.20, module: 0.60, bowls: 1}", "height: 0.20, bowls: 1}", "modules.yaml: modules[2].models[0]: single_60 goes into a unit: it needs its module"},
		{"pipes going up into a boiler", ModulesFile, "above: 0.", "above: -0.", "0 or more, for a unit of row wall"},
		{"a table thinner than its top", AppliancesFile, "width: 0.80, depth: 0.60, height: 0.75", "width: 0.80, depth: 0.60, height: 0.02", "appliances.yaml: appliances.dining.options[0].height: 0.02: more than"},
		{"a table's legs under a bench's seat", KitchenFile, "under: 0.09", "under: 0.05", "kitchen.yaml: table.under: 0.05: from bench.table_over, 0.08"},
		{"an opening of no known kind", RoomsFile, "  riser: {", "  hatch: {name: Hatch, width: 0.6}\n  riser: {", `rooms.yaml: openings.hatch: "hatch" is not one of door`},
		{"a quick pick wider than a unit can be", ModulesFile, "widths: [0.3, 0.4, 0.45, 0.5, 0.6, 0.8, 0.9]", "widths: [0.3, 0.4, 0.45, 0.5, 0.6, 0.8, 1.9]", "modules.yaml: modules[0].widths[6]: 1.9: from 0.15 to 1.5, sizes.base.width of kitchen.yaml"},
		{"scales of the documents smallest first", KitchenFile, "scales: [10, 20, 25, 40, 50, 75, 100]", "scales: [100, 50]", "kitchen.yaml: documents.scales: [100 50]: one or more"},
		{"a sheet with no room inside its frame", KitchenFile, "list_sheet: [210, 297]", "list_sheet: [40, 297]", "kitchen.yaml: documents.list_sheet: [40 297]: wide and high"},
		{"a bench shorter than its seat is deep", KitchenFile, "bench: {width: [0.90,", "bench: {width: [0.40,", "kitchen.yaml: sizes.bench: from 0.4 x 0.9"},
		{"a radiator of no depth", RoomsFile, "depth: 0.10, standoff: 0.04}", "depth: 0, standoff: 0.04}", "rooms.yaml: openings.radiator: standoff 0.04, depth 0: "},
		{"a riser given a height", RoomsFile, "riser: {name: Water riser, width: 0.10,", "riser: {name: Water riser, width: 0.10, height: 2.7,", "rooms.yaml: openings.riser: height 2.7, sill 0: "},
		{"a riser given a sill", RoomsFile, "riser: {name: Water riser, width: 0.10,", "riser: {name: Water riser, width: 0.10, sill: 0.12,", "rooms.yaml: openings.riser: height 0, sill 0.12: "},
		{"a recess of no depth", RoomsFile, "depth: 0.30, deepest: 1.20}", "depth: 0, deepest: 1.20}", "rooms.yaml: openings.niche: standoff 0, depth 0: "},
		{"a recess deeper than it may go", RoomsFile, "deepest: 1.20}", "deepest: 0.20}", "rooms.yaml: openings.niche: deepest 0.2: "},
		{"a window given how deep it may go", RoomsFile, "height: 1.40, sill: 0.90}", "height: 1.40, sill: 0.90, deepest: 1}", "rooms.yaml: openings.window: deepest 1: "},
		{"a grid for a custom room of no step", RoomsFile, "default: 0.10, min: 0.01, max: 1.0}", "default: 0.10, min: 0, max: 1.0}", "rooms.yaml: shapes[4].free.grid: min 0, "},
		{"a grid no size typed goes by", RoomsFile, "default: 0.10, min: 0.01, max: 1.0}", "default: 0.0125, min: 0.01, max: 1.0}", "rooms.yaml: shapes[4].free.grid: min 0.01, default 0.0125, "},
		{"the plan cut over the lowest ceiling", RoomsFile, "plan_cut: 1.2 ", "plan_cut: 2.5 ", "rooms.yaml: plan_cut: 2.5: "},
		{"a riser given a depth of its own", RoomsFile, "width: 0.10, standoff: 0.02}", "width: 0.10, depth: 0.10, standoff: 0.02}", "rooms.yaml: openings.riser: standoff 0.02, depth 0.1: "},
		{"an arch's curve higher than the arch", RoomsFile, "rise: 0.45", "rise: 2.45", "rooms.yaml: openings.arch: rise is 2.45"},
		{"a window above the lowest ceiling", RoomsFile, "height: 1.40, sill: 0.90", "height: 0.30, sill: 2.25", "rooms.yaml: openings.window: sill 2.25, rise 0: there is no room for it under the lowest ceiling, height.min 2.2"},
		{"a room of furniture planned as a kitchen", SpacesFile, "ready: true\n    planner: furniture", "ready: true\n    planner: kitchen", `spaces.yaml: spaces[1].planner: "kitchen"`},
		{"a room that offers nothing", FurnitureFile, "spaces: [bathroom]", "spaces: [garage]", `furniture.yaml: things[0] (bathtub).spaces: "garage" is not a space of spaces.yaml`},
		{"a room of no shape", SpacesFile, "      chamfer:", "      star:", "spaces.yaml: spaces[1].rooms.star: not a shape of rooms.yaml"},
		{"a room furnished with nothing known", SpacesFile, "things: [towel_rail]", "things: [towel_hook]", `"towel_hook"`},
		{"a thing beside nothing", SpacesFile, "at: over, to: basin", "at: over, to: sink", `"sink"`},
		{"a door that swings nowhere", SpacesFile, "offset: 0.15, swing: out", "offset: 0.15, swing: up", `.swing: "up"`},
		{"a wall that draws nothing", FurnitureFile, "to_wall: 0.30", "to_wall: 0", "furniture.yaml: rules.to_wall: is 0: a number above 0"},
		{"a thing of no form", FurnitureFile, "form: bath, back", "form: tub, back", `furniture.yaml: things[0] (bathtub).form: "tub" is not one of`},
		{"a thing out of its limits", FurnitureFile, "limits: {width: [1.00, 2.20]", "limits: {width: [1.80, 2.20]", "furniture.yaml: things[0] (bathtub).limits.width: [1.8 2.2]"},
		{"a size sold that it cannot be given", FurnitureFile, "sizes: [[1.50, 0.70]", "sizes: [[2.50, 0.70]", "furniture.yaml: things[0] (bathtub).sizes[0]: [2.5 0.7]: a width outside limits"},
		{"a round thing that changes one way", FurnitureFile, "depth: [0.20, 0.70], height: [1.10, 2.10]", "height: [1.10, 2.10]", "(floor_lamp).limits: a round one is as wide"},
		{"a vanity whose basin is of nothing", FurnitureFile, "hides: true, body: enamel, front: doors", "hides: true, front: doors", `furniture.yaml: things[3] (vanity).body: ""`},
		{"a cabinet that shows no fronts", FurnitureFile, "drawers: 4, top: true, shows: [fronts]", "drawers: 4, top: true, shows: [wood]", "(chest).shows: a cabinet is drawn in fronts"},
		{"a room with a space in its files' names", SpacesFile, "name: Kitchen, ready: true}\n", "name: Kitchen, ready: true}\n  - {id: guest room, name: Guest room, ready: true, planner: furniture}\n", `spaces.yaml: spaces[1].id: "guest room"`},
		{"what hangs at no height", FurnitureFile, "height: 0.55, level: 0.30", "height: 0.55", "(vanity_wall).level: 0:"},
		{"the kitchen missing", SpacesFile, "  - {id: kitchen, name: Kitchen, ready: true}\n", "", `spaces.yaml: spaces: the space "kitchen" is missing`},
		{"a class missing", ClassesFile, "  - {id: 21, key: chair, name: Chair, colour: \"#c79a64\"}\n", "", `the class "chair" is missing`},
		{"a hob wider than every unit that takes it", AppliancesFile, "module: 0.80, fuel: electric, zones: 4}", "module: 1.00, fuel: electric, zones: 4}", "modules.yaml: modules[3].models[1]: induction_80 takes a 1 m unit: wider than every width of cooking"},
		{"a model of another appliance", ModulesFile, "models: [single_60, single_45, double_80]", "models: [gas_60, single_45, double_80]", `modules.yaml: modules[2].models[0]: "gas_60" is not a model of sink in appliances.yaml`},
		{"a shape's size missing", RoomsFile, "      cut_offset: {label: Niche from the left, default: 0.7, min: 0.2, max: 10}\n", "", "shapes[2].params: the shape takes width, depth, cut_width, cut_depth, cut_offset"},
		{"a default colour that is not one", MaterialsFile, `default: {colour: "#e8e2d6"}`, `default: {colour: "brown"}`, `finishes.walls.default: "brown" is not a colour`},
		{"a default texture of another use", MaterialsFile, `default: {texture: floor_oak_planks}`, `default: {texture: front_walnut}`, `finishes.floor.default: the texture "front_walnut" is for front`},
		{"no bar counter of a shape", AppliancesFile, "shape: arc,", "shape: straight,", "appliances.yaml: appliances.bar.options: a bar counter of shape arc is missing"},
		{"an aside of a socket", RoomsFile, "socket: {name: Socket,", "socket: {name: Socket, aside: 0.1,", "rooms.yaml: openings.socket.aside: 0.1: 0 or more, and only of what keeps room clear"},
		{"a window in a block", RoomsFile, "gangs: [switch, socket]", "gangs: [switch, window]", `rooms.yaml: blocks.sets[0].gangs[1]: "window" is not one of socket, switch`},
		{"a block longer than a frame", RoomsFile, "most: 5", "most: 3", "rooms.yaml: blocks.sets[3].gangs: 4 in a frame: from 2 to blocks.most, 3"},
		{"a switch with no class", ClassesFile, "  - {id: 28, key: switch", "  - {id: 28, key: light_switch", `classes.yaml: classes: the class "switch" is missing`},
		{"sockets kept no distance from a sink", KitchenFile, "  socket_to_sink: 0.30", "  socket_to_sink: 0", "kitchen.yaml: rules.socket_to_sink: is 0: a number above 0"},
		{"an aside of the riser", RoomsFile, "riser: {name: Water riser,", "riser: {name: Water riser, aside: 0.1,", "rooms.yaml: openings.riser.aside: 0.1: 0 or more, and only of what keeps room clear"},
		{"a bar counter on legs of no kind", AppliancesFile, "seats: 2, legs: 2, leg: pipe}", "seats: 2, legs: 2, leg: rod}", `appliances.yaml: appliances.bar.options[0].leg: "rod" is not one of bar.legs of kitchen.yaml`},
		{"a stool's seat in the counter's top", KitchenFile, "below: 0.28 ", "below: 0.03 ", "kitchen.yaml: bar.stool.below: 0.03: more than bar.top, 0.04"},
		{"knee room for heights going down", KitchenFile, "{height: 1.07, depth: 0.30}", "{height: 0.80, depth: 0.30}", "kitchen.yaml: rules.bar_knees[2]: height 0.8, depth 0.3: both above 0, the heights going up"},
		{"a door wall past the shape's", RoomsFile, "{kind: door, wall: 0, offset: 0.25}\n      - {kind: window, wall: 2", "{kind: door, wall: 4, offset: 0.25}\n      - {kind: window, wall: 2", "shapes[0].openings[0].wall: 4: the shape has walls 0 to 3"},
	} {
		dir := edited(t, func(name, text string) string {
			if name != example.file {
				return text
			}
			if !strings.Contains(text, example.old) {
				t.Fatalf("%s: %s lacks %q", example.name, name, example.old)
			}
			return strings.Replace(text, example.old, example.new, 1)
		})
		if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), example.want) {
			t.Errorf("%s: %v, want %q", example.name, err, example.want)
		}
	}
	// A catalog of a kitchen alone wants what the shapes of its own small appliances are drawn with.
	for _, missing := range []string{"lampshade", "leaves"} {
		dir := edited(t, func(name, text string) string {
			switch name {
			case FurnitureFile:
				return ""
			case SpacesFile:
				return "spaces:\n  - {id: kitchen, name: Kitchen, ready: true}\n"
			case AppliancesFile:
				return regexp.MustCompile(`, spaces: \[[^]]*\]`).ReplaceAllString(text, "")
			case MaterialsFile:
				return regexp.MustCompile("(?m)^  "+missing+": .*\n").ReplaceAllString(text, "")
			}
			return text
		})
		if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), fmt.Sprintf("materials.yaml: materials: the material %q is missing", missing)) {
			t.Errorf("a kitchen's catalog without %s: %v", missing, err)
		}
	}
}

func TestBaseHeightRange(t *testing.T) {
	for _, tc := range []struct {
		base string
		want Range
	}{
		{"", Range{0.45, 2.6}},
		{", height: [0.55, 1.80]", Range{0.55, 1.8}},
	} {
		dir := edited(t, func(name, text string) string {
			if name == KitchenFile {
				text = strings.Replace(text, ", height: [0.50, 2.40]", tc.base, 1)
				text = strings.Replace(text, "height: [0.50, 2.40]", "height: [0.45, 2.60]", 1)
			}
			return text
		})
		cat, err := Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		if got := *cat.Kitchen.Sizes.Base.Height; got != tc.want {
			t.Errorf("base range %v, want %v", got, tc.want)
		}
	}
}

// A catalog made before there were bar counters, recesses, utensil rails and small appliances loads, and offers none:
// appliances.yaml without the kinds, modules.yaml without the rail, kitchen.yaml without their sizes, their sections and
// their rules, classes.yaml without their classes, rooms.yaml without the recess and the plan's cut, materials.yaml
// without the bar's end panels, which then come in the worktop's finish; and no furniture.yaml, spaces.yaml and
// materials.yaml knowing of no other room than the kitchen. An open shelf then keeps the room over it up to the wall
// cabinets' tops, as it did.
func TestCatalogOfAnEarlierVersion(t *testing.T) {
	dir := edited(t, func(name, text string) string {
		// cut takes out the text from one that starts it up to one that follows it, which stays ("": to the end).
		cut := func(from, to string) {
			i := strings.Index(text, from)
			j := strings.Index(text[max(i, 0):], to)
			if i < 0 || j < 0 {
				t.Fatalf("%s lacks %q up to %q", name, from, to)
			}
			if to == "" {
				j = len(text) - i
			}
			text = text[:i] + text[i+j:]
		}
		switch name {
		case AppliancesFile:
			cut("  bar:\n    options:", "")
			// Its built-in fridge, which said nothing of a freezer and was drawn with one.
			cut("      - {id: built_in, name:", "      - {id: built_in_158")
			text = strings.Replace(text, "      - {id: built_in_158", "      - {id: built_in, name: \"Built-in, in a tall unit\", width: 0.56, depth: 0.55, height: 1.78, module: 0.60, built_in: true, doors: 1}\n      - {id: built_in_158", 1)
		case ModulesFile:
			cut("  - {id: rail,", "\n")
		case KitchenFile:
			cut(", height: [0.50, 2.40]", "}")
			cut("  bar: {width:", "  wall_gap:")
			cut("  shelf_room:", "\n\n")
			cut("# A utensil rail", "# Tall units reach")
			cut("  arch_way:", "  seating:")
			cut("# A bar counter (appliances.yaml", "# The rules")
			cut("  # A socket or a light switch", "  # A bar counter. Its legs")
			cut("  # A bar counter. Its legs", "\n\n")
		case ClassesFile:
			cut("  - {id: 25, key: bar", "  - {id: 27, key: socket")
			cut("  - {id: 27, key: socket", "")
		case RoomsFile:
			cut("plan_cut:", "\n#")
			cut("      grid: {label: Grid step", "\n")
			cut("  # A niche, named Recess", "  # A socket and a light switch")
			cut("  # A socket and a light switch", "")
		case MaterialsFile:
			cut("  panels: {", "\n# Plain colours")
			cut("  dark_plastic: {", "  chair: {")
			cut("  mirror: {", "\n# Surfaces")
			cut("also: [backsplash], ", "default:")
		case FurnitureFile:
			return ""
		case SpacesFile:
			return "spaces:\n  - {id: kitchen, name: Kitchen, ready: true}\n  - {id: guest room, name: Guest room, ready: false}\n"
		}
		return text
	})
	cat, err := Load(dir)
	if err != nil {
		t.Fatalf("a catalog of an earlier version: %v", err)
	}
	if cat.Bars() || cat.Smalls() || cat.Openings["niche"].Name != "" || len(cat.Plates()) > 0 {
		t.Errorf("a catalog of an earlier version, with bar counters %v, small appliances %v, a recess %q, plates %v", cat.Bars(), cat.Smalls(), cat.Openings["niche"].Name, cat.Plates())
	}
	if i := slices.IndexFunc(cat.Shapes, func(s Shape) bool { return s.Free != nil }); cat.Shapes[i].Free.Grid == nil || cat.Shapes[i].Free.Grid.Default <= 0 {
		t.Errorf("a custom room of an earlier catalog has the grid %v, want one to switch on", cat.Shapes[i].Free.Grid)
	}
	if kitchen, next := cat.Spaces[0], cat.Spaces[1]; cat.Pieces() || len(cat.Spaces) != 2 || !kitchen.Ready || len(kitchen.Shapes) == 0 || slices.Contains(kitchen.Surfaces, "rug") || next.Ready {
		t.Errorf("the spaces of an earlier version: %+v", cat.Spaces)
	}
	if room := cat.Kitchen.shelfHeight(); room < 0.39 || room > 0.40 {
		t.Errorf("an earlier shelf takes %g up from its board, want the 0.396 up to the wall cabinets' tops", room)
	}
	if panels, top := cat.Finishes.Values["panels"], cat.Finishes.Values["worktop"]; panels.Default != top.Default || panels.Use != top.Use {
		t.Errorf("end panels of an earlier catalog %+v, want the worktop's finish %+v", panels, top)
	}
	if got := *cat.Kitchen.Sizes.Base.Height; got != *cat.Kitchen.Sizes.Free.Height {
		t.Errorf("legacy base height range %v, want the freestanding range", got)
	}
	fridges := cat.Appliances.Values["fridge"].Options
	if built := fridges[3]; built.ID != "built_in" || !built.Freezer || fridges[0].Freezer || fridges[len(fridges)-1].Freezer {
		t.Errorf("an earlier built-in fridge %+v, want it with a freezer, and none on a freestanding one or a shipped 88 cm %+v", built, fridges)
	}
}

// edited is the shipped catalog copied into a directory of its own, the text of each of its files as change has it, one it
// makes empty left out.
func edited(t *testing.T, change func(name, text string) string) string {
	t.Helper()
	dir := t.TempDir()
	textures, err := filepath.Abs("../../catalog/textures")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(textures, filepath.Join(dir, "textures")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{ClassesFile, KitchenFile, ModulesFile, AppliancesFile, MaterialsFile, TexturesFile, RoomsFile, SpacesFile, FurnitureFile} {
		data, err := os.ReadFile(filepath.Join("../../catalog", name))
		if err != nil {
			t.Fatal(err)
		}
		text := change(name, string(data))
		if text == "" {
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}
