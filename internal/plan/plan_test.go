package plan

import (
	"math"
	"slices"
	"strings"
	"testing"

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

// Every shape with every layout arranges into a plan that can be built: the sink, the hob and the fridge
// placed, nothing outside the room, in a door's way or over another module.
func TestArrangeEveryShapeAndLayout(t *testing.T) {
	cat := shipped(t)
	for _, shape := range cat.Shapes {
		for _, layout := range Layouts {
			spec, err := NewSpec(cat, shape.ID)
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

// A room large enough gets its island: facing the longest run across a work aisle, with no rule about the
// floor round it broken.
func TestIsland(t *testing.T) {
	cat := shipped(t)
	spec, _ := NewSpec(cat, "rectangle")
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
}

// A plan the planner cannot build is refused, naming the field.
func TestCheckRefuses(t *testing.T) {
	cat := shipped(t)
	for _, example := range []struct {
		name   string
		change func(*Spec)
		want   string
	}{
		{"a wall the room lacks", func(s *Spec) { s.Room.Openings[0].Wall = 9 }, "room.openings[0].wall is 9"},
		{"a door wider than its wall", func(s *Spec) { s.Room.Openings[0].Width = 9 }, "does not fit wall A"},
		{"a module width it does not come in", func(s *Spec) { s.Runs[0].Modules[0].Width = 0.33 }, "is not one of the widths"},
		{"an unknown module", func(s *Spec) { s.Runs[0].Modules[0].Kind = "oven_hood" }, `"oven_hood" is not a module`},
		{"a model the unit does not take", func(s *Spec) {
			s.Runs[0].Modules[0].Kind, s.Runs[0].Modules[0].Width, s.Runs[0].Modules[0].Model = "sink", 0.6, "gas_60"
		}, `.model "gas_60": sink takes`},
		{"a finish of another surface's use", func(s *Spec) { s.Finishes["walls"] = catalog.Finish{Texture: "floor_oak_planks"} }, "the texture \"floor_oak_planks\" is for floor"},
		{"a room too small for its cut-out", func(s *Spec) {
			s.Room.Shape = "l_shape"
			s.Room.Sizes = map[string]float64{"width": 2.4, "depth": 2.4, "cut_width": 2.3, "cut_depth": 1}
		}, "keep every wall at least"},
	} {
		spec, _ := NewSpec(cat, "rectangle")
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
	spec, _ := NewSpec(cat, "rectangle")
	spec.Room.Openings = nil
	spec.Runs = []Run{{Wall: 0, Modules: []Module{{Kind: "sink", Width: 0.6, At: 0.6}, {Kind: "drawers", Width: 0.6, At: 1.2}}}}
	return spec
}

// Hand edits are checked where they land: every way a module can be placed wrong is an error or a
// warning at that module, and a plan placed right has none of them.
func TestEditsAreChecked(t *testing.T) {
	cat := shipped(t)
	window := Opening{Kind: "window", Wall: 0, Offset: 2.0, Width: 1.2, Height: 1.4, Sill: 0.9}
	for _, example := range []struct {
		name     string
		change   func(*Spec)
		rule     string // "" for none of the rules below
		severity string
		at       int // the module of run 0 the check is at
	}{
		{"placed right", func(*Spec) {}, "", "", 0},
		{"past the wall's end", func(s *Spec) { s.Runs[0].Modules[1].At = 3.3 }, "fit", Error, 1},
		{"onto its neighbour", func(s *Spec) { s.Runs[0].Modules[1].At = 1.0 }, "overlap", Error, 1},
		{"a gap between them", func(s *Spec) { s.Runs[0].Modules[1].At = 1.4 }, "", "", 0},
		{"a wall cabinet over the sink", func(s *Spec) { add(s, "wall_cabinet", 0.6, 0.6) }, "", "", 0},
		{"a wall cabinet in front of a window", func(s *Spec) {
			s.Room.Openings = []Opening{window}
			add(s, "wall_cabinet", 0.6, 2.2)
		}, "blocked", Error, 2},
		{"a wall cabinet past the wall's end", func(s *Spec) { add(s, "wall_cabinet", 0.6, 3.2) }, "fit", Error, 2},
		{"two wall cabinets in one place", func(s *Spec) { add(s, "wall_cabinet", 0.6, 0.6); add(s, "wall_shelf", 0.6, 0.9) }, "overlap", Error, 3},
		{"a wall cabinet into a tall unit", func(s *Spec) { add(s, "pantry", 0.6, 0); add(s, "wall_cabinet", 0.6, 0.3) }, "overlap", Error, 3},
		{"a hob with its hood over it", func(s *Spec) { add(s, "cooking", 0.6, 1.8); add(s, "chimney_hood", 0.6, 1.8) }, "", "", 0},
		{"a hob with no hood over it", func(s *Spec) { add(s, "cooking", 0.6, 1.8) }, "hood", Warning, 2},
		{"a hood away from the hob", func(s *Spec) {
			add(s, "cooking", 0.6, 1.8)
			add(s, "chimney_hood", 0.6, 0.6)
		}, "hood", Warning, 3},
		{"a hob wider than its unit", func(s *Spec) {
			s.Runs[0].Modules = append(s.Runs[0].Modules, Module{Kind: "cooking", Width: 0.6, At: 1.8, Model: "induction_80"}, Module{Kind: "chimney_hood", Width: 0.6, At: 1.8})
		}, "fit", Warning, 2},
	} {
		spec := bareRun(t, cat)
		example.change(spec)
		if err := spec.Check(cat); err != nil {
			t.Fatalf("%s: %v", example.name, err)
		}
		var found []string
		hit := false
		for _, check := range Analyse(cat, spec).Checks {
			// The bare run lacks a fridge and a hob on purpose: those missing are not what these cases are about.
			if check.Rule == "fit" || check.Rule == "overlap" || check.Rule == "blocked" || check.Rule == "hood" {
				found = append(found, check.Rule+": "+check.Message)
				hit = hit || check.Rule == example.rule && check.Severity == example.severity && (example.at < 0 || check.Run == 0 && check.Index == example.at)
			}
		}
		switch {
		case example.rule == "" && len(found) > 0:
			t.Errorf("%s: %v, want none", example.name, found)
		case example.rule != "" && !hit:
			t.Errorf("%s: %v, want %s %s at module %d", example.name, found, example.severity, example.rule, example.at)
		}
	}
}

func add(s *Spec, kind string, width, at float64) {
	s.Runs[0].Modules = append(s.Runs[0].Modules, Module{Kind: kind, Width: width, At: at})
}

// The worktop beside a module counts the modules standing against it, not those across a gap.
func TestLandingStopsAtAGap(t *testing.T) {
	cat := shipped(t)
	for _, example := range []struct {
		drawersAt float64
		want      float64
	}{{1.2, 0.6}, {1.25, 0}} {
		spec := bareRun(t, cat)
		spec.Runs[0].Modules[1].At = example.drawersAt
		a := Analyse(cat, spec)
		if got := a.landing(a.find("sink"), 1); math.Abs(got-example.want) > 1e-9 {
			t.Errorf("drawers at %g: landing %g, want %g", example.drawersAt, got, example.want)
		}
	}
}

// The arrangement hangs the hood it places over the hob and wall cabinets over the base units, none in
// front of a window or a door.
func TestArrangeHangs(t *testing.T) {
	cat := shipped(t)
	for _, hood := range []string{"chimney_hood", "hood_cabinet", catalog.None} {
		cat.Kitchen.Arrange.Units.Hood = hood
		spec, _ := NewSpec(cat, "rectangle")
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
		case hood != catalog.None && (up == nil || hob == nil || up.Module.Kind != hood || overlap(up, hob) <= 0):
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
	for _, seats := range []int{5, 6} { // the ends of a long table and odd counts, which the catalog may lack
		long := models[0]
		long.ID, long.Seats, long.Width = "", seats, 1.8
		models = append(models, long)
	}
	for _, option := range models {
		table := geom.Rect{Origin: geom.Vec2{X: 1, Y: 1}, Dir: geom.Vec2{X: 1}, Length: option.Width, Depth: option.Depth}
		seats := DefaultSeats(cat, option)
		if len(seats) != option.Seats {
			t.Errorf("%s: %d chairs for %d seats", option.Name, len(seats), option.Seats)
		}
		for c, seat := range seats {
			chair := SeatRect(cat, table, seat)
			towards := table.Centre().Sub(chair.Centre())
			if chair.Dir.Left().Dot(towards) <= 0 || !geom.RectsOverlap(chair, table) {
				t.Errorf("%s, %d seats: chair %d does not face the table pushed in", option.Name, option.Seats, c)
			}
			for other := range c {
				if geom.RectsOverlap(chair, SeatRect(cat, table, seats[other])) {
					t.Errorf("%s, %d seats: chairs %d and %d overlap", option.Name, option.Seats, other, c)
				}
			}
		}
	}

	spec, _ := NewSpec(cat, "rectangle")
	spec.Runs = nil
	spec.Items = []Item{{Kind: ItemDining, Model: "table_120", X: 1.8, Y: 1.4}}
	defaults := Analyse(cat, spec).Dining[0].Chairs
	spec.Items[0].Chairs = DefaultSeats(cat, Table(cat, spec.Items[0]))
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

	for _, example := range []struct {
		name string
		seat Seat
		want string
	}{
		{"in open floor", Seat{X: 0, Y: -0.7, Facing: 90}, ""},
		{"through a wall", Seat{X: 0, Y: -1.5, Facing: 90}, "A chair stands outside the room"},
		{"on the units", Seat{X: -1.2, Y: -1.0, Facing: 90}, "A chair stands on the units"},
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
				if check.Item != 0 || check.Chair != 0 || check.Severity != Error {
					t.Errorf("%s: %q is at table %d, chair %d, a %s", example.name, check.Message, check.Item, check.Chair, check.Severity)
				}
			}
		}
		if want := []string{example.want}; example.want == "" && len(found) > 0 || example.want != "" && !slices.Equal(found, want) {
			t.Errorf("%s: %v, want %q", example.name, found, example.want)
		}
	}
}

func sameRects(a, b []geom.Rect) bool {
	return slices.EqualFunc(a, b, func(p, q geom.Rect) bool {
		return p.Origin.Sub(q.Origin).Len() < 1e-9 && p.Dir.Sub(q.Dir).Len() < 1e-9 && p.Length == q.Length && p.Depth == q.Depth
	})
}
