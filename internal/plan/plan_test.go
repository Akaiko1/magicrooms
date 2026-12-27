package plan

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Akaiko1/magicrooms/internal/catalog"
	"github.com/Akaiko1/magicrooms/internal/geom"
)

func shipped(t *testing.T) *catalog.Catalog {
	t.Helper()
	cat, err := catalog.Load("../../catalog")
	if err != nil {
		t.Fatal(err)
	}
	return cat
}

// highBacked is the catalog as shipped but changed by hand: the smaller corner bench has a back as high as the wall
// units hang.
func highBacked(t *testing.T) *catalog.Catalog {
	t.Helper()
	cat := shipped(t)
	cat.Appliances.Values[catalog.KindBench].Options[0].Height = 1.45
	return cat
}

// Every shape with every layout arranges into a plan that can be built: the sink, the hob and the fridge
// placed, nothing outside the room, in a door's way or over another module.
func TestArrangeEveryShapeAndLayout(t *testing.T) {
	cat := shipped(t)
	for _, shape := range cat.Shapes {
		for _, layout := range Layouts {
			spec, err := NewSpec(cat, catalog.SpaceKitchen, shape.ID)
			if err != nil {
				t.Fatal(err)
			}
			spec.Layout = layout
			notes := Arrange(cat, spec)
			name := shape.ID + "/" + layout
			if err := spec.Check(cat); err != nil {
				t.Errorf("%s: the arranged plan is refused: %v", name, err)
				continue
			}
			a := Analyse(cat, spec)
			for _, check := range a.Checks {
				if check.Severity == Error {
					t.Errorf("%s: %s", name, check.Message)
				}
			}
			for _, kind := range []string{"sink", "hob", "fridge"} {
				if a.find(kind) == nil {
					t.Errorf("%s: no %s placed", name, kind)
				}
			}
			var warnings []string
			for _, check := range a.Checks {
				warnings = append(warnings, check.Rule)
			}
			t.Logf("%-18s runs %d, worktop %.2f m, triangle %.2f m, notes %v, warnings %v", name, len(spec.Runs), a.Summary.Worktop, a.Summary.Triangle, notes, warnings)
		}
	}
}

// A catalog may set the ceiling of a new room as low as a room may have it.
func TestNewSpecUnderALowCeiling(t *testing.T) {
	cat := shipped(t)
	cat.Height.Default = cat.Height.Min
	for _, shape := range cat.Shapes {
		spec, err := NewSpec(cat, catalog.SpaceKitchen, shape.ID)
		if err == nil {
			err = spec.Check(cat)
		}
		if err != nil {
			t.Errorf("%s: %v", shape.ID, err)
			continue
		}
		if shape.Free != nil { // it starts as the first shape does
			shape = cat.Shapes[0]
		}
		if len(spec.Room.Openings) != len(shape.Openings) {
			t.Errorf("%s: %d openings of %d", shape.ID, len(spec.Room.Openings), len(shape.Openings))
		}
		for _, check := range Analyse(cat, spec).Checks {
			if check.Severity == Error {
				t.Errorf("%s: %s", shape.ID, check.Message)
			}
		}
		if at := slices.IndexFunc(spec.Room.Openings, func(o Opening) bool { return o.Kind == "window" }); at < 0 || math.Abs(spec.Room.Openings[at].Sill+spec.Room.Openings[at].Height-cat.Height.Min) > 1e-9 {
			t.Errorf("%s: its window does not go up to the ceiling: %+v", shape.ID, spec.Room.Openings)
		}
	}
}

// customRooms are rooms of a shape of their own as people have them, each with a door in its first wall.
var customRooms = map[string]geom.Polygon{
	"trapezoid":   {pt(0, 0), pt(5, 0), pt(4.2, 3.6), pt(0.4, 4.1)},
	"bay":         {pt(0, 0), pt(5, 0), pt(5, 4), pt(3.6, 4), pt(3.2, 4.7), pt(1.8, 4.7), pt(1.4, 4), pt(0, 4)},
	"chimney":     {pt(-2, -2), pt(3, -2), pt(3, 2), pt(1, 2), pt(1, 1.85), pt(0, 1.85), pt(0, 2), pt(-2, 2)},
	"u":           {pt(0, 0), pt(6, 0), pt(6, 4.5), pt(4, 4.5), pt(4, 2.6), pt(2, 2.6), pt(2, 4.5), pt(0, 4.5)},
	"triangle":    {pt(0, 0), pt(6, 0), pt(1, 5)},
	"straight on": {pt(0, 0), pt(2.5, 0), pt(5, 0), pt(5, 4), pt(0, 4)},
	"round":       geom.Circle(pt(0, 0), 2.6, catalog.MostWalls),
}

// customPlan is a new plan of a kind of room with corners of its own.
func customPlan(t *testing.T, cat *catalog.Catalog, space string, outline geom.Polygon) *Spec {
	t.Helper()
	spec, err := NewSpec(cat, space, catalog.ShapeCustom)
	if err != nil {
		t.Fatal(err)
	}
	wall, door := outline[0].Dist(outline[1]), DefaultOpening(cat, "door", 0, 0.1, spec.Room.Height)
	door.Width, door.Swing = math.Min(door.Width, wall-0.05), SwingOut
	door.Offset = math.Min(0.1, wall-door.Width)
	spec.Room.Outline, spec.Room.Openings = slices.Clone(outline), []Opening{door}
	if err := spec.Check(cat); err != nil {
		t.Fatal(err)
	}
	return spec
}

// Every kind of room can be of any shape: it is laid out with nothing in the way of anything, and its file opens.
func TestCustomRooms(t *testing.T) {
	cat := shipped(t)
	for name, outline := range customRooms {
		for _, space := range cat.Spaces {
			spec := customPlan(t, cat, space.ID, outline)
			notes := Arrange(cat, spec)
			a := Analyse(cat, spec)
			if len(spec.Runs)+len(spec.Items) == 0 {
				t.Errorf("%s %s: nothing in it: %v", name, space.ID, notes)
			}
			for _, check := range a.Checks {
				if check.Severity == Error {
					t.Errorf("%s %s: %s", name, space.ID, check.Message)
				}
			}
			data, _ := json.Marshal(spec)
			if again, err := Read(cat, data); err != nil || !slices.Equal(again.Room.Outline, spec.Room.Outline) {
				t.Errorf("%s %s: opened again: %v", name, space.ID, err)
			}
			t.Logf("%-12s %-12s %d things, notes %v", name, space.ID, len(spec.Items)+len(spec.Runs), notes)
		}
	}
}

// What the corners of a room may not be, each refused in words that name the wall.
func TestCustomRoomChecks(t *testing.T) {
	cat := shipped(t)
	square := geom.Polygon{pt(0, 0), pt(4, 0), pt(4, 3), pt(0, 3)}
	for name, c := range map[string]struct {
		outline geom.Polygon
		want    string
	}{
		"two corners":  {square[:2], "2 corners"},
		"too many":     {geom.Circle(pt(0, 0), 3, catalog.MostWalls+1), "25 corners"},
		"a short wall": {geom.Polygon{pt(0, 0), pt(4, 0), pt(4, 3), pt(3.98, 3), pt(0, 3)}, "wall C would be 20 mm"},
		"a sharp one":  {geom.Polygon{pt(0, 0), pt(4, 0), pt(0, 0.5)}, "degrees"},
		"back on it":   {geom.Polygon{pt(0, 0), pt(4, 0), pt(2, 0), pt(2, 3)}, "degrees"},
		"too far":      {geom.Polygon{pt(0, 0), pt(16, 0), pt(16, 3), pt(0, 3)}, "16.00 m across"},
		"clockwise":    {geom.Polygon{pt(0, 3), pt(4, 3), pt(4, 0), pt(0, 0)}, "counter-clockwise"},
	} {
		spec, _ := NewSpec(cat, catalog.SpaceKitchen, catalog.ShapeCustom)
		spec.Room.Openings, spec.Room.Outline = nil, c.outline
		if err := spec.Check(cat); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
	// One whose walls cross opens, with its issue.
	spec, _ := NewSpec(cat, catalog.SpaceKitchen, catalog.ShapeCustom)
	spec.Room.Openings, spec.Room.Outline = nil, geom.Polygon{pt(0, 0), pt(5, 0), pt(5, 4), pt(2, -1), pt(0, 4)}
	if err := spec.Check(cat); err != nil {
		t.Fatal(err)
	}
	if checks := Analyse(cat, spec).Checks; !slices.ContainsFunc(checks, func(c Check) bool { return c.Severity == Error && c.Rule == "room" }) {
		t.Errorf("walls that cross: %+v", checks)
	}
}

// What is at a wall goes with it when the room's walls go elsewhere: a window stays where the end of its wall that did not
// move has it, a wardrobe in a corner stays in the corner, what stands or hangs turns as the wall does, and the numbers of
// the walls follow a corner that goes or two that come.
func TestRefit(t *testing.T) {
	cat := shipped(t)
	square := geom.Polygon{pt(0, 0), pt(4, 0), pt(4, 3), pt(0, 3)}
	piece := func(model string, x, y, angle float64) Item {
		return Item{Kind: ItemPiece, Model: model, X: x, Y: y, Angle: angle}
	}
	window := func(wall int, offset float64) Opening {
		o := DefaultOpening(cat, "window", wall, offset, 2.7)
		o.Width = 1
		return o
	}
	for name, c := range map[string]struct {
		outline geom.Polygon
		to      []int
		opening Opening
		item    Item
		wall    int     // of the opening after
		offset  float64 // of the opening after
		want    Item    // where the item is after
		err     string
	}{
		"a wall moves out":          {geom.Polygon{pt(0, 0), pt(5, 0), pt(5, 3), pt(0, 3)}, nil, window(2, 0.5), piece("bookcase", 3.6, 0.15, 0), 2, 1.5, piece("bookcase", 4.6, 0.15, 0), ""},
		"the other end moves":       {geom.Polygon{pt(-1, 0), pt(4, 0), pt(4, 3), pt(-1, 3)}, nil, window(0, 0.5), piece("bookcase", 3.6, 0.15, 0), 0, 1.5, piece("bookcase", 3.6, 0.15, 0), ""},
		"a window slides in":        {geom.Polygon{pt(0, 0), pt(2, 0), pt(2, 3), pt(0, 3)}, nil, window(0, 2.5), piece("bookcase", 0.4, 0.15, 0), 0, 1, piece("bookcase", 0.4, 0.15, 0), ""},
		"no room for a window":      {geom.Polygon{pt(0, 0), pt(0.8, 0), pt(0.8, 3), pt(0, 3)}, nil, window(0, 2.5), piece("bookcase", 0.4, 2.85, 180), 0, 0, Item{}, "wall A would be 800 mm, too short for its window"},
		"a wall turns":              {geom.Polygon{pt(0, 0), pt(4, 4), pt(4, 6), pt(0, 6)}, nil, window(1, 0.5), piece("bookcase", 0.4, 0.15, 0), 1, 0.5, piece("bookcase", (0.4-0.15)*math.Sqrt2/2, (0.4+0.15)*math.Sqrt2/2, 45), ""},
		"two corners come":          {geom.Polygon{pt(0, 0), pt(4, 0), pt(4, 3), pt(3, 3), pt(3, 4), pt(0, 4)}, []int{0, 1, 4, 5}, window(3, 0.5), piece("bookcase", 0.15, 1, 270), 5, 1.5, piece("bookcase", 0.15, 1, 270), ""},
		"a wall with a window goes": {geom.Polygon{pt(0, 0), pt(4, 0), pt(4, 3)}, []int{0, 1, 2, -1}, window(3, 0.5), piece("bookcase", 0.4, 0.15, 0), 0, 0, Item{}, "wall D would go, and the window with it"},
		"two walls are one":         {geom.Polygon{pt(0, 0), pt(4, 0), pt(0, 3)}, []int{0, 1, 1, 2}, window(3, 0.5), piece("bookcase", 0.4, 0.15, 0), 2, 0.5, piece("bookcase", 0.4, 0.15, 0), ""},
	} {
		spec, _ := NewSpec(cat, "bedroom", catalog.ShapeCustom)
		spec.Room.Outline, spec.Room.Openings, spec.Items = slices.Clone(square), []Opening{c.opening}, []Item{c.item}
		was := spec.Clone().Room
		spec.Room.Outline = c.outline
		err := Refit(cat, spec, was, c.to)
		if c.err != "" || err != nil {
			if err == nil || c.err == "" || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%s: %v, want %q", name, err, c.err)
			}
			continue
		}
		if o := spec.Room.Openings[0]; o.Wall != c.wall || math.Abs(o.Offset-c.offset) > 1e-9 {
			t.Errorf("%s: the window on wall %d from %.3f, want %d from %.3f", name, o.Wall, o.Offset, c.wall, c.offset)
		}
		if got := spec.Items[0]; math.Hypot(got.X-c.want.X, got.Y-c.want.Y) > 1e-6 || math.Abs(got.Angle-c.want.Angle) > 1e-6 {
			t.Errorf("%s: the bookcase at %.3f %.3f turned %.1f, want %.3f %.3f %.1f", name, got.X, got.Y, got.Angle, c.want.X, c.want.Y, c.want.Angle)
		}
	}
	// What is in a wall goes along it as it was, side by side where it has to: two windows, a window in a recess.
	niche := DefaultOpening(cat, "niche", 0, 2.2, 2.7)
	niche.Width = 1.4
	for name, c := range map[string]struct {
		openings []Opening
		length   float64
		offsets  []float64
		err      string
	}{
		"two windows with room for both": {[]Opening{window(0, 1.4), window(0, 2.8)}, 2.5, []float64{0.5, 1.5}, ""},
		"two windows, no room for both":  {[]Opening{window(0, 1.4), window(0, 2.8)}, 1.9, nil, "wall A would be 1900 mm, too short for what is in it: 2000 mm side by side"},
		"a socket before a window":       {[]Opening{DefaultOpening(cat, "socket", 0, 2, 2.7), window(0, 2.6)}, 1.5, []float64{0.5 - cat.Openings["socket"].Width, 0.5}, ""},
		"a window in a recess":           {[]Opening{window(0, 0.2), niche, window(0, 2.4)}, 3, []float64{0.2, 1.6, 1.8}, ""},
	} {
		spec, _ := NewSpec(cat, "bedroom", catalog.ShapeCustom)
		spec.Room.Outline, spec.Room.Openings, spec.Items = slices.Clone(square), c.openings, nil
		was := spec.Clone().Room
		spec.Room.Outline = geom.Polygon{pt(0, 0), pt(c.length, 0), pt(c.length, 3), pt(0, 3)}
		if err := Refit(cat, spec, was, nil); c.err != "" || err != nil {
			if err == nil || c.err == "" || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%s: %v, want %q", name, err, c.err)
			}
			continue
		}
		for i, want := range c.offsets {
			if got := spec.Room.Openings[i].Offset; math.Abs(got-want) > 1e-9 {
				t.Errorf("%s: %s %d from %.3f, want %.3f", name, spec.Room.Openings[i].Kind, i, got, want)
			}
		}
	}
	// A bed goes along its wall with the tables beside it, though one of them is nearer the end that stays.
	room, _ := NewSpec(cat, "bedroom", catalog.ShapeCustom)
	room.Room.Outline, room.Room.Openings = slices.Clone(square), nil
	room.Items = []Item{piece("bedside_table", 1.025, 0.2, 0), piece("double_bed", 2.09, 1.05, 0), piece("bedside_table", 3.155, 0.2, 0), piece("wardrobe", 0.75, 2.7, 180)}
	then := room.Clone()
	room.Room.Outline = geom.Polygon{pt(0, 0), pt(5, 0), pt(5, 3), pt(0, 3)}
	if err := Refit(cat, room, then.Room, nil); err != nil {
		t.Fatal(err)
	}
	for i, by := range []float64{1, 1, 1, 0} {
		if got := room.Items[i].X - then.Items[i].X; math.Abs(got-by) > 1e-9 {
			t.Errorf("the %s went %.3f along with its wall, want %.3f", room.Items[i].Model, got, by)
		}
	}
	// Two rows of a kitchen at one wall go past neither one another nor what hangs over them.
	rows, _ := NewSpec(cat, catalog.SpaceKitchen, catalog.ShapeCustom)
	rows.Room.Outline, rows.Room.Openings, rows.Edited = slices.Clone(square), nil, true
	rows.Runs = []Run{{Modules: []Module{{Kind: "drawers", Width: 0.6, At: 1.2}}}, {Modules: []Module{{Kind: "drawers", Width: 0.6, At: 2.2}}}, {Modules: []Module{{Kind: "wall_cabinet", Width: 0.4, At: 2.3}}}}
	before := rows.Clone().Room
	rows.Room.Outline = geom.Polygon{pt(0, 0), pt(3.4, 0), pt(3.4, 3), pt(0, 3)}
	if err := Refit(cat, rows, before, nil); err != nil {
		t.Fatal(err)
	}
	for i, want := range []float64{1.2, 1.8, 1.9} {
		if got := rows.Runs[i].Modules[0].At; math.Abs(got-want) > 1e-9 {
			t.Errorf("row %d of a kitchen from %.3f, want %.3f", i, got, want)
		}
	}
	// A kitchen's units go along their wall as one, and stay one run each on their walls.
	spec := cornerUnits(t, cat)
	was := spec.Clone().Room
	spec.Room.Outline = geom.Polygon{pt(0, 0), pt(5, 0), pt(5, 3), pt(0, 3)}
	if err := Refit(cat, spec, was, nil); err != nil {
		t.Fatal(err)
	}
	if m := spec.Runs[0].Modules; math.Abs(m[0].At-3.8) > 1e-9 || math.Abs(m[1].At-4.4) > 1e-9 {
		t.Errorf("units in the corner that moved: %+v", m)
	}
	// A room that becomes one of a shape of its own with the walls it had keeps its kitchen to a hair: this one ends its row
	// 0.2 mm past the corner, the fridge just clear of the door.
	arranged, err := NewSpec(cat, catalog.SpaceKitchen, "chamfer")
	if err != nil {
		t.Fatal(err)
	}
	arranged.Layout = "u"
	Arrange(cat, arranged)
	own := arranged.Clone()
	own.Room.Shape, own.Room.Sizes, own.Room.Outline = catalog.ShapeCustom, nil, Outline(arranged.Room)
	if err := Refit(cat, own, arranged.Room, nil); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(own.Runs, arranged.Runs) {
		t.Errorf("a room of its own shape with the walls it had: units %+v, want %+v", own.Runs, arranged.Runs)
	}
	if was, is := Analyse(cat, arranged).Checks, Analyse(cat, own).Checks; len(is) != len(was) {
		t.Errorf("a room of its own shape with the walls it had: checks %+v, want %+v", is, was)
	}
}

// The rules of furniture standing freely, one thing wrong in each plan: what the checks say of it, and nothing where
// two things go together. The room is 4 by 3 m, its wall A from 0 to 4 along x, its door on wall B, a window on wall C
// from 2.5 to 1.5.
func TestFurniture(t *testing.T) {
	cat := shipped(t)
	at := func(model string, x, y, angle float64) Item {
		return Item{Kind: ItemPiece, Model: model, X: x, Y: y, Angle: angle}
	}
	hung := func(model string, x, y, angle, level float64) Item {
		item := at(model, x, y, angle)
		item.Level = level
		return item
	}
	socket, recess := []Opening{DefaultOpening(cat, "socket", 0, 1.8, 2.7)}, DefaultOpening(cat, "niche", 0, 1.4, 2.7)
	recess.Width = 1
	for name, c := range map[string]struct {
		space    string
		items    []Item
		openings []Opening
		severity string
		want     string // "" for nothing to say of them
	}{
		"two in one place":         {"living_room", []Item{at("sofa", 1.5, 0.48, 0), at("armchair", 2.4, 0.5, 0)}, nil, Error, "where the sofa does"},
		"past a wall":              {"living_room", []Item{at("sofa", 0.9, 0.48, 0)}, nil, Error, "outside the room"},
		"hung in the open":         {"living_room", []Item{hung("picture", 1.5, 1.5, 0, 1.4)}, nil, Error, "on no wall"},
		"hung over the window":     {"living_room", []Item{hung("picture", 2, 2.985, 180, 1.4)}, nil, Error, "window"},
		"hung over a sofa":         {"living_room", []Item{at("sofa", 1.5, 0.48, 0), hung("picture", 1.5, 0.015, 0, 1.4)}, nil, "", ""},
		"a wardrobe at the window": {"bedroom", []Item{at("wardrobe", 2, 2.7, 180)}, nil, Warning, "before the window"},
		"a chest under the window": {"bedroom", []Item{at("bedside_table", 2, 2.8, 180)}, nil, "", ""},
		"no way to a wardrobe":     {"bedroom", []Item{at("wardrobe", 1, 0.3, 0), at("chest", 1, 1.0, 0)}, nil, Warning, "In front of the wardrobe"},
		"a bed at a side wall":     {"bedroom", []Item{at("double_bed", 0.9, 1.06, 0)}, nil, Warning, "Beside the double bed"},
		"a rug under a bed":        {"bedroom", []Item{at("double_bed", 1.9, 1.06, 0), at("rug", 1.9, 1.5, 0)}, nil, "", ""},
		"a chair under a desk":     {"living_room", []Item{at("desk", 1, 0.3, 0), at("desk_chair", 1, 0.6, 180)}, nil, "", ""},
		"a socket by the bath":     {"bathroom", []Item{at("bathtub", 0.86, 0.36, 0)}, socket, Warning, "bathtub"},
		"a socket far from it":     {"bathroom", []Item{at("bathtub", 0.86, 2.64, 180)}, socket, "", ""},
		"far from it in a recess":  {"bathroom", []Item{at("bathtub", 0.86, 0.76, 0)}, []Opening{recess, socket[0]}, "", ""}, // 0.41 to the wall, 0.71 to its back
		"a vase in the basin":      {"bathroom", []Item{at("vanity", 1.5, 0.235, 0), {Kind: ItemSmall, Model: "vase", X: 1.5, Y: 0.25}}, nil, Warning, "Vase stands in the basin of the vanity"},
		"a vase beside the basin":  {"bathroom", []Item{at("vanity", 1.5, 0.235, 0), {Kind: ItemSmall, Model: "vase", X: 1.175, Y: 0.25}}, nil, "", ""},
	} {
		spec, err := NewSpec(cat, c.space, "rectangle")
		if err != nil {
			t.Fatal(err)
		}
		window := DefaultOpening(cat, "window", 2, 1.5, 2.7)
		window.Width = 1
		spec.Room.Sizes = map[string]float64{"width": 4, "depth": 3}
		spec.Room.Openings = append([]Opening{DefaultOpening(cat, "door", 1, 1.8, 2.7), window}, c.openings...)
		spec.Items = c.items
		if err := spec.Check(cat); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var said []string
		found := false
		for _, check := range Analyse(cat, spec).Checks {
			if check.Rule == "missing" {
				continue
			}
			said = append(said, check.Severity+": "+check.Message)
			found = found || check.Severity == c.severity && strings.Contains(check.Message, c.want)
		}
		if found != (c.want != "") || c.want == "" && len(said) > 0 {
			t.Errorf("%s: %q, want %s %q", name, said, c.severity, c.want)
		}
	}
	// What a thing is does not go by what furniture.yaml calls it; what stands under another takes its floor once.
	spec, err := NewSpec(cat, "living_room", "rectangle")
	if err != nil {
		t.Fatal(err)
	}
	spec.Room.Openings, spec.Items = nil, []Item{at("desk", 2, 1.5, 0), at("coffee_table", 2, 1.5, 0), at("chest", 4, 0.225, 0)}
	spec.Items[0].Width, spec.Items[0].Depth, spec.Items[1].Width, spec.Items[1].Depth = 2.4, 1, 1.8, 0.8
	as := Analyse(cat, spec)
	if want := 5.2*3.8 - 2.4*1 - 0.9*0.45; math.Abs(as.Summary.Free-want) > 1e-6 {
		t.Errorf("%.3f m² of floor free, want %.3f", as.Summary.Free, want)
	}
	for _, name := range []string{"Bar counter", "Table", "Bench", "Stool"} {
		named := shipped(t)
		for i := range named.Appliances.Values[catalog.KindPiece].Options {
			named.Appliances.Values[catalog.KindPiece].Options[i].Name = name
		}
		if a := Analyse(named, spec); len(a.Checks) != len(as.Checks) || len(a.Surfaces) != len(as.Surfaces) || a.Summary != as.Summary {
			t.Errorf("everything called %s: checks %+v, want %+v", name, a.Checks, as.Checks)
		}
	}
}

// Everything the tray of a furnished room has goes into it where it brings no error, or is refused; what hangs goes over
// lower furniture where no wall is bare.
func TestPlace(t *testing.T) {
	cat := shipped(t)
	for _, space := range cat.Spaces {
		if space.Planner != catalog.PlannerFurniture {
			continue
		}
		spec, err := NewSpec(cat, space.ID, "rectangle")
		if err != nil {
			t.Fatal(err)
		}
		Arrange(cat, spec)
		var refused []string
		for _, made := range cat.Appliances.Values[catalog.KindPiece].Options {
			if !space.Offered(catalog.KindPiece, made) {
				continue
			}
			with := spec.Clone()
			with.Items = append(with.Items, Item{Kind: ItemPiece, Model: made.ID})
			if err := Place(cat, with, -1); err != nil {
				refused = append(refused, made.ID)
				continue
			}
			if err := with.Check(cat); err != nil {
				t.Errorf("%s: the %s: %v", space.ID, made.ID, err)
			}
			for _, check := range Analyse(cat, with).Checks {
				if check.Severity == Error {
					t.Errorf("%s: the %s put in: %s", space.ID, made.ID, check.Message)
				}
			}
		}
		t.Logf("%s: no room for %v", space.ID, refused)
		if slices.Contains(refused, "wall_shelf") || slices.Contains(refused, "plant") {
			t.Errorf("%s: no room for a shelf or a plant: %v", space.ID, refused)
		}
	}
	// One more of what lies on the floor goes beside the first, not on it, however much nearer that would be, or under the
	// table a rug goes under.
	for _, first := range [][]Item{nil, {{Kind: ItemPiece, Model: "coffee_table", X: 2.5, Y: 2.5}}} {
		bare, err := NewSpec(cat, "living_room", catalog.ShapeCustom)
		if err != nil {
			t.Fatal(err)
		}
		bare.Room.Outline, bare.Room.Openings, bare.Items, bare.Edited = geom.Polygon{pt(0, 0), pt(5, 0), pt(5, 5), pt(0, 5)}, nil, first, true
		for range 2 {
			bare.Items = append(bare.Items, Item{Kind: ItemPiece, Model: "rug"})
			if err := Place(cat, bare, -1); err != nil {
				t.Fatal(err)
			}
		}
		if rugs := Analyse(cat, bare).Pieces[len(first):]; geom.RectsOverlap(rugs[0].Box, rugs[1].Box) {
			t.Errorf("a second rug lies on the first: %+v", bare.Items)
		}
	}
	// The largest room there is, full of plants: a place is found on its floor, among them, in a moment.
	crowd, err := NewSpec(cat, "living_room", catalog.ShapeCustom)
	if err != nil {
		t.Fatal(err)
	}
	crowd.Room.Outline, crowd.Room.Openings, crowd.Edited = geom.Circle(pt(0, 0), 7.4, 23), nil, true
	for i := range 100 {
		at := geom.FromAngle(15 * float64(i)).Scale(1.2 + 0.6*float64(i/24))
		crowd.Items = append(crowd.Items, Item{Kind: ItemPiece, Model: "plant", X: at.X, Y: at.Y})
	}
	crowd.Items = append(crowd.Items, Item{Kind: ItemPiece, Model: "rug"})
	began := time.Now()
	if err := Place(cat, crowd, -1); err != nil {
		t.Error(err)
	}
	if took := time.Since(began); took > 10*time.Second {
		t.Errorf("a rug found its place among 100 plants in %v", took)
	}
	if rug := crowd.Items[100]; math.Hypot(rug.X, rug.Y) > 0.5 {
		t.Errorf("the rug is %.2f m off the middle of the room", math.Hypot(rug.X, rug.Y))
	}
	// What hangs over a thing goes no higher than it may (furniture.yaml, limits.level): over none that is too high for it.
	low := shipped(t)
	for i, made := range low.Appliances.Values[catalog.KindPiece].Options {
		if made.ID == "wall_mirror" {
			low.Appliances.Values[catalog.KindPiece].Options[i].Limits.Level = &catalog.Range{0.05, 1.2}
		}
	}
	tall, err := NewSpec(low, "bedroom", "rectangle")
	if err != nil {
		t.Fatal(err)
	}
	tall.Items = []Item{{Kind: ItemPiece, Model: "chest", X: 2, Y: 0.225, Height: 1.3}, {Kind: ItemPiece, Model: "wall_mirror"}}
	if err := cmp.Or(Place(low, tall, 0), tall.Check(low)); err != nil {
		t.Errorf("a mirror by a chest too high for it to hang over: %v", err)
	}
	// Between recesses a mirror hangs where there is wall behind it. A room whose own door cannot open is furnished still.
	bays, err := NewSpec(cat, "living_room", catalog.ShapeCustom)
	if err != nil {
		t.Fatal(err)
	}
	bays.Room.Outline, bays.Room.Openings, bays.Items = geom.Polygon{pt(0, 0), pt(3, 0), pt(3, 3), pt(0, 3)}, nil, []Item{{Kind: ItemPiece, Model: "wall_mirror"}}
	for _, hole := range []struct {
		kind     string
		wall     int
		from, to float64
	}{{"window", 1, 0.2, 2.8}, {"window", 2, 0.2, 2.8}, {"window", 3, 0.2, 2.8}, {"niche", 0, 0.2, 0.6}, {"niche", 0, 1.3, 1.7}, {"niche", 0, 2.4, 2.8}} {
		o := DefaultOpening(cat, hole.kind, hole.wall, hole.from, 2.7)
		o.Width, o.Sill, o.Height = hole.to-hole.from, 0.8, 1.4
		bays.Room.Openings = append(bays.Room.Openings, o)
	}
	if err := Place(cat, bays, -1); err != nil || Analyse(cat, bays).wrong() {
		t.Errorf("a mirror between recesses: %v at %+v", err, bays.Items)
	}
	// Where a door, two windows and a radiator leave no wall bare, a shelf hangs over the radiator, and one over the door.
	small, err := NewSpec(cat, "bathroom", catalog.ShapeCustom)
	if err != nil {
		t.Fatal(err)
	}
	small.Room.Outline, small.Room.Openings, small.Items = geom.Polygon{pt(0, 0), pt(2, 0), pt(2, 2), pt(0, 2)}, nil, []Item{{Kind: ItemPiece, Model: "wall_shelf"}}
	for wall, kind := range []string{"door", "window", "radiator", "window"} {
		o := DefaultOpening(cat, kind, wall, 0, 2.7)
		o.Offset = 1 - o.Width/2
		small.Room.Openings = append(small.Room.Openings, o)
	}
	if err := Place(cat, small, -1); err != nil || Analyse(cat, small).wrong() || math.Abs(small.Items[0].Y-1.9) > 0.1 {
		t.Errorf("a shelf with room over a radiator alone: %v at %+v", err, small.Items)
	}
	small.Items[0].Level = 2.1
	small.Items = append(small.Items, small.Items[0])
	if err := Place(cat, small, 0); err != nil || Analyse(cat, small).wrong() || math.Abs(small.Items[1].Y-0.1) > 0.1 {
		t.Errorf("another shelf with room over the door alone: %v at %+v", err, small.Items)
	}
	bays.Room.Outline, bays.Room.Openings = geom.Polygon{pt(0, 0), pt(5, 0), pt(5, 4), pt(1, 4)}, []Opening{DefaultOpening(cat, "door", 0, 0.1, 2.7)}
	if left := Arrange(cat, bays); Analyse(cat, bays).errors() != 1 || len(bays.Items) < 5 {
		t.Errorf("a room whose door meets a wall: %d things, left out %q, %d errors", len(bays.Items), left, Analyse(cat, bays).errors())
	}
	// A corner sofa goes with its back to a wall as a sofa does, what goes before a sofa before its seat, beside its arm.
	for _, mirror := range []bool{false, true} {
		spec, err := NewSpec(cat, "living_room", "rectangle")
		if err != nil {
			t.Fatal(err)
		}
		for _, model := range []string{"corner_sofa", "coffee_table"} {
			spec.Items = append(spec.Items, Item{Kind: ItemPiece, Model: model, Mirror: mirror && model == "corner_sofa"})
			if err := Place(cat, spec, -1); err != nil {
				t.Fatal(err)
			}
		}
		a := Analyse(cat, spec)
		sofa, table := a.Pieces[0], a.Pieces[1].Box.Centre().Sub(a.Pieces[0].Box.Origin)
		seat := (sofa.Box.Length - sofa.Made.Depth) / 2
		if mirror {
			seat += sofa.Made.Depth
		}
		if _, _, ok := a.StandsAt(sofa); !ok {
			t.Errorf("mirrored %v: the corner sofa stands in the open: %+v", mirror, spec.Items[0])
		}
		if along, out := table.Dot(sofa.Box.Dir), table.Dot(sofa.Box.Dir.Left()); math.Abs(along-seat) > 1e-6 || math.Abs(out-(sofa.Made.Depth+0.4+0.3)) > 1e-6 {
			t.Errorf("mirrored %v: the coffee table's middle %.3f along the corner sofa and %.3f out, want %.3f and 400 mm before its seat", mirror, along, out, seat)
		}
	}
}

// cornerUnits is a kitchen 4 by 3 m of a shape of its own with two units in the corner at the end of its first wall.
func cornerUnits(t *testing.T, cat *catalog.Catalog) *Spec {
	t.Helper()
	spec, err := NewSpec(cat, catalog.SpaceKitchen, catalog.ShapeCustom)
	if err != nil {
		t.Fatal(err)
	}
	spec.Room.Outline, spec.Room.Openings = geom.Polygon{pt(0, 0), pt(4, 0), pt(4, 3), pt(0, 3)}, nil
	spec.Runs = []Run{{Wall: 0, Modules: []Module{{Kind: "doors", Width: 0.6, At: 2.8}, {Kind: "doors", Width: 0.6, At: 3.4}}}}
	return spec
}

// A room large enough gets its island: facing the longest run across a work aisle, with no rule about the
// floor round it broken.
func TestIsland(t *testing.T) {
	cat := shipped(t)
	spec, _ := NewSpec(cat, catalog.SpaceKitchen, "rectangle")
	spec.Room.Sizes = map[string]float64{"width": 5.2, "depth": 4.6}
	spec.Room.Openings = spec.Room.Openings[:1]
	spec.Layout = LayoutIsland
	if notes := Arrange(cat, spec); len(notes) > 0 {
		t.Fatalf("notes: %v", notes)
	}
	var island *Run
	for i := range spec.Runs {
		if spec.Runs[i].Wall == Island {
			island = &spec.Runs[i]
		}
	}
	length := 0.0
	if island != nil {
		for _, module := range island.Modules {
			length += module.Width
		}
	}
	if length < 1.8 {
		t.Fatalf("no island of 1.8 m or more in a 5.2 x 4.6 m room: %+v", island)
	}
	for _, check := range Analyse(cat, spec).Checks {
		if check.Rule == "aisle" || check.Severity == Error {
			t.Errorf("%s: %s", check.Rule, check.Message)
		}
	}
	// With no floor for it that is said once, whatever else is left out.
	spec, _ = NewSpec(cat, catalog.SpaceKitchen, "rectangle")
	spec.Room.Sizes, spec.Room.Openings, spec.Layout = map[string]float64{"width": 2.2, "depth": 1.6}, nil, LayoutIsland
	said := 0
	for _, note := range Arrange(cat, spec) {
		if strings.Contains(note, "island") {
			said++
		}
	}
	if said != 1 || len(spec.Runs) == 0 {
		t.Errorf("no floor for an island: said %d times, %d runs", said, len(spec.Runs))
	}
	// Where its only place would be across a doorway, it is left out.
	spec, _ = NewSpec(cat, catalog.SpaceKitchen, "rectangle")
	spec.Room.Sizes = map[string]float64{"width": 4.0, "depth": 3.4}
	spec.Room.Openings = []Opening{{Kind: "window", Wall: 1, Width: 3.4, Height: 2, Sill: 0.2}, {Kind: "window", Wall: 3, Width: 3.4, Height: 2, Sill: 0.2},
		{Kind: "door", Wall: 2, Offset: 1.5, Width: 1, Height: 2}}
	spec.Layout = LayoutIsland
	Arrange(cat, spec)
	for _, check := range Analyse(cat, spec).Checks {
		if check.Severity == Error {
			t.Errorf("beside a doorway: %s", check.Message)
		}
	}
	if len(spec.Runs) == 0 || slices.ContainsFunc(spec.Runs, func(run Run) bool { return run.Wall == Island }) {
		t.Errorf("beside a doorway: runs %+v, want a kitchen with no island", spec.Runs)
	}
}

// Where a window leaves the hood no room the kitchen goes without it; where nothing is without an error, it is
// the fullest kitchen, with no word of anything left out.
func TestArrangeAroundErrors(t *testing.T) {
	cat := shipped(t)
	cat.Kitchen.Arrange.Units.Hob = "cooker"
	spec, _ := NewSpec(cat, catalog.SpaceKitchen, "rectangle")
	spec.Layout, spec.Room.Sizes = LayoutStraight, map[string]float64{"width": 2.4, "depth": 1.6}
	// Over the cooker the hood's bottom is 4 mm lower than it comes: into this window.
	spec.Room.Openings = []Opening{{Kind: "window", Wall: 0, Offset: 0.7, Width: 1.7, Height: 0.504, Sill: 1.0}, {Kind: "window", Wall: 2, Width: 2.4, Height: 2, Sill: 0.2}}
	Arrange(cat, spec)
	if a := Analyse(cat, spec); a.wrong() || a.find("hob") == nil || a.findUpper("hood") != nil {
		t.Errorf("a window behind the hood: %+v, want a cooker, no hood and no error", a.Checks)
	}

	// Windows at either end of both long walls: the base runs pass under them, the tall units stand between them.
	cat = shipped(t)
	spec, _ = NewSpec(cat, catalog.SpaceKitchen, "rectangle")
	spec.Layout, spec.Room.Sizes = LayoutStraight, map[string]float64{"width": 6, "depth": 1.6}
	spec.Room.Openings = nil
	for _, wall := range []int{0, 2} {
		for _, at := range []float64{0.2, 4.6} {
			spec.Room.Openings = append(spec.Room.Openings, Opening{Kind: "window", Wall: wall, Offset: at, Width: 1.2, Height: 1.4, Sill: 0.9})
		}
	}
	Arrange(cat, spec)
	a := Analyse(cat, spec)
	under := slices.ContainsFunc(a.Placed, func(p Placed) bool {
		return p.Kind.Row == catalog.RowBase && slices.ContainsFunc(spec.Room.Openings, func(o Opening) bool {
			return o.Wall == p.Line.Wall && geom.Shares(p.S0, p.S1, o.Offset, o.Offset+o.Width)
		})
	})
	if a.wrong() || a.find("fridge") == nil || !under {
		t.Errorf("windows at the ends of the walls: %+v, want a fridge, base units under a window and no error", a.Checks)
	}

	// The way through an arch stays clear of what the arrangement places, though things may be put there by hand.
	cat = shipped(t)
	spec, _ = NewSpec(cat, catalog.SpaceKitchen, "rectangle")
	spec.Room.Openings[0] = DefaultOpening(cat, "arch", 0, 1.35, spec.Room.Height)
	Arrange(cat, spec)
	a = Analyse(cat, spec)
	way := arches(cat, spec, a.Walls)[0].Zone
	inWay := slices.ContainsFunc(a.Placed, func(p Placed) bool { return geom.RectsOverlap(p.Footprint(), way) }) || slices.ContainsFunc(a.Dining, func(d Dining) bool { return geom.RectsOverlap(d.Table, way) })
	if a.wrong() || a.find("fridge") == nil || inWay {
		t.Errorf("an arch in the middle of a wall: %+v, want a fridge, nothing before the arch and no error", a.Checks)
	}

	cat = shipped(t)
	spec, _ = NewSpec(cat, catalog.SpaceKitchen, "rectangle")
	want := Arrange(cat, spec)
	full := len(spec.Runs[0].Modules) + len(spec.Runs[1].Modules)
	door := spec.Room.Openings[0]
	spec.Room.Openings = append(spec.Room.Openings, door) // one in the other: an error of any plan
	notes := Arrange(cat, spec)
	if got := len(spec.Runs[0].Modules) + len(spec.Runs[1].Modules); got != full || !slices.Equal(notes, want) {
		t.Errorf("with an error in the room itself: %d units and %v, want %d and %v", got, notes, full, want)
	}

	// One note says what it is laid out as, whatever else there was no room for.
	spec, _ = NewSpec(cat, catalog.SpaceKitchen, "rectangle")
	spec.Layout, spec.Room.Openings = LayoutU, []Opening{{Kind: "door", Wall: 1, Offset: 1, Width: 0.8, Height: 2}, {Kind: "door", Wall: 3, Offset: 1, Width: 0.8, Height: 2}}
	notes = slices.DeleteFunc(Arrange(cat, spec), func(note string) bool { return !strings.Contains(note, "laid out") })
	if want := []string{"No three free walls round two corners: laid out along one wall"}; len(spec.Runs) != 1 || !slices.Equal(notes, want) {
		t.Errorf("with a door in the middle of either end: %d runs, %q, want 1 and %q", len(spec.Runs), notes, want)
	}

	// Sockets and switches do not steer it: with a switch behind each unit it laid out at a wall, it lays the kitchen out
	// as before, the advice on them weighing nothing.
	spec, _ = NewSpec(cat, catalog.SpaceKitchen, "rectangle")
	Arrange(cat, spec)
	runs, plain := spec.Clone().Runs, Analyse(cat, spec).Score()
	for _, p := range Analyse(cat, spec).Placed {
		if p.Line.Wall >= 0 && p.Kind.Row == catalog.RowBase && p.Bend() == nil {
			spec.Room.Openings = append(spec.Room.Openings, Opening{Kind: "switch", Wall: p.Line.Wall, Offset: (p.S0+p.S1)/2 - 0.04, Width: 0.08, Height: 0.08, Sill: 0.3})
		}
	}
	a = Analyse(cat, spec)
	behind := slices.ContainsFunc(a.Checks, func(c Check) bool { return c.Rule == plateAdvice })
	if Arrange(cat, spec); !behind || a.Score() != plain || !reflect.DeepEqual(spec.Runs, runs) {
		t.Errorf("switches behind the units: advised %v, score %g of %g, runs kept %v", behind, a.Score(), plain, reflect.DeepEqual(spec.Runs, runs))
	}
}

// A hood over two hobs hangs as high as the one that wants more, whichever comes first.
func TestHoodOverTwoHobs(t *testing.T) {
	cat := shipped(t)
	for _, models := range [][]string{{"gas_60", "induction_60"}, {"induction_60", "gas_60"}} {
		spec := bareRun(t, cat)
		spec.Runs[0].Modules = []Module{{Kind: "cooking", Width: 0.6, At: 0.6, Model: models[0]}, {Kind: "cooking", Width: 0.6, At: 1.2, Model: models[1]},
			{Kind: "chimney_hood", Width: 0.9, At: 0.75}}
		a := Analyse(cat, spec)
		if got, want := a.Uppers[0].Z0-a.Placed[0].Z1, cat.Kitchen.Hood.AboveGas; math.Abs(got-want) > 1e-9 {
			t.Errorf("%v: the hood is %g over them, want %g", models, got, want)
		}
	}
}

// A door's leaf hangs at the end of its opening and stands open on the side it is set to.
func TestLeaf(t *testing.T) {
	for _, example := range []struct {
		hinge, swing  string
		hinges, stand geom.Vec2
	}{
		{"", "", geom.Vec2{X: 1}, geom.Vec2{X: 1, Y: 0.8}},
		{HingeEnd, "", geom.Vec2{X: 1.8}, geom.Vec2{X: 1.8, Y: 0.8}},
		{"", SwingOut, geom.Vec2{X: 1, Y: -0.1}, geom.Vec2{X: 1, Y: -0.9}},
		{HingeEnd, SwingOut, geom.Vec2{X: 1.8, Y: -0.1}, geom.Vec2{X: 1.8, Y: -0.9}},
	} {
		hinges, open, shut := Opening{Offset: 1, Width: 0.8, Hinge: example.hinge, Swing: example.swing}.Leaf(0.1)
		if hinges.Dist(example.hinges) > 1e-9 || open.Dist(example.stand) > 1e-9 || math.Abs(shut.Dist(hinges)-0.8) > 1e-9 {
			t.Errorf("hinge %q, swing %q: hinges %v, open %v, shut %v", example.hinge, example.swing, hinges, open, shut)
		}
	}
}

// A plan the planner cannot build is refused, naming the field.
// A socket of a plan of an earlier version, with nothing listed in its frame, of any height above nothing opens, one a
// hair high too: it has a socket to each square of its height in a row, 100 at most, and the plan lists them then.
func TestPlateGangs(t *testing.T) {
	cat := shipped(t)
	spec, _ := NewSpec(cat, catalog.SpaceKitchen, "rectangle")
	for _, c := range []struct {
		width, height float64
		gangs         int
	}{{0.08, 0.08, 1}, {0.16, 0.08, 2}, {0.16, 0.12, 1}, {0.24, 0.005, 48}, {1.2, 0.01, 100}, {1.2, 1e-9, 100}} {
		o := DefaultOpening(cat, "socket", 0, 0.2, spec.Room.Height)
		o.Width, o.Height, o.Gangs = c.width, c.height, nil
		spec.Room.Openings = []Opening{o}
		if err := spec.Check(cat); err != nil {
			t.Errorf("%g × %g: %v", c.width, c.height, err)
		}
		if spec.Lists(cat); len(spec.Room.Openings[0].Gangs) != c.gangs {
			t.Errorf("%g × %g: %d in a row, want %d", c.width, c.height, len(spec.Room.Openings[0].Gangs), c.gangs)
		}
	}
	// A catalog of an earlier version has no blocks to change them by: the size goes on saying how many there are.
	old := *cat
	old.Blocks = nil
	o := DefaultOpening(&old, "socket", 0, 0.2, spec.Room.Height)
	o.Width = 0.16
	spec.Room.Openings = []Opening{o}
	if spec.Lists(&old); len(spec.Room.Openings[0].Gangs) > 0 || len(Gangs(o)) != 2 {
		t.Errorf("with a catalog of an earlier version %q listed of %q, want none of 2", spec.Room.Openings[0].Gangs, Gangs(o))
	}
}

// What is in a frame, from the left as seen from the room (a wall runs from the right) or from the top: in one as long as
// they are made (80 mm and 71 mm for each more) 71 mm apart, the first 40 mm from the end; in one of another size evenly.
func TestInFrame(t *testing.T) {
	cat := shipped(t)
	for _, c := range []struct {
		width, height float64
		upright       bool
		middles       [][2]float64
	}{
		{0.222, 0.08, false, [][2]float64{{1.182, 1.04}, {1.111, 1.04}, {1.04, 1.04}}},
		{0.08, 0.222, true, [][2]float64{{1.04, 1.182}, {1.04, 1.111}, {1.04, 1.04}}},
		{0.3, 0.1, false, [][2]float64{{1.25, 1.05}, {1.15, 1.05}, {1.05, 1.05}}},
	} {
		o := Opening{Kind: "socket", Offset: 1, Sill: 1, Width: c.width, Height: c.height, Upright: c.upright, Gangs: []string{"socket", "socket", "switch"}}
		for k, g := range InFrame(cat, o) {
			if g.Kind != o.Gangs[k] || math.Abs(g.S-c.middles[k][0]) > 1e-9 || math.Abs(g.Z-c.middles[k][1]) > 1e-9 {
				t.Errorf("%g × %g: %s at %.3f, %.3f, want %s at %v", c.width, c.height, g.Kind, g.S, g.Z, o.Gangs[k], c.middles[k])
			}
		}
	}
}

func TestCheckRefuses(t *testing.T) {
	cat := shipped(t)
	for _, example := range []struct {
		name   string
		change func(*Spec)
		want   string
	}{
		{"a wall the room lacks", func(s *Spec) { s.Room.Openings[0].Wall = 9 }, "room.openings[0].wall is 9"},
		{"a door wider than its wall", func(s *Spec) { s.Room.Openings[0].Width = 9 }, "does not fit wall A"},
		{"a module wider than any", func(s *Spec) { s.Runs[0].Modules[0].Width = 3 }, "runs[0].modules[0].width is 3: from 0.15 to 1.5"},
		{"a base unit too low", func(s *Spec) { s.Runs[0].Modules[0].Height = 0.3 }, ".height is 0.3: from 0.5 to 2.4"},
		{"a tall unit too low", func(s *Spec) { s.Runs[0].Modules[0] = Module{Kind: "pantry", Width: 0.6, Height: 0.9} }, ".height is 0.9: from 1 to 3"},
		{"a built-in fridge lower than its own heights", func(s *Spec) { s.Runs[0].Modules[0] = Module{Kind: "fridge_column", Width: 0.6, Height: 0.4} }, ".height is 0.4: from 0.5 to 3"},
		{"an own finish of no surface", func(s *Spec) { s.Runs[0].Modules[0].Finishes = map[string]catalog.Finish{"door": {Colour: "#a03c32"}} }, "runs[0].modules[0].finishes.door is not a surface"},
		{"an own finish of no texture there is", func(s *Spec) {
			s.Items = append(s.Items, Item{Kind: catalog.KindDining, Model: "table_120", X: 2, Y: 2, Finishes: map[string]catalog.Finish{"table": {Texture: "nothing"}}})
		}, `items[1].finishes.table: "nothing" is not a texture`},
		{"a corner against both walls", func(s *Spec) { s.Runs[0].Modules[0] = Module{Kind: "corner_l", Width: 0.9, Height: 0.7} }, "the worktop sets the height of"},
		{"a unit too far from its wall", func(s *Spec) { s.Runs[0].Modules[0].Gap = 0.5 }, ".gap is 0.5: from 0 to 0.3"},
		{"a base unit hung at a height", func(s *Spec) { s.Runs[0].Modules[0] = Module{Kind: "drawers", Width: 0.6, Bottom: 1.5} }, "runs[0].modules[0].bottom is 1.5: drawers hangs where it comes"},
		{"a shelf lower than the wall cabinets", func(s *Spec) {
			s.Runs[0].Modules = append(s.Runs[0].Modules, Module{Kind: "wall_shelf", Width: 0.6, Bottom: 1})
		}, ".bottom is 1: from 1.408 to"},
		{"a socket of no height", func(s *Spec) {
			s.Room.Openings[1] = DefaultOpening(cat, "socket", 2, 0.2, s.Room.Height)
			s.Room.Openings[1].Height = 0
		}, "room.openings[1].height is 0: a socket is higher than that"},
		{"a window with a switch in it", func(s *Spec) { s.Room.Openings[1].Gangs = []string{"switch"} }, "room.openings[1].gangs [\"switch\"]"},
		{"a socket with switches alone in its frame", func(s *Spec) {
			s.Room.Openings[1] = DefaultOpening(cat, "socket", 2, 0.2, s.Room.Height)
			s.Room.Openings[1].Gangs = []string{"switch", "switch"}
		}, "its kind, socket, is not among them"},
		{"a door in a socket's frame", func(s *Spec) {
			s.Room.Openings[1] = DefaultOpening(cat, "socket", 2, 0.2, s.Room.Height)
			s.Room.Openings[1].Gangs = []string{"socket", "door"}
		}, `room.openings[1].gangs[1] "door" is not one of socket, switch`},
		{"a window with a hinge", func(s *Spec) { s.Room.Openings[1].Hinge = HingeEnd }, "room.openings[1]: hinge"},
		{"a window with a depth", func(s *Spec) { s.Room.Openings[1].Depth = 0.2 }, "room.openings[1].depth is 0.2: a niche's"},
		{"a recess deeper than one may go", func(s *Spec) {
			s.Room.Openings[1] = DefaultOpening(cat, "niche", 2, 0.2, s.Room.Height)
			s.Room.Openings[1].Depth = 1.5
		}, "room.openings[1].depth is 1.5: a niche's, no deeper than its kind's deepest"},
		{"an arch higher in its curve than in all", func(s *Spec) {
			s.Room.Openings[0] = DefaultOpening(cat, "arch", 0, 0.2, s.Room.Height)
			s.Room.Openings[0].Rise = 3
		}, "room.openings[0].rise is 3"},
		{"a bench with chairs", func(s *Spec) {
			s.Items = []Item{{Kind: ItemBench, Model: "nook_150", X: 1, Y: 1, Chairs: []Seat{{}}}}
		}, "items[0]: a bench has no shape and no chairs"},
		{"a table of no size", func(s *Spec) { s.Items = []Item{{Kind: ItemDining, Model: "table_80", Width: 9}} }, "items[0].width is 9: from 0.5 to 3"},
		{"a kettle too high", func(s *Spec) { s.Items = []Item{{Kind: ItemSmall, Model: "kettle", Height: 0.9}} }, "items[0].height is 0.9: from 0.08 to 0.7"},
		{"a kettle with legs", func(s *Spec) { n := 1; s.Items = []Item{{Kind: ItemSmall, Model: "kettle", Legs: &n}} }, "items[0]"},
		{"a kettle of an oven's model", func(s *Spec) { s.Items = []Item{{Kind: ItemSmall, Model: "gas_60"}} }, `items[0].model "gas_60"`},
		{"a table on a level", func(s *Spec) { s.Items = []Item{{Kind: ItemDining, Model: "table_80", Level: 0.9}} }, "items[0]: a dining stands on the floor"},
		{"an unknown module", func(s *Spec) { s.Runs[0].Modules[0].Kind = "oven_hood" }, `"oven_hood" is not a module`},
		{"a model the unit does not take", func(s *Spec) {
			s.Runs[0].Modules[0].Kind, s.Runs[0].Modules[0].Width, s.Runs[0].Modules[0].Model = "sink", 0.6, "gas_60"
		}, `.model "gas_60": sink takes`},
		{"a finish of another surface's use", func(s *Spec) { s.Finishes["walls"] = catalog.Finish{Texture: "floor_oak_planks"} }, "the texture \"floor_oak_planks\" is for floor"},
		{"a run at a wall set free", func(s *Spec) { s.Runs[0].Free = true }, "runs[0].free: a run at a wall stands at it"},
		{"an island of two placed freely", func(s *Spec) {
			s.Runs[0] = Run{Wall: Island, Origin: &Point{X: 1, Y: 1}, Free: true, Modules: []Module{{Kind: "drawers", Width: 0.6}, {Kind: "doors", Width: 0.6, At: 0.6}}}
		}, "runs[0].free: a unit placed freely stands alone, the run has 2"},
		{"a corner unit of two walls off them", func(s *Spec) { s.Runs[0].Modules[0] = Module{Kind: "corner_l", Width: 0.9, Gap: 0.1} }, "gap is 0.1: corner_l stands in its corner"},
		{"a room too small for its cut-out", func(s *Spec) {
			s.Room.Shape = "l_shape"
			s.Room.Sizes = map[string]float64{"width": 2.4, "depth": 2.4, "cut_width": 2.3, "cut_depth": 1}
		}, "keep every wall at least"},
	} {
		spec, _ := NewSpec(cat, catalog.SpaceKitchen, "rectangle")
		Arrange(cat, spec)
		example.change(spec)
		if err := spec.Check(cat); err == nil || !strings.Contains(err.Error(), example.want) {
			t.Errorf("%s: %v, want %q", example.name, err, example.want)
		}
	}
}

// A bare room with one run along wall A: a sink at the start and drawers after it.
func bareRun(t *testing.T, cat *catalog.Catalog) *Spec {
	t.Helper()
	spec, _ := NewSpec(cat, catalog.SpaceKitchen, "rectangle")
	spec.Room.Openings = nil
	spec.Runs = []Run{{Wall: 0, Modules: []Module{{Kind: "sink", Width: 0.6, At: 0.6}, {Kind: "drawers", Width: 0.6, At: 1.2}}}}
	return spec
}

// Hand edits are checked where they land: every way a module can be placed wrong is an error or a
// warning at that module, and a plan placed right has none of them.
func TestEditsAreChecked(t *testing.T) {
	cat := shipped(t)
	window := Opening{Kind: "window", Wall: 0, Offset: 2.0, Width: 1.2, Height: 1.4, Sill: 0.9}
	// radiator is one behind the drawers, its front 140 mm from the wall.
	radiator := Opening{Kind: "radiator", Wall: 0, Offset: 1.3, Width: 0.4, Height: 0.5, Sill: 0.12}
	// door is in wall C, facing the run of wall A across the room; its leaf sweeps 900 mm of floor.
	door := Opening{Kind: "door", Wall: 2, Offset: 2.0, Width: 0.9, Height: 2}
	// facing is a radiator in wall C over x from 1 to 1.6, its front at y 2.66.
	facing := Opening{Kind: "radiator", Wall: 2, Offset: 2.0, Width: 0.6, Height: 0.5, Sill: 0.12}
	run := func(s *Spec, wall int, modules ...Module) { s.Runs = append(s.Runs, Run{Wall: wall, Modules: modules}) }
	// shelf hangs an open shelf over the drawers, its board's top so far under the ceiling.
	shelf := func(s *Spec, under float64) {
		s.Room.Height = 2.7
		s.Runs[0].Modules = append(s.Runs[0].Modules, Module{Kind: "wall_shelf", Width: 0.6, At: 1.2, Bottom: 2.7 - under - cat.Kitchen.WallCabinet.Shelf})
	}
	island := func(s *Spec, kind string, y float64) {
		run(s, Island, Module{Kind: kind, Width: 0.6})
		s.Runs[1].Origin = &Point{X: 1.0, Y: y}
	}
	// free places a unit freely along wall A (or another, onto), so far along it and its back so far off it.
	free := func(s *Spec, kind string, along, off float64, onto ...int) {
		wall := Walls(s.Room)[append(onto, 0)[0]]
		origin := wall.At(along, off)
		s.Runs = append(s.Runs, Run{Wall: Island, Free: true, Origin: &Point{origin.X, origin.Y}, Angle: math.Atan2(wall.Dir.Y, wall.Dir.X) * 180 / math.Pi,
			Modules: []Module{{Kind: kind, Width: 0.6}}})
	}
	// arch puts an arch so wide in wall A, from where the drawers start, after the door in wall C: the second opening.
	arch := func(s *Spec, width float64) {
		s.Room.Openings = []Opening{door, {Kind: "arch", Wall: 0, Offset: 1.2, Width: width, Height: 2.1, Rise: 0.45}}
	}
	// beside puts a cabinet of a depth on wall B by a door in wall C, 500 mm from the corner.
	beside := func(s *Spec, depth float64) {
		s.Room.Openings = []Opening{{Kind: "door", Wall: 2, Offset: 0.5, Width: 0.8, Height: 2}}
		run(s, 1, Module{Kind: "drawers", Width: 0.6, At: 2.1, Depth: depth})
	}
	// corner puts a radiator in wall B 100 mm from its corner with wall C, and a door in C so far from that corner.
	corner := func(s *Spec, from float64) {
		s.Room.Openings = []Opening{{Kind: "door", Wall: 2, Offset: from, Width: 0.8, Height: 2},
			{Kind: "radiator", Wall: 1, Offset: s.Room.Sizes["depth"] - 0.7, Width: 0.6, Height: 0.5, Sill: 0.12}}
	}
	// plate puts a socket or a switch, 80 mm square, on wall A so far along it and its bottom so high, after the door in
	// wall C: the second opening.
	plate := func(s *Spec, kind string, along, sill float64) {
		s.Room.Openings = []Opening{door, {Kind: kind, Wall: 0, Offset: along, Width: 0.08, Height: 0.08, Sill: sill}}
	}
	// room is a bare one of a shape with a cut-out, in metres; 0 for a size its shape has not.
	room := func(s *Spec, shape string, width, depth, cutWidth, cutDepth, cutOffset float64) {
		s.Runs, s.Room.Shape = nil, shape
		s.Room.Sizes = map[string]float64{"width": width, "depth": depth, "cut_width": cutWidth}
		if cutDepth > 0 { // a cut corner has none
			s.Room.Sizes["cut_depth"] = cutDepth
		}
		if shape == "niche" {
			s.Room.Sizes["cut_offset"] = cutOffset
		}
	}
	// cut is a door in the wall a corner cut off makes, hinged at its start or end, opening in or out, by a window there:
	// the corner of a 2.1 m room cut 1.8 m back, so that the wall past the next, short one leans over the door.
	cut := func(s *Spec, hinge, swing string) {
		room(s, "chamfer", 2.1, 2.1, 1.8, 0, 0)
		s.Room.Openings = []Opening{{Kind: "window", Wall: 2, Offset: 1.3, Width: 1.2, Height: 1.4, Sill: 0.9},
			{Kind: "door", Wall: 2, Offset: 0.25, Width: 0.8, Height: 2, Hinge: hinge, Swing: swing}}
	}
	for _, example := range []struct {
		name     string
		change   func(*Spec)
		rule     string // "" for none of the rules below
		severity string
		at       int    // the module of run 0 the check is at, -1 for the other run's, -2 for the second opening (-4: about the first too), -3 for the room
		says     string // what the check says, in part; "" for no matter. Parts joined by " & " each said by one, a part
		// after "!" by none of the rule, one ending "@N" by one about module N of run 0 as well
	}{
		{"placed right", func(*Spec) {}, "", "", 0, ""},
		{"past the wall's end", func(s *Spec) { s.Runs[0].Modules[1].At = 3.3 }, "fit", Error, 1, ""},
		{"onto its neighbour", func(s *Spec) { s.Runs[0].Modules[1].At = 1.0 }, "overlap", Error, 1, ""},
		{"a gap between them", func(s *Spec) { s.Runs[0].Modules[1].At = 1.4 }, "", "", 0, ""},
		{"a wall cabinet over the sink", func(s *Spec) { add(s, "wall_cabinet", 0.6, 0.6) }, "", "", 0, ""},
		{"a wall cabinet in front of a window", func(s *Spec) {
			s.Room.Openings = []Opening{window}
			add(s, "wall_cabinet", 0.6, 2.2)
		}, "blocked", Error, 2, ""},
		{"a wall cabinet beside a window, up to its glass", func(s *Spec) {
			s.Room.Openings = []Opening{window}
			add(s, "wall_cabinet", 0.6, 1.4)
		}, "", "", 0, ""},
		{"drawers under a window", func(s *Spec) { s.Room.Openings = []Opening{window}; add(s, "drawers", 0.6, 2.2) }, "", "", 0, ""},
		{"drawers under a sill lower than the worktop", func(s *Spec) {
			low := window
			low.Sill = 0.85
			s.Room.Openings = []Opening{low}
			add(s, "drawers", 0.6, 2.2)
		}, "sill", Warning, 2, "rises 8 mm over the sill of the window 400 mm from the left of wall A"},
		{"the same measured from the right", func(s *Spec) {
			low := window
			low.Sill = 0.85
			s.Room.Openings, s.MeasureFrom = []Opening{low}, MeasureRight
			add(s, "drawers", 0.6, 2.2)
		}, "sill", Warning, 2, "the window 2000 mm from the right of wall A"},
		{"a pantry before a window", func(s *Spec) { s.Room.Openings = []Opening{window}; add(s, "pantry", 0.6, 2.2) }, "blocked", Error, 2, ""},
		{"drawers round the corner under a window's sill", func(s *Spec) {
			window := window
			window.Offset = 2.2
			s.Room.Openings = []Opening{window}
			run(s, 1, Module{Kind: "drawers", Width: 0.6})
		}, "", "", 0, ""},
		{"drawers round the corner into a low one", func(s *Spec) {
			window := window
			window.Offset, window.Sill = 2.2, 0.85
			s.Room.Openings = []Opening{window}
			run(s, 1, Module{Kind: "drawers", Width: 0.6})
		}, "blocked", Error, -1, ""},
		{"a wall cabinet past the wall's end", func(s *Spec) { add(s, "wall_cabinet", 0.6, 3.2) }, "fit", Error, 2, ""},
		{"a shelf with its board 300 mm under the ceiling", func(s *Spec) { shelf(s, 0.3) }, "", "", 0, ""},
		{"a shelf with its board through the ceiling", func(s *Spec) { shelf(s, -0.01) }, "fit", Error, 2, ""},
		{"a wall cabinet over a window round the corner", func(s *Spec) {
			window := window
			window.Offset = 2.2
			s.Room.Openings = []Opening{window}
			run(s, 1, Module{Kind: "wall_cabinet", Width: 0.6})
		}, "blocked", Error, -1, ""},
		{"two wall cabinets in one place", func(s *Spec) { add(s, "wall_cabinet", 0.6, 0.6); add(s, "wall_shelf", 0.6, 0.9) }, "overlap", Error, 3, ""},
		{"a wall cabinet into a tall unit", func(s *Spec) { add(s, "pantry", 0.6, 0); add(s, "wall_cabinet", 0.6, 0.3) }, "overlap", Error, 3, ""},
		{"a wall cabinet over a fridge higher than its bottom", func(s *Spec) { add(s, "fridge", 0.6, 1.8); add(s, "wall_cabinet", 0.6, 1.8) }, "overlap", Error, 3, ""},
		{"a wall cabinet over a fridge cut down to pass under it", func(s *Spec) {
			add(s, "fridge", 0.6, 1.8)
			s.Runs[0].Modules[2].Height = 1.3
			add(s, "wall_cabinet", 0.6, 1.8)
		}, "", "", 0, ""},
		{"drawers against a radiator", func(s *Spec) { s.Room.Openings = []Opening{radiator} }, "blocked", Error, 1, "140 mm off the wall it stands clear of it"},
		{"drawers off the wall by the radiator's depth", func(s *Spec) {
			s.Room.Openings = []Opening{radiator}
			s.Runs[0].Modules[1].Gap = 0.14
		}, "", "", 0, ""},
		{"drawers under a radiator hung over the worktop", func(s *Spec) {
			radiator := radiator
			radiator.Sill = 1.1
			s.Room.Openings = []Opening{radiator}
		}, "", "", 0, ""},
		{"an island clear of the door's leaf", func(s *Spec) { s.Room.Openings = []Opening{door}; island(s, "drawers", 1.25) }, "", "", 0, ""},
		{"an island in the way of the door", func(s *Spec) { s.Room.Openings = []Opening{door}; island(s, "drawers", 1.4) }, "blocked", Error, -1, ""},
		{"a built-in fridge as low as the one it holds", func(s *Spec) {
			add(s, "fridge_column", 0.6, 2.4)
			s.Runs[0].Modules[2].Height, s.Runs[0].Modules[2].Model = 0.98, "built_in_88"
		}, "", "", 0, ""},
		{"lower than that", func(s *Spec) {
			add(s, "fridge_column", 0.6, 2.4)
			s.Runs[0].Modules[2].Height, s.Runs[0].Modules[2].Model = 0.96, "built_in_88"
		}, "fit", Warning, 2, ""},
		{"the drawers 50 mm from a door", func(s *Spec) {
			s.Room.Openings = []Opening{{Kind: "door", Wall: 0, Offset: 1.85, Width: 0.8, Height: 2}}
		}, "blocked", Error, 1, ""},
		// An arch is a hole in the wall: units stand before it, warned of where too little is left to walk through.
		{"the drawers before an arch, 600 mm of it left", func(s *Spec) { arch(s, 1.2) }, "", "", 0, ""},
		{"with 300 mm left", func(s *Spec) { arch(s, 0.9) }, "ways", Warning, -2, "300 mm left to walk through, 600 mm wanted@1"},
		{"drawers standing free further into the room than one needs to walk past", func(s *Spec) {
			arch(s, 0.9)
			s.Runs[0].Modules = s.Runs[0].Modules[:1]
			free(s, "drawers", 1.3, 0.6)
		}, "", "", 0, ""},
		{"a wall cabinet with nothing behind it to hang on", func(s *Spec) { arch(s, 1.2); add(s, "wall_cabinet", 0.6, 1.4) }, "blocked", Error, 2, "in front of the arch"},
		{"a shallow cabinet beside a door round the corner", func(s *Spec) { beside(s, 0.3) }, "", "", 0, ""},
		{"a deeper one into its passage", func(s *Spec) { beside(s, 0.45) }, "blocked", Error, -1, ""},
		{"a cabinet onto a radiator round the corner", func(s *Spec) {
			s.Room.Openings = []Opening{{Kind: "radiator", Wall: 0, Offset: 3.0, Width: 0.6, Height: 0.5, Sill: 0.12}}
			run(s, 1, Module{Kind: "drawers", Width: 0.6})
		}, "blocked", Error, -1, ""},
		{"a radiator round the corner clear of a door's leaf", func(s *Spec) { corner(s, 0.15) }, "", "", 0, ""},
		{"one in its way", func(s *Spec) { corner(s, 0.05) }, "blocked", Error, -4, ""},
		{"a fridge standing free before a radiator", func(s *Spec) { s.Room.Openings = []Opening{facing}; island(s, "fridge", 2.0) }, "", "", 0, ""},
		{"a fridge standing free over it", func(s *Spec) { s.Room.Openings = []Opening{facing}; island(s, "fridge", 2.1) }, "blocked", Error, -1, ""},
		{"a fridge into the pipes under a boiler", func(s *Spec) {
			add(s, "fridge", 0.6, 1.8)
			s.Runs[0].Modules[2].Height = 1.3
			add(s, "boiler", 0.4, 1.8)
		}, "overlap", Error, 3, ""},
		{"a radiator beside the flue over a boiler, behind it", func(s *Spec) {
			add(s, "boiler", 0.4, 1.8)
			s.Runs[0].Modules[2].Gap, s.Room.Height = 0.2, 2.7
			s.Room.Openings = []Opening{{Kind: "radiator", Wall: 0, Offset: 1.8, Width: 0.4, Height: 0.2, Sill: 2.2}}
		}, "blocked", Error, 2, ""},
		{"a window in a doorway", func(s *Spec) {
			inside := window
			inside.Offset, inside.Width = 1.3, 0.4
			s.Runs, s.Room.Openings = nil, []Opening{{Kind: "arch", Wall: 0, Offset: 1, Width: 1, Height: 2.1}, inside}
		}, "openings", Error, -4, ""},
		{"a door opening into the wall past a cut corner", func(s *Spec) { cut(s, "", "") }, "openings", Error, -2, ""},
		{"one hinged at its other end", func(s *Spec) { cut(s, HingeEnd, "") }, "", "", 0, ""},
		{"one opening out of the room", func(s *Spec) { cut(s, "", SwingOut) }, "", "", 0, ""},
		{"a window of no height", func(s *Spec) {
			flat := window
			flat.Height = 0
			s.Runs, s.Room.Openings = nil, []Opening{door, flat}
		}, "room", Error, -2, ""},
		{"a door off the floor", func(s *Spec) {
			raised := door
			raised.Wall, raised.Sill = 0, 0.2
			s.Runs, s.Room.Openings = nil, []Opening{door, raised}
		}, "room", Error, -2, ""},
		{"a cut-out that fits", func(s *Spec) { room(s, "l_shape", 4.2, 3.4, 1.6, 1, 0) }, "", "", 0, ""},
		{"a cut-out wider than its room", func(s *Spec) { room(s, "l_shape", 4.2, 3.4, 5, 1, 0) }, "room", Error, -3, ""},
		{"a cut-out larger than its room both ways", func(s *Spec) { room(s, "l_shape", 4.2, 3.4, 5, 4, 0) }, "room", Error, -3, ""},
		{"a niche past the end of its wall", func(s *Spec) { room(s, "niche", 3.2, 2.6, 1.8, 0.8, 4) }, "room", Error, -3, ""},
		{"a radiator under a window", func(s *Spec) {
			s.Runs, s.Room.Openings = nil, []Opening{window, {Kind: "radiator", Wall: 0, Offset: window.Offset, Width: 0.6, Height: 0.5, Sill: 0.12}}
		}, "", "", 0, ""},
		{"a corner unit with no room for its door", func(s *Spec) { add(s, "corner", 0.6, 3.0); run(s, 1, Module{Kind: "drawers", Width: 0.6, At: 0.6}) }, "fit", Warning, 2, ""},
		{"a blind corner cabinet with no room for its door", func(s *Spec) {
			add(s, "wall_corner", 0.4, 3.2)
			run(s, 1, Module{Kind: "wall_cabinet", Width: 0.6, At: 0.32}) // in front of its blind end
		}, "fit", Warning, 2, "keeps 80 mm for a door"},
		{"a blind corner cabinet behind a low pantry and the shelf over it, the pantry the deeper", func(s *Spec) {
			add(s, "wall_corner", 0.6, 3.0)
			run(s, 1, Module{Kind: "pantry", Width: 0.6, At: 0.32, Depth: 0.58, Height: 1.6}, Module{Kind: "wall_shelf", Width: 0.6, At: 0.32})
		}, "fit", Warning, 2, "keeps 20 mm for a door"},
		{"a blind corner cabinet over base units round the corner, behind nothing of its height", func(s *Spec) {
			add(s, "wall_corner", 0.6, 3.0)
			run(s, 1, Module{Kind: "drawers", Width: 0.6, At: 0})
		}, "", "", 0, ""},
		{"an L-shaped corner unit in the corner of walls A and B", func(s *Spec) { inCorner(s, "corner_l") }, "", "", 0, ""},
		{"a diagonal one", func(s *Spec) { inCorner(s, "corner_diagonal") }, "", "", 0, ""},
		{"L-shaped corner cabinets over it", func(s *Spec) { inCorner(s, "corner_l"); inCorner(s, "wall_corner_l") }, "", "", 0, ""},
		{"an L-shaped corner unit off its corner", func(s *Spec) { add(s, "corner_l", 0.9, 2.0) }, "fit", Error, 2, "in no corner"},
		{"a diagonal one whose slant runs into the cut-out of an L-shaped room", func(s *Spec) {
			room(s, "l_shape", 3.6, 3.6, 2.9, 2.9, 0) // the room 700 mm wide along walls A and F
			s.Runs = []Run{{Wall: 0, Modules: []Module{{Kind: "corner_diagonal", Width: 0.9}}}}
		}, "fit", Error, 0, "outside the room"},
		{"an L-shaped one there, inside its arms", func(s *Spec) {
			room(s, "l_shape", 3.6, 3.6, 2.9, 2.9, 0)
			s.Runs = []Run{{Wall: 0, Modules: []Module{{Kind: "corner_l", Width: 0.9}}}}
		}, "", "", 0, ""},
		{"one too deep for its doors", func(s *Spec) { inCorner(s, "corner_diagonal"); s.Runs[0].Modules[2].Depth = 0.8 }, "fit", Error, 2, "no room for its doors"},
		{"drawers round the corner into its arm there", func(s *Spec) { inCorner(s, "corner_l"); run(s, 1, Module{Kind: "drawers", Width: 0.6, At: 0.6}) }, "overlap", Error, -1, ""},
		{"drawers round the corner past its arm", func(s *Spec) { inCorner(s, "corner_l"); run(s, 1, Module{Kind: "drawers", Width: 0.6, At: 0.9}) }, "", "", 0, ""},
		{"a window round the corner over its arm, the sill under the worktop", func(s *Spec) {
			low := window
			low.Wall, low.Offset, low.Sill = 1, 0.3, 0.85
			s.Room.Openings = []Opening{low}
			inCorner(s, "corner_diagonal")
		}, "sill", Warning, 2, "rises 8 mm over the sill"},
		{"a door round the corner by its arm", func(s *Spec) {
			s.Room.Openings = []Opening{{Kind: "door", Wall: 1, Offset: 0.95, Width: 0.8, Height: 2}}
			inCorner(s, "corner_l")
		}, "blocked", Error, 2, ""},
		{"a fridge too high for the ceiling", func(s *Spec) { s.Room.Height = 2.2; add(s, "fridge", 0.6, 1.8); s.Runs[0].Modules[2].Height = 2.3 }, "fit", Error, 2, ""},
		{"a sink in a unit not deep enough", func(s *Spec) { s.Runs[0].Modules[0].Depth = 0.45 }, "fit", Warning, 0, ""},
		{"a hob with its hood over it", func(s *Spec) { add(s, "cooking", 0.6, 1.8); add(s, "chimney_hood", 0.6, 1.8) }, "", "", 0, ""},
		{"a hob with its hood in another run of the wall", func(s *Spec) {
			add(s, "cooking", 0.6, 1.8)
			run(s, 0, Module{Kind: "chimney_hood", Width: 0.6, At: 1.8})
		}, "", "", 0, ""},
		{"a hob too far before its hood", func(s *Spec) {
			add(s, "cooking", 0.6, 1.8)
			s.Runs[0].Modules[2].Depth, s.Runs[0].Modules[2].Gap = 1.2, 0.3
			add(s, "chimney_hood", 0.6, 1.8)
		}, "hood", Warning, 2, ""},
		{"a hob with an oven in a unit not deep enough for it", func(s *Spec) {
			add(s, "cooking_oven", 0.6, 1.8)
			s.Runs[0].Modules[2].Depth = 0.53
			add(s, "chimney_hood", 0.6, 1.8)
		}, "fit", Warning, 2, ""},
		{"a hob with no hood over it", func(s *Spec) { add(s, "cooking", 0.6, 1.8) }, "hood", Warning, 2, ""},
		{"a hob placed freely at the wall with no hood over it", func(s *Spec) { free(s, "cooking", 1.8, 0.02) }, "hood", Warning, -1, "No hood above"},
		{"a hob placed freely at the wall with its hood over it", func(s *Spec) { free(s, "cooking", 1.8, 0.02); add(s, "chimney_hood", 0.6, 1.8) }, "", "", 0, ""},
		{"a hob placed freely further off the wall than a unit of its run may stand", func(s *Spec) { free(s, "cooking", 1.8, 0.35) }, "", "", 0, ""},
		{"a hob placed freely at the wall under a window", func(s *Spec) { s.Room.Openings = []Opening{window}; free(s, "cooking", 2.2, 0.02) }, "hob_window", Warning, -1, ""},
		{"a hob placed freely at wall C beside a window there, its hood over it", func(s *Spec) {
			s.Room.Openings = []Opening{{Kind: "window", Wall: 2, Offset: 1.05, Width: 1.2, Height: 1.4, Sill: 0.9}}
			free(s, "cooking", 0.45, 0.02, 2)
			run(s, 2, Module{Kind: "chimney_hood", Width: 0.6, At: 0.45})
		}, "", "", 0, ""},
		{"that hob, a cooker before it in the run", func(s *Spec) {
			s.Room.Openings = []Opening{window}
			add(s, "cooker", 0.6, 0)
			free(s, "cooking", 2.2, 0.02)
		}, "hob_window", Warning, -1, ""},
		{"a sink placed freely at the wall with drawers and a dishwasher beside it", func(s *Spec) {
			s.Runs[0].Modules = s.Runs[0].Modules[1:]
			add(s, "dishwasher", 0.6, 1.8)
			free(s, "sink", 0.6, 0)
		}, "", "", 0, ""},
		{"a sink placed freely off an island, drawers and a dishwasher beside it there", func(s *Spec) {
			s.Runs[0].Modules = s.Runs[0].Modules[1:]
			s.Runs = append(s.Runs, Run{Wall: Island, Origin: &Point{X: 1, Y: 1.2}, Modules: []Module{{Kind: "drawers", Width: 0.6, At: 0.6}, {Kind: "dishwasher", Width: 0.6, At: 1.2}}},
				Run{Wall: Island, Free: true, Origin: &Point{X: 1, Y: 1.2}, Modules: []Module{{Kind: "sink", Width: 0.6}}})
		}, "", "", 0, ""},
		{"a dishwasher 900 mm from the sink", func(s *Spec) { add(s, "dishwasher", 0.6, 2.1) }, "", "", 0, ""},
		{"the dishwasher further along", func(s *Spec) {
			s.Runs[0].Modules = s.Runs[0].Modules[1:]
			add(s, "dishwasher", 0.6, 2.4)
			free(s, "sink", 0.6, 0)
		}, "dishwasher", Warning, 1, "is 1200 mm from the sink"},
		{"drawers placed freely at the wall under a sill lower than the worktop", func(s *Spec) {
			low := window
			low.Sill = 0.85
			s.Room.Openings = []Opening{low}
			free(s, "drawers", 2.2, 0.02)
		}, "sill", Warning, -1, "rises 8 mm over the sill"},
		{"flush with the wall there, as a unit of its run", func(s *Spec) {
			low := window
			low.Sill = 0.85
			s.Room.Openings = []Opening{low}
			free(s, "drawers", 2.2, 0)
		}, "sill", Warning, -1, "rises 8 mm over the sill"},
		{"a tall unit placed freely flush before the window", func(s *Spec) {
			s.Room.Openings = []Opening{window}
			free(s, "pantry", 2.2, 0)
		}, "blocked", Error, -1, "in front of the window"},
		{"a hob with its hood cabinet over it", func(s *Spec) { add(s, "cooking", 0.6, 1.8); add(s, "hood_cabinet", 0.6, 1.8) }, "", "", 0, ""},
		{"a hob raised under its hood cabinet", func(s *Spec) {
			add(s, "cooking", 0.6, 1.8)
			s.Runs[0].Modules[2].Height = 0.9
			add(s, "hood_cabinet", 0.6, 1.8)
		}, "hood", Warning, 3, "508 mm over the hob, 550 mm wanted"},
		{"a wall cabinet over the sink", func(s *Spec) { add(s, "wall_cabinet", 0.6, 0.6) }, "", "", 0, ""},
		{"a sink raised into the way of its tap", func(s *Spec) { s.Runs[0].Modules[0].Height = 1.2; add(s, "wall_cabinet", 0.6, 0.6) }, "overlap", Error, 2, "runs into the tap of the sink"},
		{"a sink raised till its tap passes the ceiling", func(s *Spec) { s.Room.Height = 2.2; s.Runs[0].Modules[0].Height = 2.0 }, "fit", Error, 0, "The tap of the sink is 105 mm too high for the ceiling"},
		{"one raised less, its tap under the ceiling", func(s *Spec) { s.Room.Height = 2.2; s.Runs[0].Modules[0].Height = 1.85 }, "", "", 0, ""},
		{"a gas hob raised till its grates run into the hood cabinet over it", func(s *Spec) {
			s.Runs[0].Modules = append(s.Runs[0].Modules, Module{Kind: "cooking", Width: 0.6, At: 1.8, Model: "gas_60", Height: 1.39})
			add(s, "hood_cabinet", 0.6, 1.8)
		}, "overlap", Error, 3, "runs into the top of the hob"},
		{"an induction one as high, its glass under its hood", func(s *Spec) {
			s.Runs[0].Modules = append(s.Runs[0].Modules, Module{Kind: "cooking", Width: 0.6, At: 1.8, Model: "induction_60", Height: 1.39})
			add(s, "hood_cabinet", 0.6, 1.8)
		}, "hood", Warning, 3, "18 mm over the hob"},
		{"a hood away from the hob", func(s *Spec) {
			add(s, "cooking", 0.6, 1.8)
			add(s, "chimney_hood", 0.6, 0.6)
		}, "hood", Warning, 3, ""},
		{"a socket over the sink", func(s *Spec) { plate(s, "socket", 0.86, 1.06) }, "plates", Warning, -2, "is over the sink@0"},
		{"a socket beside it, too near", func(s *Spec) { plate(s, "socket", 1.22, 1.06) }, "plates", Warning, -2, "from the sink: 300 mm or more keeps it from splashes@0"},
		{"a socket far enough from it", func(s *Spec) { plate(s, "socket", 1.6, 1.06) }, "", "", 0, ""},
		{"a switch beside a hob, too near", func(s *Spec) { add(s, "cooking", 0.6, 1.8); plate(s, "switch", 2.5, 0.86) }, "plates", Warning, -2, "from the hob: 200 mm or more keeps it from the heat@2"},
		{"a socket under the drawers' worktop", func(s *Spec) { plate(s, "socket", 1.4, 0.3) }, "", "", 0, ""},
		{"a switch there", func(s *Spec) { plate(s, "switch", 1.4, 0.3) }, "plates", Warning, -2, "is behind the drawers: out of reach@1"},
		{"a socket with a switch in its frame there", func(s *Spec) {
			plate(s, "socket", 1.4, 0.3)
			s.Room.Openings[1].Width, s.Room.Openings[1].Gangs = 0.151, []string{"socket", "switch"}
		}, "plates", Warning, -2, "Socket and light switch 2049 mm from the left of wall A is behind the drawers: out of reach@1"},
		{"a socket behind a wall cabinet", func(s *Spec) { add(s, "wall_cabinet", 0.6, 1.2); plate(s, "socket", 1.4, 1.6) }, "plates", Warning, -2, "is behind the wall cabinet: out of reach@2"},
		{"a socket behind a chimney hood's cover", func(s *Spec) {
			add(s, "cooking", 0.6, 1.8)
			add(s, "chimney_hood", 0.6, 1.8)
			plate(s, "socket", 2.06, 2.2)
		}, "", "", 0, ""},
		{"a socket behind a fridge standing free", func(s *Spec) { add(s, "fridge", 0.6, 1.8); plate(s, "socket", 2.06, 0.3) }, "", "", 0, ""},
		{"a socket over the sink, its edge behind a fridge standing free", func(s *Spec) { add(s, "fridge", 0.6, 0); plate(s, "socket", 0.59, 1.06) }, "plates", Warning, -2, "sink@0"},
		{"a switch round the corner behind a pantry's side", func(s *Spec) {
			add(s, "pantry", 0.6, s.Room.Sizes["width"]-0.6)
			plate(s, "switch", 0.2, 0.86)
			s.Room.Openings[1].Wall = 1
		}, "plates", Warning, -2, "is behind the tall pantry: out of reach@2"},
		{"a socket mostly over the sink, its edge behind a pantry", func(s *Spec) {
			s.Runs[0].Modules[1] = Module{Kind: "pantry", Width: 0.6, At: 1.2}
			plate(s, "socket", 1.13, 1.06)
		}, "plates", Warning, -2, "sink@0 & is behind the tall pantry: out of reach@1"},
		{"a switch over an open shelf's board", func(s *Spec) { shelf(s, 0.9); plate(s, "switch", 1.6, 1.85) }, "", "", 0, ""},
		{"one behind it", func(s *Spec) { shelf(s, 0.9); plate(s, "switch", 1.6, 1.75) }, "plates", Warning, -2, "out of reach@2"},
		{"a switch behind a bar counter's top at the wall", func(s *Spec) {
			s.Items = []Item{{Kind: ItemBar, Model: "bar_160", X: 2.7, Y: 0.2}}
			plate(s, "switch", 2.5, 0.99)
		}, "plates", Warning, -2, "is behind the bar counter: out of reach@item0"},
		{"one under it", func(s *Spec) {
			s.Items = []Item{{Kind: ItemBar, Model: "bar_160", X: 2.7, Y: 0.2}}
			plate(s, "switch", 2.5, 0.86)
		}, "", "", 0, ""},
		{"a switch beside a door's hinges, where its leaf opens up against the wall", func(s *Spec) {
			plate(s, "switch", 1.5, 0.86)
			s.Room.Openings[1].Wall = 2
		}, "plates", Warning, -4, "when it opens: put it on the handle side"},
		{"a socket there", func(s *Spec) {
			plate(s, "socket", 1.5, 0.86)
			s.Room.Openings[1].Wall = 2
		}, "", "", 0, ""},
		{"a socket with a switch in its frame there, by the hinges", func(s *Spec) {
			plate(s, "socket", 1.45, 0.86)
			s.Room.Openings[1].Wall, s.Room.Openings[1].Width, s.Room.Openings[1].Gangs = 2, 0.151, []string{"socket", "switch"}
		}, "plates", Warning, -4, "when it opens: put it on the handle side"},
		{"a switch 400 mm along wall D from a door's hinges in its corner, the leaf opening up against it", func(s *Spec) {
			plate(s, "switch", 0.36, 0.86)
			s.Room.Openings[0].Offset, s.Room.Openings[0].Hinge = 2.7, HingeEnd
			s.Room.Openings[1].Wall = 3
		}, "plates", Warning, -4, "when it opens: put it on the handle side"},
		{"one on D from where that leaf ends", func(s *Spec) {
			plate(s, "switch", door.Width, 0.86)
			s.Room.Openings[0].Offset, s.Room.Openings[0].Hinge = 2.7, HingeEnd
			s.Room.Openings[1].Wall = 3
		}, "", "", 0, ""},
		{"a switch by its handle, or further from its hinges than its leaf is wide", func(s *Spec) {
			plate(s, "switch", 3.0, 0.86)
			s.Room.Openings = append(s.Room.Openings, Opening{Kind: "switch", Wall: 2, Offset: 1.0, Width: 0.08, Height: 0.08, Sill: 0.86})
			s.Room.Openings[1].Wall = 2
		}, "", "", 0, ""},
		{"a switch beside a chimney hood's chimney, over the hob", func(s *Spec) {
			add(s, "cooking", 0.6, 1.8)
			add(s, "chimney_hood", 0.6, 1.8)
			plate(s, "switch", 1.82, 2.2)
		}, "plates", Warning, -2, "is over the hob@2 & !out of reach"},
		{"a socket behind both a chimney hood's canopy and its chimney, 400 mm high from over its rim", func(s *Spec) {
			add(s, "cooking", 0.6, 1.8)
			add(s, "chimney_hood", 0.6, 1.8)
			hood := Analyse(cat, s).findUpper("hood")
			s.Room.Openings = []Opening{door, {Kind: "socket", Wall: 0, Offset: 2.06, Width: 0.08, Height: 0.4, Sill: hood.Z0 + 0.06}}
		}, "", "", 0, ""},
		{"one past its side", func(s *Spec) {
			add(s, "pantry", 0.6, s.Room.Sizes["width"]-0.6)
			plate(s, "switch", 0.65, 0.86)
			s.Room.Openings[1].Wall = 1
		}, "", "", 0, ""},
		{"a socket in a window", func(s *Spec) {
			s.Room.Openings = []Opening{window, {Kind: "socket", Wall: 0, Offset: 2.4, Width: 0.08, Height: 0.08, Sill: 1.06}}
		}, "openings", Error, -4, "overlaps the window 400 mm from the left of wall A"},
		{"a hob wider than its unit", func(s *Spec) {
			s.Runs[0].Modules = append(s.Runs[0].Modules, Module{Kind: "cooking", Width: 0.6, At: 1.8, Model: "induction_80"}, Module{Kind: "chimney_hood", Width: 0.6, At: 1.8})
		}, "fit", Warning, 2, ""},
	} {
		spec := bareRun(t, cat)
		example.change(spec)
		if err := spec.Check(cat); err != nil {
			t.Fatalf("%s: %v", example.name, err)
		}
		var found, errors []string // errors: where a warning is wanted, none of the rules looked at may say one
		a, parts, unwanted := Analyse(cat, spec), strings.Split(example.says, " & "), false
		heard := make([]bool, len(parts))
		for _, check := range a.Checks {
			// The bare run lacks a fridge and a hob on purpose: those missing are not what these cases are about.
			if check.Rule == "fit" || check.Rule == "overlap" || check.Rule == "blocked" || check.Rule == "hood" || check.Rule == "openings" || check.Rule == "room" || check.Rule == "sill" || check.Rule == "hob_window" || check.Rule == "dishwasher" || check.Rule == "plates" || check.Rule == "ways" {
				said := check.Rule + ": " + check.Message
				if slices.Contains(found, said) {
					t.Errorf("%s: %q said twice", example.name, said)
				}
				found = append(found, said)
				if check.Severity == Error && example.severity == Warning {
					errors = append(errors, said)
				}
				at := example.at == -1 && check.Run == 1 || example.at == -2 && check.Opening == 1 || example.at == -3 && check.Run == -1 && check.Opening == -1 || check.Run == 0 && check.Index == example.at ||
					example.at == -4 && check.Opening == 1 && check.With != nil && *check.With == Ref{Run: -1, Index: -1, Opening: 0, Item: -1}
				for k, part := range parts {
					if not, ok := strings.CutPrefix(part, "!"); ok {
						unwanted = unwanted || check.Rule == example.rule && strings.Contains(check.Message, not)
					} else {
						part, with, about := strings.Cut(part, "@")
						item, isItem := strings.CutPrefix(with, "item")
						index, _ := strconv.Atoi(item)
						ref := Ref{Run: 0, Index: index, Opening: -1, Item: -1}
						if isItem {
							ref = Ref{Run: -1, Index: -1, Opening: -1, Item: index}
						}
						also := !about || check.With != nil && *check.With == ref
						heard[k] = heard[k] || check.Rule == example.rule && check.Severity == example.severity && at && also && strings.Contains(check.Message, part)
					}
				}
			}
		}
		hit := !unwanted
		for k, part := range parts {
			hit = hit && (heard[k] || strings.HasPrefix(part, "!"))
		}
		if example.at == -3 && a.Summary.Area != 0 {
			t.Errorf("%s: a floor of %g m²", example.name, a.Summary.Area)
		}
		switch {
		case example.rule == "" && len(found) > 0:
			t.Errorf("%s: %v, want none", example.name, found)
		case example.rule != "" && !hit:
			t.Errorf("%s: %v, want %s %s at module %d", example.name, found, example.severity, example.rule, example.at)
		case len(errors) > 0:
			t.Errorf("%s: %v, want only warnings", example.name, errors)
		}
	}
}

// What a unit takes of the floor: a base unit of an island has the seating overhang behind it, unless the island was
// set free by hand; an L-shaped corner unit takes its two arms and leaves the square inside them, a diagonal one takes
// the floor up to its slant.
func TestFloorTaken(t *testing.T) {
	cat := shipped(t)
	for _, example := range []struct {
		name    string
		run     Run
		back    float64   // where its floor starts behind its line
		point   geom.Vec2 // a point from its corner (u along wall A, t out from it): taken or not
		takes   bool
		corners int // of its floor's outline
	}{
		{"a base unit of an island", Run{Wall: Island, Origin: &Point{X: 1, Y: 1.5}, Modules: []Module{{Kind: "drawers", Width: 0.6}}}, -IslandBack(cat), geom.Vec2{}, false, 4},
		{"one set free", Run{Wall: Island, Origin: &Point{X: 1, Y: 1.5}, Free: true, Modules: []Module{{Kind: "drawers", Width: 0.6}}}, 0, geom.Vec2{}, false, 4},
		{"an L-shaped corner unit, on its arm", Run{Wall: 0, Modules: []Module{{Kind: "corner_l", Width: 0.9}}}, 0, geom.Vec2{X: 0.5, Y: 0.8}, true, 6},
		{"an L-shaped corner unit, inside its arms", Run{Wall: 0, Modules: []Module{{Kind: "corner_l", Width: 0.9}}}, 0, geom.Vec2{X: 0.7, Y: 0.7}, false, 6},
		{"a diagonal one, before its slant", Run{Wall: 0, Modules: []Module{{Kind: "corner_diagonal", Width: 0.9}}}, 0, geom.Vec2{X: 0.7, Y: 0.7}, true, 5},
		{"a diagonal one, past its slant", Run{Wall: 0, Modules: []Module{{Kind: "corner_diagonal", Width: 0.9}}}, 0, geom.Vec2{X: 0.8, Y: 0.8}, false, 5},
	} {
		spec := bareRun(t, cat)
		spec.Runs = []Run{example.run}
		length := Walls(spec.Room)[0].Length
		if example.run.Wall == 0 {
			spec.Runs[0].Modules[0].At = length - 0.9
		}
		p := Analyse(cat, spec).Placed[0]
		if outline := p.Shape(p.Back, p.Depth); math.Abs(p.Back-example.back) > 1e-9 || len(outline) != example.corners {
			t.Errorf("%s: floor from %g with %d corners, want %g and %d", example.name, p.Back, len(outline), example.back, example.corners)
		}
		if example.run.Wall < 0 {
			continue
		}
		at := p.Line.At(length-example.point.X, example.point.Y)
		takes := slices.ContainsFunc(p.bodies(), func(b body) bool {
			return geom.Overlap(b.outline, rectBody(geom.Rect{Origin: at, Dir: p.Line.Dir, Length: 0.01, Depth: 0.01}, 0, 1).outline)
		})
		if takes != example.takes || p.Bend() == nil || len(p.Arms()) != 2 {
			t.Errorf("%s: takes %v of the floor %v from its corner (bend %v, %d arms), want %v", example.name, example.point, takes, p.Bend(), len(p.Arms()), example.takes)
		}
	}
}

// A check of two openings in each other's way is about both, one check a pair, whichever was put in first, and tells
// one opening from another of its kind by its place.
func TestOpeningsInEachOthersWay(t *testing.T) {
	cat := shipped(t)
	door := func(at float64) Opening { return Opening{Kind: "door", Wall: 0, Offset: at, Width: 0.8, Height: 2} }
	window := Opening{Kind: "window", Wall: 0, Offset: 0.8, Width: 1.2, Height: 1.4, Sill: 0.9}
	radiator := Opening{Kind: "radiator", Wall: 0, Offset: 0.8, Width: 0.8, Height: 0.5, Sill: 0.12}
	recess := func(wall int, at, width, sill, height, depth float64) Opening {
		return Opening{Kind: "niche", Wall: wall, Offset: at, Width: width, Sill: sill, Height: height, Depth: depth}
	}
	for _, example := range []struct {
		name     string
		openings []Opening
		sizes    map[string]float64 // an L-shaped room of these sizes, else a rectangle
		want     []string           // each check of the openings: the opening it is at, the other, and what it says
	}{
		{"a window and a radiator in a recess, a riser in one up to the ceiling", []Opening{window, recess(0, 0.6, 1.6, 0, 2.4, 0.3), radiator,
			recess(2, 1, 0.4, 0, 2.7, 0.2), {Kind: "riser", Wall: 2, Offset: 1.1, Width: 0.1}}, nil, nil},
		{"a recess under a window, a riser through one", []Opening{window, recess(0, 0.6, 1.6, 0.1, 0.7, 0.2),
			recess(2, 1, 0.4, 0, 2, 0.2), {Kind: "riser", Wall: 2, Offset: 1.1, Width: 0.1}}, nil, []string{
			"3 with 2: Water riser 2400 mm from the left of wall C stands half in the recess 2200 mm from the left of wall C: in it whole, at its back, or out of it"}},
		{"a window half in a recess, a door and another recess sharing its stretch", []Opening{recess(0, 1.2, 1.6, 0, 2.4, 0.3), window, door(2.6), recess(0, 2, 0.5, 1, 1, 0.2)}, nil, []string{
			"1 with 0: Window 1600 mm from the left of wall A stands half in the recess 800 mm from the left of wall A: in it whole, at its back, or out of it",
			"2 with 0: Door 200 mm from the left of wall A shares a stretch of its wall with the recess 800 mm from the left of wall A",
			"3 with 0: Recess 1100 mm from the left of wall A shares a stretch of its wall with the recess 800 mm from the left of wall A"}},
		{"recesses at an inside corner, into each other, and not", []Opening{recess(2, 0.2, 0.4, 0, 2, 0.35), recess(3, 0, 0.4, 0, 2, 0.5), recess(3, 0.4, 0.4, 0, 2, 0.5)},
			map[string]float64{"cut_width": 0.6, "cut_depth": 0.8}, []string{
				"1 with 0: Recess 400 mm from the left of wall D goes into the recess 0 mm from the left of wall C behind the corner"}},
		{"there, one over the other", []Opening{recess(2, 0.2, 0.4, 0, 2, 0.35), recess(3, 0, 0.4, 2.05, 0.3, 0.5)}, map[string]float64{"cut_width": 0.6, "cut_depth": 0.8}, nil},
		{"a window over two doors, put in after them", []Opening{door(0.4), door(1.4), window}, nil, []string{
			"2 with 0: Window 1600 mm from the left of wall A shares a stretch of its wall with the door 2400 mm from the left of wall A",
			"2 with 1: Window 1600 mm from the left of wall A shares a stretch of its wall with the door 1400 mm from the left of wall A"}},
		{"put in before them", []Opening{window, door(0.4), door(1.4)}, nil, []string{
			"1 with 0: Door 2400 mm from the left of wall A shares a stretch of its wall with the window 1600 mm from the left of wall A",
			"2 with 0: Door 1400 mm from the left of wall A shares a stretch of its wall with the window 1600 mm from the left of wall A"}},
		{"a radiator before two doors", []Opening{door(0.4), door(1.4), radiator}, nil, []string{
			"2 with 0: Radiator 2000 mm from the left of wall A stands in front of the door 2400 mm from the left of wall A",
			"2 with 1: Radiator 2000 mm from the left of wall A stands in front of the door 1400 mm from the left of wall A"}},
		{"a radiator on an arch, one beside it and one round the corner", []Opening{radiator, {Kind: "arch", Wall: 0, Offset: 1.2, Width: 0.9, Height: 2.1}, {Kind: "radiator", Wall: 0, Offset: 2.2, Width: 0.4, Height: 0.5, Sill: 0.12},
			{Kind: "arch", Wall: 2, Offset: 0, Width: 0.9, Height: 2.1}, {Kind: "radiator", Wall: 1, Offset: 1.8, Width: 0.6, Height: 0.5, Sill: 0.12}}, nil, []string{
			"0 with 1: Radiator 2000 mm from the left of wall A hangs on the arch 1500 mm from the left of wall A, where there is no wall"}},
		{"two radiators before a door", []Opening{door(0.4), {Kind: "radiator", Wall: 0, Offset: 0.3, Width: 0.4, Height: 0.5, Sill: 0.12}, radiator}, nil, []string{
			"1 with 0: Radiator 2900 mm from the left of wall A stands in front of the door 2400 mm from the left of wall A",
			"2 with 0: Radiator 2000 mm from the left of wall A stands in front of the door 2400 mm from the left of wall A"}},
	} {
		spec := bareRun(t, cat)
		if example.sizes != nil {
			spec, _ = NewSpec(cat, catalog.SpaceKitchen, "l_shape")
			maps.Copy(spec.Room.Sizes, example.sizes)
		}
		spec.Runs, spec.Room.Openings = nil, example.openings
		if err := spec.Check(cat); err != nil {
			t.Fatalf("%s: %v", example.name, err)
		}
		var found []string
		for _, check := range Analyse(cat, spec).Checks {
			if check.Rule != "openings" && check.Rule != "blocked" {
				continue
			}
			if check.With == nil || check.With.Run != -1 || check.With.Index != -1 {
				t.Errorf("%s: %q is about %+v as well, not an opening", example.name, check.Message, check.With)
				continue
			}
			found = append(found, fmt.Sprintf("%d with %d: %s", check.Opening, check.With.Opening, check.Message))
		}
		if !slices.Equal(found, example.want) {
			t.Errorf("%s: %q, want %q", example.name, found, example.want)
		}
	}
}

// inCorner puts a corner unit 900 mm (on the wall 600 mm) wide at the end of wall A, in its corner with wall B.
func inCorner(s *Spec, kind string) {
	width := 0.9
	if strings.HasPrefix(kind, "wall_") {
		width = 0.6
	}
	add(s, kind, width, Walls(s.Room)[0].Length-width)
}

func add(s *Spec, kind string, width, at float64) {
	s.Runs[0].Modules = append(s.Runs[0].Modules, Module{Kind: kind, Width: width, At: at})
}

// A tall unit or one standing free that fits into a recess from the floor stands in it, its front no further back than
// the wall, before what is at the recess's back where it comes within the room that thing keeps; anything else stands
// on the wall's line before it, and what is at the recess's back is out of its way.
func TestRecessTakes(t *testing.T) {
	cat := shipped(t)
	for _, example := range []struct {
		name                string
		kind                string
		at                  float64 // along wall A; the recess is from 1.0 to 1.7 there, unless wider
		sill, height, depth float64 // the recess's
		radiator            float64 // the sill of one at its back, 0 for none
		setback, gap, front float64 // the unit's, from the wall's line: a column is 580 mm deep, a free fridge 650
		wide, radiatorAt    float64 // the recess's width and where along the wall the radiator is, if not 0.7 and 1.1
	}{
		{"a built-in fridge in it", "fridge_column", 1.05, 0, 2.4, 0.3, 0, 0.3, -0.3, 0.28, 0, 0},
		{"a free fridge in it", "fridge", 1.05, 0, 2.4, 0.3, 0, 0.3, -0.3, 0.35, 0, 0},
		{"in one deeper than it, its front at the wall, facing the room", "fridge_column", 1.05, 0, 2.4, 1.2, 0, 0.58, -0.58, 0, 0, 0},
		{"drawers before it, a radiator in it at its back", "drawers", 1.05, 0, 2.4, 0.3, 0.12, 0, 0, 0.6, 0, 0},
		{"a column in it before the radiator, 140 mm out", "fridge_column", 1.05, 0, 2.4, 0.3, 0.12, 0.16, -0.16, 0.42, 0, 0},
		{"a cooker in it under the radiator", "cooker", 1.05, 0, 2.4, 0.3, 1.2, 0.3, -0.3, 0.3, 0, 0},
		{"a column wider than its stretch", "fridge_column", 1.3, 0, 2.4, 0.3, 0, 0, 0, 0.58, 0, 0},
		{"a column higher than it", "fridge_column", 1.05, 0, 2, 0.3, 0, 0, 0, 0.58, 0, 0},
		{"one off the floor", "fridge_column", 1.05, 0.1, 2.3, 0.3, 0, 0, 0, 0.58, 0, 0},
		{"a column 50 mm beside the radiator at its back: before it, clear of the room it keeps", "fridge_column", 1.0, 0, 2.4, 0.3, 0.12, 0.16, -0.16, 0.42, 1.2, 1.65},
		{"a column 100 mm beside the radiator at its back: deep in it", "fridge_column", 1.0, 0, 2.4, 0.3, 0.12, 0.3, -0.3, 0.28, 1.2, 1.7},
	} {
		spec := bareRun(t, cat)
		wide, radiatorAt := cmp.Or(example.wide, 0.7), cmp.Or(example.radiatorAt, 1.1)
		spec.Room.Openings = []Opening{{Kind: "niche", Wall: 0, Offset: 1, Width: wide, Sill: example.sill, Height: example.height, Depth: example.depth}}
		if example.radiator > 0 {
			spec.Room.Openings = append(spec.Room.Openings, Opening{Kind: "radiator", Wall: 0, Offset: radiatorAt, Width: 0.5, Sill: example.radiator, Height: 0.5})
		}
		spec.Runs[0].Modules = []Module{{Kind: example.kind, Width: 0.6, At: example.at}}
		if err := spec.Check(cat); err != nil {
			t.Fatalf("%s: %v", example.name, err)
		}
		a := Analyse(cat, spec)
		p := a.Placed[0]
		if math.Abs(p.Setback-example.setback) > 1e-9 || math.Abs(p.Gap-example.gap) > 1e-9 || math.Abs(p.Depth-example.front) > 1e-9 {
			t.Errorf("%s: set back %g, from %g to %g off the wall, want %g, %g to %g", example.name, p.Setback, p.Gap, p.Depth, example.setback, example.gap, example.front)
		}
		for _, check := range a.Checks {
			if check.Severity == Error || check.Rule == "aisle" { // the room is wide open before it
				t.Errorf("%s: %s", example.name, check.Message)
			}
		}
	}
}

// A short cabinet can be previewed, with a warning for the appliance that would not fit.
func TestBaseApplianceHeight(t *testing.T) {
	cat := shipped(t)
	for _, tc := range []struct{ kind, appliance string }{
		{"washer", "washer"}, {"dishwasher", "dishwasher"}, {"cooking_oven", "oven"},
	} {
		module := Module{Kind: tc.kind, Width: 0.6, At: 1.8}
		model := Model(cat, module)
		minimum := cat.Kitchen.Worktop.Thickness
		if tc.appliance == "oven" {
			model, _ = Also(cat, module, tc.appliance)
			minimum += cat.Kitchen.Base.Plinth
		}
		minimum += model.Height
		for _, height := range []float64{0.5, minimum - 0.001, minimum, cat.Kitchen.WorktopTop()} {
			spec := bareRun(t, cat)
			module.Height = height
			spec.Runs[0].Modules = append(spec.Runs[0].Modules, module)
			if err := spec.Check(cat); err != nil {
				t.Fatal(err)
			}
			var warned bool
			for _, check := range Analyse(cat, spec).Checks {
				if check.Rule == "fit" && check.Index == 2 {
					warned = check.Severity == Warning && strings.Contains(check.Message, lower(model.Name)) && strings.Contains(check.Message, mm(minimum)+" high")
					if !warned {
						t.Errorf("%s: unexpected fit check %v", tc.kind, check)
					}
				}
			}
			if warned != (height < minimum-1e-6) {
				t.Errorf("%s at %g: warning %t, minimum %g", tc.kind, height, warned, minimum)
			}
		}
	}
}

func TestLandingBesideFreestandingAppliance(t *testing.T) {
	cat := shipped(t)
	for _, kind := range []string{"fridge", "cooker"} {
		spec := bareRun(t, cat)
		spec.Runs[0].Modules[0].Kind = kind
		spec.Runs[0].Modules[1].Height = 0.7
		spec.Runs[0].Modules = append(spec.Runs[0].Modules, Module{Kind: "doors", Width: 0.6, At: 1.8, Height: 1.1})
		a := Analyse(cat, spec)
		if got := a.landing(&a.Placed[0], 1); math.Abs(got-0.6) > 1e-9 {
			t.Errorf("%s: landing %g, want the first worktop only", kind, got)
		}
	}
}

// A blind corner unit keeps its blind part at the corner nearer it, behind 700 mm deep drawers round that corner 600 mm
// from it, the same each standing in its wall's run or placed freely at its wall (a base unit given a height of its own
// is): at the start of wall A, the drawers on wall D; as near both ends of a 2000 mm wall C, at its end, the drawers on
// D; on one 2001 mm long, whichever end, the same whatever the sums along the wall come to: its start typed, or 401 mm
// from the left corner (startAt in edit.js). A corner put on the straight wall at the unit's end changes nothing.
func TestBlindCornerPlacedFreely(t *testing.T) {
	cat := shipped(t)
	left := func(length, from, width float64) float64 { return length - from - width }
	for _, example := range []struct {
		room, at, width float64 // how wide the room is
		wall            int
		from            float64     // the drawers from the start of wall D
		blind           *[2]float64 // from the unit's start; nil: any, the same in every cell
	}{{3.6, 0, 0.9, 0, 2.8 - 1.2, &[2]float64{0, 0.7}}, {2, 0.4, 1.2, 2, 0.6, &[2]float64{0.9, 1.2}}, {2.001, 0.4, 1.2, 2, 0.6, nil}, {2.001, left(2.001, 0.401, 1.2), 1.2, 2, 0.6, nil}} {
		var first [2]float64
		for k, cell := range []struct {
			free    [2]bool
			divided bool
		}{{}, {free: [2]bool{true, false}}, {free: [2]bool{false, true}}, {free: [2]bool{true, true}}, {divided: true}, {free: [2]bool{true, true}, divided: true}} {
			free := cell.free
			spec := bareRun(t, cat)
			spec.Room.Sizes["width"] = example.room
			walls := Walls(spec.Room)
			if end := example.at + example.width; cell.divided {
				outline := slices.Insert(slices.Clone(Outline(spec.Room)), example.wall+1, walls[example.wall].At(end, 0))
				spec.Room.Shape, spec.Room.Sizes, spec.Room.Outline = catalog.ShapeCustom, nil, outline
				walls = slices.Delete(Walls(spec.Room), example.wall+1, example.wall+2) // by their numbers undivided
			}
			at := func(wall Wall, along float64, module Module, free bool) Run {
				if !free {
					module.At = along
					return Run{Wall: wall.Index, Modules: []Module{module}}
				}
				origin := wall.At(along, 0)
				return Run{Wall: Island, Free: true, Origin: &Point{origin.X, origin.Y}, Angle: math.Atan2(wall.Dir.Y, wall.Dir.X) * 180 / math.Pi, Modules: []Module{module}}
			}
			spec.Runs = []Run{at(walls[example.wall], example.at, Module{Kind: "corner", Width: example.width}, free[0]),
				at(walls[3], example.from, Module{Kind: "drawers", Width: 0.6, Depth: 0.7}, free[1])}
			a := Analyse(cat, spec)
			p := a.Placed[0]
			blind, door := a.Corner(cat, p)
			got := [2]float64{blind.Lo - p.S0, blind.Hi - p.S0}
			if k == 0 {
				first = got
			}
			want := first
			if example.blind != nil {
				want = *example.blind
			}
			if math.Abs(got[0]-want[0]) > 1e-9 || math.Abs(got[1]-want[1]) > 1e-9 || math.Abs(door.Len()+blind.Len()-example.width) > 1e-9 {
				t.Errorf("a %g m room, corner placed freely %v, the drawers %v, the wall divided %v: blind %v from its start, want %v; door %+v", example.room, free[0], free[1], cell.divided, got, want, door)
			}
			for _, check := range a.Checks {
				if check.Rule == "overlap" || check.Rule == "blocked" {
					t.Errorf("a %g m room, corner placed freely %v, the drawers %v: %s", example.room, free[0], free[1], check.Message)
				}
			}
		}
	}
}

// A gap or a change of height interrupts the worktop even between runs.
func TestLandingStopsAtAGap(t *testing.T) {
	cat := shipped(t)
	for _, example := range []struct {
		drawersAt, sinkHeight, drawersHeight float64
		run                                  int
		want                                 float64
	}{
		{1.2, 0, 0, 0, 0.6}, {1.25, 0, 0, 0, 0}, {1.2, 0, 0, 1, 0.6},
		{1.2, 0, 0.7, 0, 0}, {1.2, 0.7, 0.7, 0, 0.6},
		{1.2, 0, 2.4, 1, 0}, {1.2, 1, 1, 1, 0.6},
	} {
		spec := bareRun(t, cat)
		spec.Runs[0].Modules[0].Height = example.sinkHeight
		drawers := &spec.Runs[0].Modules[1]
		drawers.At, drawers.Height = example.drawersAt, example.drawersHeight
		if example.run == 1 {
			moved := *drawers
			moved.Kind = "dishwasher" // the worktop goes on over it
			spec.Runs[0].Modules = spec.Runs[0].Modules[:1]
			spec.Runs = append(spec.Runs, Run{Wall: 0, Modules: []Module{moved}})
		}
		a := Analyse(cat, spec)
		if got := a.landing(a.find("sink"), 1); math.Abs(got-example.want) > 1e-9 {
			t.Errorf("%+v: landing %g", example, got)
		}
	}
	// Past drawers of another run, placed freely between the sink and the rest of its own, the worktop goes on into its
	// own run again: 300 and 600 mm.
	spec := bareRun(t, cat)
	spec.Runs[0].Modules[1].At = 1.5
	wall := Analyse(cat, spec).Walls[0]
	origin := wall.At(1.2, 0)
	spec.Runs = append(spec.Runs, Run{Wall: Island, Free: true, Origin: &Point{origin.X, origin.Y}, Angle: math.Atan2(wall.Dir.Y, wall.Dir.X) * 180 / math.Pi,
		Modules: []Module{{Kind: "drawers", Width: 0.3}}})
	a := Analyse(cat, spec)
	if got := a.landing(a.find("sink"), 1); math.Abs(got-0.9) > 1e-9 {
		t.Errorf("past drawers placed freely: landing %g, want 0.9", got)
	}
}

// With two sinks and two hobs the checks of appliances say the same whichever run comes first: each sink from the
// nearest riser, every hob's worktop beside it (on wall A 300 mm on its shorter side: enough, the longer side being
// the one asked for 380), the sink with its worktop beside it being the one asked for that (the
// other, alone on wall C, a second one), the dishwasher by that one, and the shortest triangle: here two are as long, each
// the other's mirror image, and the same one is drawn.
func TestAppliancesInAnyOrder(t *testing.T) {
	cat := shipped(t)
	spec, _ := NewSpec(cat, catalog.SpaceKitchen, "rectangle")
	spec.Room.Openings = []Opening{{Kind: "riser", Wall: 0, Offset: 0.9, Width: 0.1}}
	main := Run{Wall: 0, Modules: []Module{{Kind: "drawers", Width: 0.6, At: 0}, {Kind: "sink", Width: 0.6, At: 0.6}, {Kind: "dishwasher", Width: 0.6, At: 1.2},
		{Kind: "drawers", Width: 0.6, At: 1.8}, {Kind: "cooking", Width: 0.6, At: 2.4}, {Kind: "drawers", Width: 0.3, At: 3.0}}}
	other := Run{Wall: 2, Modules: []Module{{Kind: "sink", Width: 0.6, At: 0.2}, {Kind: "fridge", Width: 0.6, At: 1.5}, {Kind: "cooking", Width: 0.6, At: 2.8}}}
	want := []string{ // wall:index rule: message
		"2:0 riser: The sink is 3475 mm from the water riser: more than 3000 mm makes a long drain", // the pipe's middle at (950, 70), the sink's back's at (3100, 2800)
		"2:1 landing: Beside the fridge: 0 mm of worktop, 380 mm wanted to put things down",
		"2:2 landing: Beside the hob: 0 mm of worktop at most, 380 mm wanted on one side",
		"2:2 landing: Beside the hob: 0 mm of worktop on one side, 300 mm wanted",
	}
	var legs []Leg
	for _, runs := range [][]Run{{main, other}, {other, main}} {
		spec.Runs = runs
		a, said := Analyse(cat, spec), []string{}
		for _, check := range a.Checks {
			if slices.Contains([]string{"riser", "landing", "prep", "dishwasher", "triangle"}, check.Rule) {
				wall := -1 // of the plan, as a triangle is
				if check.Run >= 0 {
					wall = spec.Runs[check.Run].Wall
				}
				said = append(said, fmt.Sprintf("%d:%d %s: %s", wall, check.Index, check.Rule, check.Message))
			}
		}
		slices.Sort(said)
		if !slices.Equal(said, want) {
			t.Errorf("wall %d first: %q, want %q", runs[0].Wall, said, want)
		}
		if legs == nil {
			legs = a.Triangle.Legs[:]
		} else if !slices.Equal(legs, a.Triangle.Legs[:]) {
			t.Errorf("wall %d first: the triangle %v, want %v", runs[0].Wall, a.Triangle.Legs, legs)
		}
	}
	// That sink 200 mm off wall C, then placed freely just there: its back at (3100, 2600), 3320 mm from the pipe both ways.
	riser := func(spec *Spec) []string {
		var said []string
		for _, check := range Analyse(cat, spec).Checks {
			if check.Rule == "riser" {
				said = append(said, check.Message)
			}
		}
		return said
	}
	off := other
	off.Modules = slices.Clone(other.Modules)
	off.Modules[0].Gap = 0.2
	spec.Runs = []Run{main, off}
	wall := Analyse(cat, spec).Walls[2]
	origin := wall.At(0.2, 0.2)
	free := Run{Wall: Island, Free: true, Origin: &Point{origin.X, origin.Y}, Angle: math.Atan2(wall.Dir.Y, wall.Dir.X) * 180 / math.Pi, Modules: []Module{{Kind: "sink", Width: 0.6}}}
	near := []string{"The sink is 3320 mm from the water riser: more than 3000 mm makes a long drain"}
	if got := riser(spec); !slices.Equal(got, near) {
		t.Errorf("200 mm off wall C: %q, want %q", got, near)
	}
	other.Modules = other.Modules[1:]
	spec.Runs = []Run{main, other, free}
	if got := riser(spec); !slices.Equal(got, near) {
		t.Errorf("placed freely there: %q, want %q", got, near)
	}
	// A sink whose back's middle is 3000 mm along wall A from the pipe's, as far as it may be, the sum coming a hair over.
	spec.Room.Openings = []Opening{{Kind: "riser", Wall: 0, Offset: 0.35, Width: 0.1}}
	spec.Runs = []Run{{Wall: 0, Modules: []Module{{Kind: "sink", Width: 0.6, At: 3.1, Gap: 0.07}}}}
	if got := riser(spec); len(got) > 0 {
		t.Errorf("3000 mm from the pipe: %q, want nothing", got)
	}
}

// The arrangement hangs the hood it places over the hob and wall cabinets over the base units, none in
// front of a window or a door.
func TestArrangeHangs(t *testing.T) {
	cat := shipped(t)
	for _, hood := range []string{"chimney_hood", "hood_cabinet", catalog.None} {
		cat.Kitchen.Arrange.Units.Hood = hood
		spec, _ := NewSpec(cat, catalog.SpaceKitchen, "rectangle")
		Arrange(cat, spec)
		a := Analyse(cat, spec)
		if len(a.Uppers) == 0 {
			t.Errorf("hood %s: nothing hung on the walls", hood)
		}
		for _, check := range a.Checks {
			if check.Rule == "blocked" || check.Rule == "overlap" || check.Rule == "hood" && hood != catalog.None {
				t.Errorf("hood %s: %s", hood, check.Message)
			}
		}
		up, hob := a.findUpper("hood"), a.find("hob")
		switch {
		case hood == catalog.None && up != nil:
			t.Errorf("no hood placed, %s hung", up.Name)
		case hood != catalog.None && (up == nil || hob == nil || up.Module.Kind != hood || shared(up, hob) <= 0):
			t.Errorf("hood %s: not hung over the hob: %+v", hood, up)
		}
	}
}

// A table's chairs: the ones its model comes with face it pushed in, apart; chairs set by hand stand where
// they say in the table's frame, moving and turning with it; a chair outside the room or on the units is
// an error at that chair.
func TestChairs(t *testing.T) {
	cat := shipped(t)
	models := slices.Clone(cat.Appliances.Values["dining"].Options)
	if err := CheckSeats(cat); err != nil {
		t.Errorf("tables and bar counters with as many chairs and stools as fit: %v", err)
	}
	for _, crowd := range []struct {
		kind  string
		model int
		want  string
	}{{"dining", 1, "appliances.dining.options[1].seats: table_120"}, {"bar", 0, "appliances.bar.options[0].seats: bar_160 has no room round it for 8 seats"}} {
		crowded := shipped(t)
		crowded.Appliances.Values[crowd.kind].Options[crowd.model].Seats = 8
		if err := CheckSeats(crowded); err == nil || !strings.Contains(err.Error(), crowd.want) {
			t.Errorf("a %s with more than fit: %v", crowd.kind, err)
		}
	}
	for _, seats := range []int{5, 6} { // the ends of a long table and odd counts, which the catalog may lack
		long := models[0]
		long.ID, long.Seats, long.Width = "", seats, 1.8
		across := long
		across.Width, across.Depth = long.Depth, long.Width
		models = append(models, long, across)
	}
	for _, option := range models {
		table := geom.Rect{Origin: geom.Vec2{X: 1, Y: 1}, Dir: geom.Vec2{X: 1}, Length: option.Width, Depth: option.Depth}
		seats := DefaultSeats(cat, option)
		if len(seats) != option.Seats {
			t.Errorf("%s: %d chairs for %d seats", option.Name, len(seats), option.Seats)
		}
		for c, seat := range seats {
			chair := SeatRect(SeatSize(cat, ItemDining), table, seat)
			towards := table.Centre().Sub(chair.Centre())
			if chair.Dir.Left().Dot(towards) <= 0 || !geom.RectsOverlap(chair, table) {
				t.Errorf("%s, %d seats: chair %d does not face the table pushed in", option.Name, option.Seats, c)
			}
			for other := range c {
				if geom.RectsOverlap(chair, SeatRect(SeatSize(cat, ItemDining), table, seats[other])) {
					t.Errorf("%s, %d seats: chairs %d and %d overlap", option.Name, option.Seats, other, c)
				}
			}
		}
	}

	spec, _ := NewSpec(cat, catalog.SpaceKitchen, "rectangle")
	spec.Runs = nil
	spec.Items = []Item{{Kind: ItemDining, Model: "table_120", X: 1.8, Y: 1.4}}
	defaults := Analyse(cat, spec).Dining[0].Chairs
	spec.Items[0].Chairs = DefaultSeats(cat, Furniture(cat, spec.Items[0]))
	if got := Analyse(cat, spec).Dining[0].Chairs; !sameRects(got, defaults) {
		t.Error("the model's chairs set by hand stand elsewhere than the model's own")
	}
	spec.Items[0].Chairs = []Seat{}
	if got := len(Analyse(cat, spec).Dining[0].Chairs); got != 0 {
		t.Errorf("%d chairs at a table set to have none", got)
	}
	spec.Items[0].Chairs = []Seat{{X: 0, Y: -0.6, Facing: 90}}
	spec.Items[0].Angle = 90
	chair := Analyse(cat, spec).Dining[0].Chairs[0].Centre()
	if math.Abs(chair.X-2.4) > 1e-9 || math.Abs(chair.Y-1.4) > 1e-9 {
		t.Errorf("a chair 600 mm before a table turned 90° stands at %v, want (2.4, 1.4)", chair)
	}

	// A table has one warning, of the chair with the least room behind it that stands right.
	spec = bareRun(t, cat)
	// The one at the end, its middle on the table's edge, has the wall nearer behind it than the other the units.
	wrong, tight, close := Seat{X: 2.5, Facing: 180}, Seat{X: -0.6, Facing: 0}, Seat{X: 0.2, Y: -0.7, Facing: 90}
	for _, seats := range [][]Seat{{wrong, tight, close}, {close, tight, wrong}} {
		spec.Items = []Item{{Kind: ItemDining, Model: "table_120", X: 1.0, Y: 1.6, Chairs: seats}}
		var found []Check
		for _, check := range Analyse(cat, spec).Checks {
			if check.Rule == "dining" {
				found = append(found, check)
			}
		}
		if len(found) != 2 || found[0].Severity != Error || seats[found[0].Chair] != wrong || found[1].Severity != Warning || seats[found[1].Chair] != tight {
			t.Errorf("%v: %+v, want an error at the first and one warning", seats, found)
		}
	}

	for _, example := range []struct {
		name string
		seat Seat
		want string
	}{
		{"with room behind it", Seat{X: 0, Y: 0.7, Facing: -90}, ""},
		{"with the units close behind it", Seat{X: 0, Y: -0.7, Facing: 90}, "Behind a chair: 600 mm from the table to a wall or a unit, 800 mm wanted to pull it out and sit"},
		{"its back to the table", Seat{X: 0, Y: -0.7, Facing: -90}, ""},
		{"through a wall", Seat{X: 0, Y: -1.5, Facing: 90}, "A chair stands outside the room"},
		{"on the units", Seat{X: -1.2, Y: -1.0, Facing: 90}, "A chair stands on the units"},
		{"pushed in past its middle", Seat{X: 0, Y: 0.3, Facing: -90}, "A chair stands on a table"},
	} {
		spec := bareRun(t, cat)
		spec.Items = []Item{{Kind: ItemDining, Model: "table_120", X: 1.8, Y: 1.6, Chairs: []Seat{example.seat}}}
		if err := spec.Check(cat); err != nil {
			t.Fatalf("%s: %v", example.name, err)
		}
		var found []string
		for _, check := range Analyse(cat, spec).Checks {
			if check.Rule == "dining" && check.Chair >= 0 {
				found = append(found, check.Message)
				if check.Item != 0 || check.Chair != 0 || (check.Severity == Error) != strings.HasPrefix(check.Message, "A chair") {
					t.Errorf("%s: %q is at table %d, chair %d, a %s", example.name, check.Message, check.Item, check.Chair, check.Severity)
				}
			}
		}
		if want := []string{example.want}; example.want == "" && len(found) > 0 || example.want != "" && !slices.Equal(found, want) {
			t.Errorf("%s: %v, want %q", example.name, found, example.want)
		}
	}
}

// A corner bench with its table in a corner of a bare room, the table's top over the seats' edges, breaks no
// rule; put wrong, each piece is an error at its item.
func TestBench(t *testing.T) {
	cat := shipped(t)
	const bench, table = 0, 1
	// use is the catalog a row is analysed with: as shipped, unless the row says otherwise.
	use, high := cat, highBacked(t)
	for _, example := range []struct {
		name   string
		change func(*Spec)
		item   int
		want   string // "" for no check of the furniture
	}{
		{"in the corner", func(*Spec) {}, 0, ""},
		{"a round table in it", func(s *Spec) { s.Items[table].Shape, s.Items[table].Width = catalog.ShapeRound, 0.6 }, 0, ""},
		{"the table over the seats", func(s *Spec) { s.Items[table].X -= 0.1 }, table, "The table stands on a bench"},
		{"the bench through the wall", func(s *Spec) { s.Items[bench].X -= 0.1 }, bench, "The bench stands outside the room"},
		{"a longer bench onto the units", func(s *Spec) {
			s.Items[bench].Width, s.Items[bench].X = 2.2, 1.1
			s.Runs = []Run{{Wall: 0, Modules: []Module{{Kind: "drawers", Width: 0.6, At: 2.1}}}}
		}, bench, "The bench stands on the units"},
		{"a high-backed bench under a wall cabinet", func(s *Spec) {
			use = high
			s.Runs = []Run{{Wall: 0, Modules: []Module{{Kind: "wall_cabinet", Width: 0.6, At: 0.2}}}}
		}, bench, "The bench stands on the units"},
		{"the bench before the radiator", func(s *Spec) { s.Room.Openings = []Opening{DefaultOpening(cat, "radiator", 0, 0.3, s.Room.Height)} }, bench, "The bench stands in the way of the radiator 2500 mm from the left of wall A"},
		{"a round table by the corner of a unit", func(s *Spec) {
			s.Runs = []Run{{Wall: 0, Modules: []Module{{Kind: "drawers", Width: 0.6}}}}
			s.Items = []Item{{Kind: ItemDining, Model: "round_100", X: 1, Y: 1, Chairs: []Seat{}}}
		}, 0, ""},
		{"a round table onto it", func(s *Spec) {
			s.Runs = []Run{{Wall: 0, Modules: []Module{{Kind: "drawers", Width: 0.6}}}}
			s.Items = []Item{{Kind: ItemDining, Model: "round_100", X: 0.9, Y: 0.9, Chairs: []Seat{}}}
		}, 0, "The table stands on the units"},
		{"a table's top over a low radiator, its legs clear", func(s *Spec) {
			s.Room.Openings = []Opening{DefaultOpening(cat, "radiator", 0, 0.5, s.Room.Height)}
			s.Items = []Item{{Kind: ItemDining, Model: "nook_90", X: 1, Y: 0.37}}
		}, 0, ""},
		{"its legs on it", func(s *Spec) {
			s.Room.Openings = []Opening{DefaultOpening(cat, "radiator", 0, 0.5, s.Room.Height)}
			s.Items = []Item{{Kind: ItemDining, Model: "nook_90", X: 1, Y: 0.33}}
		}, 0, "The table stands in the way of the radiator 2300 mm from the left of wall A"},
		{"an oval table turned clear of a unit its box would meet", func(s *Spec) {
			s.Runs = []Run{{Wall: 0, Modules: []Module{{Kind: "drawers", Width: 0.6}}}}
			s.Items = []Item{{Kind: ItemDining, Model: "oval_140", X: 1.2, Y: 1.0, Angle: 135, Chairs: []Seat{}}}
		}, 0, ""},
		{"the table before a door", func(s *Spec) {
			s.Room.Openings = []Opening{DefaultOpening(cat, "door", 3, 1.7, s.Room.Height)}
			s.Items = s.Items[table:]
			s.Items[0].X = 0.5
		}, 0, "The table stands in the way of the door 300 mm from the left of wall D"},
	} {
		spec := bareRun(t, cat)
		spec.Runs = nil
		// The seats are 450 mm deep: the table's edges reach 80 mm over them.
		spec.Items = []Item{{Kind: ItemBench, Model: "nook_150", X: 0.75, Y: 0.55}, {Kind: ItemDining, Model: "nook_90", X: 0.37 + 0.45, Y: 0.37 + 0.3}}
		use = cat
		example.change(spec)
		if err := spec.Check(use); err != nil {
			t.Fatalf("%s: %v", example.name, err)
		}
		var found []string
		for _, check := range Analyse(use, spec).Checks {
			if check.Rule == "dining" {
				found = append(found, fmt.Sprintf("%d: %s", check.Item, check.Message))
			}
		}
		if want := fmt.Sprintf("%d: %s", example.item, example.want); example.want == "" && len(found) > 0 || example.want != "" && !slices.Equal(found, []string{want}) {
			t.Errorf("%s: %v, want %q", example.name, found, want)
		}
	}
}

// A bar counter in the rectangle room as it comes (a window over a radiator in wall C, the riser in wall D) stands on
// its legs, on brackets at a wall and on units: put wrong or held badly, each row has its errors and warnings at it.
func TestBar(t *testing.T) {
	cat := shipped(t)
	mid := func(model string) Item { return Item{Kind: ItemBar, Model: model, X: 1.8, Y: 1.4} }
	// atWall has a counter's back to wall C, its middle at x 1.8: under the window and over the radiator.
	atWall := func(model string) Item {
		item := mid(model)
		item.Y, item.Angle = 2.8-Furniture(cat, item).Depth/2, 180
		return item
	}
	with := func(item Item, change func(*Item)) Item { change(&item); return item }
	legs := func(n int) *int { return &n }
	// drawers are base units along wall B from y 0.6 to 2.2, their worktop's top 858 mm high.
	drawers := []Run{{Wall: 1, Modules: []Module{{Kind: "drawers", Width: 0.8, At: 0.6}, {Kind: "drawers", Width: 0.8, At: 1.4}}}}
	onUnits := func(height float64) Item {
		return Item{Kind: ItemBar, Model: "counter_160", X: 3.6 - 0.25, Y: 1.4, Angle: 90, Height: height, Legs: legs(0), Chairs: []Seat{}}
	}
	for _, example := range []struct {
		name string
		item Item
		runs []Run
		want []string // "rule severity: the start of the message", of each check of the furniture
	}{
		{"its top under the sill, over the radiator, held at the wall", atWall("counter_160"), nil, nil},
		{"held by brackets alone", with(atWall("counter_160"), func(i *Item) { i.Legs = legs(0) }), nil, nil},
		{"its top before the window", atWall("bar_160"), nil, []string{"bar warning: The bar counter rises 150 mm over the sill of the window"}},
		{"99 mm over the radiator", with(atWall("counter_160"), func(i *Item) { i.Height, i.Chairs = 0.759, []Seat{} }), nil, []string{"bar warning: The bar counter is 99 mm over the radiator"}},
		{"100 mm over it", with(atWall("counter_160"), func(i *Item) { i.Height, i.Chairs = 0.76, []Seat{} }), nil, nil},
		{"a leg before the radiator", with(atWall("counter_160"), func(i *Item) { i.Depth, i.Y, i.X, i.Chairs = 0.25, 2.8-0.125, 1.4, []Seat{} }), nil,
			[]string{"dining error: The bar counter stands in the way of the radiator"}},
		// The knees, at the height of a stool's seat, pass over a radiator under a counter of 900 mm (the first row) and
		// run into it under one of 760 mm; a wall and a unit stop them at any height.
		{"a low counter's stools before the radiator", with(atWall("counter_160"), func(i *Item) { i.Height = 0.76 }), nil, []string{"dining warning: Before a stool: 360 mm for the knees"}},
		{"a shallow counter at a wall", Item{Kind: ItemBar, Model: "bar_160", X: 3.6 - 0.14, Y: 1.4, Angle: 90, Depth: 0.28}, nil, []string{"dining warning: Before a stool: 280 mm for the knees"}},
		{"on two legs in the open", mid("bar_160"), nil, nil},
		{"on nothing", with(mid("bar_160"), func(i *Item) { i.Legs = legs(0) }), nil, []string{"bar error: The bar counter stands on nothing"}},
		{"a rounded one on one leg", mid("bar_rounded_140"), nil, []string{"bar warning: An end of the bar counter reaches 1300 mm past its last leg or bracket: from 300 mm"}},
		{"too long between its legs", with(mid("bar_160"), func(i *Item) { i.Width = 3.4 }), nil, []string{"bar warning: The bar counter goes 3200 mm between two of its legs or brackets: 1600 mm at most"}},
		{"its legs in one another", with(mid("bar_arc_160"), func(i *Item) { i.Width, i.Depth, i.Legs, i.Leg, i.Chairs = 0.6, 0.3, legs(6), "post", []Seat{} }), nil,
			[]string{"bar error: The bar counter's legs stand in one another"}},
		{"a stool clear of its legs", with(mid("bar_160"), func(i *Item) { i.Chairs = []Seat{{X: 0, Y: 0.21, Facing: -90}} }), nil, nil},
		{"a stool in a leg, its middle off the top", with(mid("bar_160"), func(i *Item) { i.Chairs = []Seat{{X: -0.7, Y: 0.21, Facing: -90}} }), nil,
			[]string{"dining error: A stool stands on a bar counter"}},
		{"resting on base units", onUnits(0.898), drawers, nil},
		{"its stools' knees at their worktop, the seat as high as its underside", with(onUnits(1.10), func(i *Item) { i.Depth, i.X, i.Width, i.Legs, i.Chairs = 0.8, 3.6-0.4, 2.4, nil, nil }), drawers,
			[]string{"dining warning: Before a stool: 200 mm for the knees"}},
		{"its stools' knees at them", with(onUnits(0.898), func(i *Item) { i.Depth, i.X, i.Chairs = 0.8, 3.6-0.4, nil }), drawers, []string{"dining warning: Before a stool: 200 mm for the knees"}},
		{"over them", onUnits(1.05), drawers, []string{"bar error: The bar counter stands on nothing"}},
		// A stool's middle may come up to the edge of the top, no further, where two of its parts meet too; behind one at the
		// edge, the room is from there. Before one at the end panel, the panel stops the knees.
		{"a stool's middle at its edge", with(mid("bar_160"), func(i *Item) { i.Chairs = []Seat{{X: 0, Y: 0.2, Facing: -90}} }), nil, nil},
		{"a stool where two parts of a half-moon meet", with(mid("bar_arc_160"), func(i *Item) { i.Legs, i.Chairs = legs(2), []Seat{{X: 0, Y: 0.3, Facing: -90}} }), nil,
			[]string{"dining error: A stool stands on a bar counter"}},
		{"a stool at its end panel", with(mid("bar_160"), func(i *Item) { i.Leg, i.Chairs = "panel", []Seat{{X: 0.8 + 0.25, Y: 0, Facing: 180}} }), nil,
			[]string{"dining warning: Before a stool: 0 mm for the knees"}},
		{"a half-moon on end panels, its back at wall B", Item{Kind: ItemBar, Model: "bar_arc_160", X: 3.6 - 0.4, Y: 1.4, Angle: 90, Leg: "panel", Legs: legs(2), Chairs: []Seat{}}, nil, nil},
		// Its middle line's end stretches are shorter than the panels stand in from its ends.
		{"a small half disc on two end panels", Item{Kind: ItemBar, Model: "bar_arc_160", Width: 0.6, Depth: 0.3, X: 1.8, Y: 1.4, Leg: "panel", Legs: legs(2), Chairs: []Seat{}}, nil, nil},
		{"a small half disc on one end panel", Item{Kind: ItemBar, Model: "bar_arc_160", Width: 0.6, Depth: 0.3, X: 1.8, Y: 1.4, Leg: "panel", Legs: legs(1), Chairs: []Seat{}}, nil,
			[]string{"bar warning: An end of the bar counter reaches 451 mm past its last leg"}}, // round half its middle line, 150 mm out, less 20
		{"held by brackets 50 mm off a wall", Item{Kind: ItemBar, Model: "bar_160", X: 3.6 - 0.05 - 0.2, Y: 1.4, Angle: 90, Legs: legs(0), Chairs: []Seat{}}, nil, nil},
		{"its top through the riser", Item{Kind: ItemBar, Model: "bar_160", X: 0.2, Y: 1.9, Angle: 270}, nil, []string{"dining error: The bar counter stands in the way of the water riser"}},
		// What holds it up is told whatever else is wrong with it: moved clear of the rest, it has the error it had.
		{"on no legs, a stool where two parts of a half-moon meet", with(mid("bar_arc_160"), func(i *Item) { i.Legs, i.Chairs = legs(0), []Seat{{X: 0, Y: 0.3, Facing: -90}} }), nil,
			[]string{"dining error: A stool stands on a bar counter", "bar error: The bar counter stands on nothing"}},
		{"its legs in one another, through the riser", with(mid("bar_arc_160"), func(i *Item) {
			i.X, i.Y, i.Angle, i.Width, i.Depth, i.Legs, i.Leg, i.Chairs = 0.16, 1.75, 270, 0.6, 0.3, legs(6), "post", []Seat{}
		}), nil, []string{"dining error: The bar counter stands in the way of the water riser", "bar error: The bar counter's legs stand in one another"}},
	} {
		spec, _ := NewSpec(cat, catalog.SpaceKitchen, "rectangle")
		spec.Runs, spec.Items = example.runs, []Item{example.item}
		spec.Room.Openings[3].Offset = 1.0 // the riser at y 1.75
		if err := spec.Check(cat); err != nil {
			t.Fatalf("%s: %v", example.name, err)
		}
		var found []string
		a := Analyse(cat, spec)
		for _, bar := range a.Bars { // whatever else: its legs under its top, its end panels flush with its ends
			// the edges of its top a point stands on
			edges := func(p geom.Vec2) []int {
				var on []int
				for i, q := range bar.Outline {
					if geom.SegmentDist(p, q, bar.Outline[(i+1)%len(bar.Outline)]) < 1e-9 {
						on = append(on, i)
					}
				}
				return on
			}
			ends := map[int]geom.Vec2{len(bar.Legs) - 1: bar.Path[len(bar.Path)-1]}
			if len(bar.Legs) > 1 {
				ends[0] = bar.Path[0]
			}
			if bar.Shape == catalog.BarRounded {
				delete(ends, len(bar.Legs)-1) // its right panel stands where its round begins
			}
			for i, leg := range bar.Legs {
				if out := slices.IndexFunc(leg.Outline, func(p geom.Vec2) bool { return edges(p) == nil && !geom.Polygon(bar.Outline).Contains(p) }); out >= 0 {
					t.Errorf("%s: a leg out of the top at %v", example.name, leg.Outline[out])
				}
				end, at := ends[i]
				if !at || spec.Items[bar.Item].Leg != "panel" {
					continue
				}
				edge := edges(end)
				if flush := slices.DeleteFunc(slices.Clone(leg.Outline), func(p geom.Vec2) bool { return len(edge) != 1 || !slices.Contains(edges(p), edge[0]) }); len(flush) < 2 {
					t.Errorf("%s: an end panel short of its end at %v: %v", example.name, end, leg.Outline)
				}
			}
		}
		for _, check := range a.Checks {
			if check.Rule == "dining" || check.Rule == "bar" {
				found = append(found, fmt.Sprintf("%s %s: %s", check.Rule, check.Severity, check.Message))
			}
		}
		if len(found) != len(example.want) || slices.ContainsFunc(example.want, func(want string) bool {
			return !slices.ContainsFunc(found, func(f string) bool { return strings.HasPrefix(f, want) })
		}) {
			t.Errorf("%s: %q, want %q", example.name, found, example.want)
		}
	}
}

// Small appliances: what each stands on, how high, and what is said of one that stands wrong. The run along wall A: a
// tall pantry, drawers, a sink, drawers, their worktops 600 mm deep and 858 mm high; over the last ones two shelves, their
// boards' tops at 1425 and 1825 mm, and a wall cabinet over the first; an electric cooker, its glass level with its top; a
// table in the room. Nothing else is said of it: no error, whatever they stand in.
func TestSmall(t *testing.T) {
	cat := shipped(t)
	runs := []Run{{Wall: 0, Modules: []Module{{Kind: "pantry", Width: 0.6, At: 0}, {Kind: "drawers", Width: 0.8, At: 0.6}, {Kind: "sink", Width: 0.6, At: 1.4}, {Kind: "drawers", Width: 0.8, At: 2}, {Kind: "cooker", Width: 0.6, At: 2.8},
		{Kind: "wall_cabinet", Width: 0.8, At: 0.6}, {Kind: "wall_shelf", Width: 0.8, At: 2, Bottom: 1.41}, {Kind: "wall_shelf", Width: 0.8, At: 2, Bottom: 1.81}}}}
	table := Item{Kind: ItemDining, Model: "table_80", X: 1.5, Y: 1.8, Chairs: []Seat{}}
	small := func(model string, x, y float64) Item { return Item{Kind: ItemSmall, Model: model, X: x, Y: y} }
	with := func(item Item, change func(*Item)) Item { change(&item); return item }
	first := Ref{Run: 0, Index: 1, Item: -1, Opening: -1}
	moon := Item{Kind: ItemBar, Model: "bar_arc_160", Width: 1.6, Depth: 0.4, X: 1.8, Y: 1.4, Chairs: []Seat{}}
	joined := func(gap float64) []Run {
		return []Run{{Wall: 0, Modules: []Module{{Kind: "drawers", Width: 0.6, At: 0.5}, {Kind: "drawers", Width: 0.6, At: 1.1 + gap}}}}
	}
	boiler := []Run{{Wall: 0, Modules: []Module{{Kind: "drawers", Width: 0.9, At: 1, Height: 0.9}, {Kind: "boiler", Width: 0.4, At: 1.2}}}}
	for _, example := range []struct {
		name  string
		items []Item  // the last is the one asked about
		z     float64 // what it stands on: how high
		want  string  // the start of what is said of them, "" for nothing
		runs  []Run   // the units, where they are others
	}{
		{"an air fryer with its air round it", []Item{small("air_fryer", 1, 0.35)}, 0.858, "", nil},
		{"at the wall: no air behind it", []Item{small("air_fryer", 1, 0.21)}, 0.858, "Air fryer has less air round it than its maker wants: ", nil},
		{"beside another: no air at its side", []Item{small("kettle", 0.85, 0.35), small("air_fryer", 1.13, 0.35)}, 0.858, "Air fryer has less air round it", nil},
		{"it put there first", []Item{small("air_fryer", 1.13, 0.35), small("kettle", 0.85, 0.35)}, 0.858, "Air fryer has less air round it", nil},
		{"in another", []Item{small("kettle", 1, 0.35), small("toaster", 1.1, 0.35)}, 0.858, "Toaster stands in the kettle", nil},
		{"in the sink", []Item{small("kettle", 1.7, 0.3)}, 0.858, "Kettle stands in the sink", nil},
		{"on the hob", []Item{small("kettle", 3.1, 0.35)}, 0.85, "Kettle stands in the top of the cooker", nil},
		{"over the front edge", []Item{small("kettle", 1, 0.58)}, 0.858, "Kettle reaches over the edge of what it stands on", nil},
		{"across two units: on both", []Item{small("kettle", 0.72, 0.4)}, 0.858, "", nil},
		{"in the wall", []Item{small("kettle", 1, 0.05)}, 0.858, "Kettle stands in the wall", nil},
		{"too high for the wall cabinet", []Item{with(small("blender", 1, 0.2), func(i *Item) { i.Height = 0.6 })}, 0.858, "Blender is 600 mm high and stands ", nil},
		{"under the shelves: on the worktop", []Item{small("kettle", 2.4, 0.13)}, 0.858, "", nil},
		{"asked onto the lower one", []Item{with(small("kettle", 2.4, 0.13), func(i *Item) { i.Level = 1.4 })}, 1.435, "", nil},
		{"asked onto the upper one", []Item{with(small("kettle", 2.4, 0.13), func(i *Item) { i.Level = 1.9 })}, 1.835, "", nil},
		{"too high for the room between the shelves it is asked onto", []Item{with(small("kettle", 2.4, 0.13), func(i *Item) { i.Level, i.Height = 1.435, 0.5 })}, 1.435, "Kettle is 500 mm high and stands 375 mm under the open shelf", nil},
		{"on the table", []Item{table, small("kettle", 1.5, 1.8)}, 0.75, "", nil},
		{"on nothing", []Item{small("kettle", 3, 2)}, 0, "Kettle stands on nothing", nil},
		{"over the hole of a half-moon counter, its corners on it", []Item{moon, small("air_fryer_dual", 1.8, 1.55)}, 1.05, "Air fryer, 2 baskets reaches over the edge of what it stands on", nil},
		{"clear of the hole", []Item{moon, small("air_fryer_dual", 1.8, 1.575)}, 1.05, "", nil},
		{"over a joint of 1 mm: on both", []Item{small("kettle", 1.1005, 0.35)}, 0.858, "", joined(0.001)},
		{"over a gap of 3 mm", []Item{small("kettle", 1.12, 0.35)}, 0.858, "Kettle reaches over the edge of what it stands on", joined(0.003)},
		{"in the pipes of the boiler", []Item{small("blender", 1.4, 0.1)}, 0.9, "Blender is 410 mm high and stands 368 mm under the pipes of the gas boiler", boiler},
		{"before the pipes", []Item{small("blender", 1.4, 0.25)}, 0.9, "", boiler},
	} {
		spec, _ := NewSpec(cat, catalog.SpaceKitchen, "rectangle")
		spec.Room.Openings, spec.Runs, spec.Items = nil, runs, example.items
		if example.runs != nil {
			spec.Runs = example.runs
		}
		if err := spec.Check(cat); err != nil {
			t.Fatalf("%s: %v", example.name, err)
		}
		a := Analyse(cat, spec)
		last, said := a.Smalls[len(a.Smalls)-1], []string{}
		for _, check := range a.Checks {
			if check.Severity == Error {
				t.Errorf("%s: an error: %s", example.name, check.Message)
			}
			if check.Rule == "small" {
				said = append(said, check.Message)
			}
		}
		if math.Abs(last.Z0-example.z) > 1e-9 || (last.On == nil) != (example.z == 0) {
			t.Errorf("%s: stands %g high on %+v, want %g", example.name, last.Z0, last.On, example.z)
		}
		if len(said) > 1 || (len(said) == 1) != (example.want != "") || len(said) == 1 && !strings.HasPrefix(said[0], example.want) {
			t.Errorf("%s: %q, want %q", example.name, said, example.want)
		}
		if example.items[0].Kind == ItemSmall && example.items[0].X == 1 && (a.Smalls[0].On == nil || *a.Smalls[0].On != first) {
			t.Errorf("%s: on %+v, want the first drawers", example.name, a.Smalls[0].On)
		}
	}
}

// A boiler hangs clear of the flames, with the room before it free to service it: each row counts its warnings.
func TestBoiler(t *testing.T) {
	cat := shipped(t)
	// use is the catalog a row is analysed with: as shipped, unless the row says otherwise.
	use, high := cat, highBacked(t)
	for _, example := range []struct {
		name   string
		change func(*Spec)
		want   int // warnings
	}{
		{"beside the hob", func(s *Spec) { add(s, "cooking", 0.6, 1.8); add(s, "boiler", 0.4, 2.5) }, 0},
		{"too near the hob", func(s *Spec) { add(s, "cooking", 0.6, 1.8); add(s, "boiler", 0.4, 2.45) }, 1},
		{"beside a narrow hob in a wide unit", func(s *Spec) {
			s.Runs[0].Modules = append(s.Runs[0].Modules, Module{Kind: "cooking", Width: 1.5, At: 1.8, Model: "domino_30"})
			add(s, "boiler", 0.4, 1.9)
		}, 0},
		{"over the hob of another run, round the corner", func(s *Spec) {
			s.Runs = append(s.Runs, Run{Wall: 1, Modules: []Module{{Kind: "cooker", Width: 0.6, At: 0.3}}})
			add(s, "boiler", 0.4, 2.7)
		}, 1},
		{"with a fridge before it", func(s *Spec) {
			add(s, "boiler", 0.4, 1.0)
			s.Runs = append(s.Runs, Run{Wall: Island, Origin: &Point{X: 1.0, Y: 0.8}, Modules: []Module{{Kind: "fridge", Width: 0.6}}})
		}, 1},
		{"with low drawers before it", func(s *Spec) {
			add(s, "boiler", 0.4, 1.0)
			s.Runs = append(s.Runs, Run{Wall: Island, Origin: &Point{X: 1.0, Y: 1.2}, Modules: []Module{{Kind: "drawers", Width: 0.6}}})
		}, 0},
		{"with a tall radiator round the corner before it", func(s *Spec) {
			add(s, "boiler", 0.4, 3.1)
			s.Room.Openings = []Opening{{Kind: "radiator", Wall: 1, Offset: 0.6, Width: 0.4, Height: 1.8, Sill: 0.1}}
		}, 1},
		{"with a bench before it", func(s *Spec) {
			add(s, "boiler", 0.4, 1.0)
			s.Items = []Item{{Kind: ItemBench, Model: "nook_150", X: 0.75, Y: 1.15}}
		}, 0},
		{"with a high-backed bench before it", func(s *Spec) {
			use = high
			add(s, "boiler", 0.4, 1.0)
			s.Items = []Item{{Kind: ItemBench, Model: "nook_150", X: 0.75, Y: 1.15}}
		}, 1},
	} {
		spec := bareRun(t, cat)
		use = cat
		example.change(spec)
		if err := spec.Check(use); err != nil {
			t.Fatalf("%s: %v", example.name, err)
		}
		var found []string
		for _, check := range Analyse(use, spec).Checks {
			if check.Rule == "boiler" {
				found = append(found, check.Message)
				if check.Severity != Warning {
					t.Errorf("%s: %q is an %s, a warning wanted: the boiler's manual decides", example.name, check.Message, check.Severity)
				}
			}
		}
		if len(found) != example.want {
			t.Errorf("%s: %v, want %d", example.name, found, example.want)
		}
	}
}

func sameRects(a, b []geom.Rect) bool {
	return slices.EqualFunc(a, b, func(p, q geom.Rect) bool {
		return p.Origin.Sub(q.Origin).Len() < 1e-9 && p.Dir.Sub(q.Dir).Len() < 1e-9 && p.Length == q.Length && p.Depth == q.Depth
	})
}

// A plan saved before a bar counter's end panels had a finish of their own gives them its worktop's, where that suits
// them; in a catalog whose end panels take textures of another use, a new plan's.
func TestEndPanelsOfAnOldPlan(t *testing.T) {
	for _, example := range []struct {
		name string
		use  string // the end panels' texture use, "" for the shipped one
		want func(cat *catalog.Catalog, spec *Spec) catalog.Finish
	}{
		{"as its worktop", "", func(_ *catalog.Catalog, spec *Spec) catalog.Finish { return spec.Finishes["worktop"] }},
		{"a front's texture", "front", func(cat *catalog.Catalog, _ *Spec) catalog.Finish { return cat.Finishes.Values["panels"].Default }},
	} {
		cat := shipped(t)
		if example.use != "" {
			panels := cat.Finishes.Values["panels"]
			panels.Use, panels.Default = example.use, catalog.Finish{Texture: "front_oak_light"}
			cat.Finishes.Values["panels"] = panels
		}
		spec, _ := NewSpec(cat, catalog.SpaceKitchen, "rectangle")
		spec.Finishes["worktop"] = catalog.Finish{Texture: "worktop_terrazzo_white", Colour: "#a3b096"}
		delete(spec.Finishes, "panels")
		data, err := json.Marshal(spec)
		if err != nil {
			t.Fatal(err)
		}
		read, err := Read(cat, data)
		if err != nil {
			t.Fatalf("%s: %v", example.name, err)
		}
		if got, want := read.Finishes["panels"], example.want(cat, spec); got != want {
			t.Errorf("%s: end panels %+v, want %+v", example.name, got, want)
		}
	}
}
