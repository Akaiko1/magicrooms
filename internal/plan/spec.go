// Package plan is the kitchen plan: the room, the appliances and finishes chosen, the runs of cabinets
// along the walls; how the planner arranges them, where everything stands, and the planning rules.
package plan

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/Akaiko1/magicrooms/internal/catalog"
)

// Spec is a plan as the form edits it and a plan file keeps it. Metres.
type Spec struct {
	Name     string                    `json:"name"`
	Space    string                    `json:"space"` // the kind of room it plans (spaces.yaml)
	Room     Room                      `json:"room"`
	Layout   string                    `json:"layout"`
	Finishes map[string]catalog.Finish `json:"finishes"`
	Runs     []Run                     `json:"runs"`
	Items    []Item                    `json:"items"`
	// Edited says the runs or the items were changed by hand since the planner arranged them: a change of
	// the room then keeps them until the plan is arranged again.
	Edited bool `json:"edited"`
}

// Room is the room's shape, sizes, ceiling and what stands in its walls.
type Room struct {
	Shape    string             `json:"shape"`
	Sizes    map[string]float64 `json:"sizes"`
	Height   float64            `json:"height"`
	Openings []Opening          `json:"openings"`
}

// Opening is a door, a window, a radiator or a water riser in a wall.
type Opening struct {
	Kind   string  `json:"kind"`
	Wall   int     `json:"wall"`
	Offset float64 `json:"offset"` // from the wall's start to the opening's near edge
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Sill   float64 `json:"sill"`
}

// Run is the modules along a wall, or an island standing free.
type Run struct {
	Wall int `json:"wall"` // the wall it stands at, Island for an island
	// An island's back line: from Origin in the direction Angle (degrees); its fronts face the line's left.
	Origin  *Point   `json:"origin,omitempty"`
	Angle   float64  `json:"angle,omitempty"`
	Modules []Module `json:"modules"`
}

// Island is the Wall of a run that stands free.
const Island = -1

// Point is a point of the plan file.
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Module is one module of a run, standing (or hanging) from At to At+Width along the run's line: along
// the wall from its start, or along an island's back line from its origin.
type Module struct {
	Kind  string  `json:"kind"`
	Width float64 `json:"width"`
	At    float64 `json:"at"`
	Model string  `json:"model,omitempty"` // the model of the appliance it holds; empty: the one it comes with
}

// Item is furniture standing free: the dining table with its chairs.
type Item struct {
	Kind  string  `json:"kind"`
	Model string  `json:"model"` // of the dining table (appliances.yaml, dining)
	X     float64 `json:"x"`     // centre
	Y     float64 `json:"y"`
	Angle float64 `json:"angle"` // degrees; 0: the table's width along x
	// Chairs stand where these say, in the table's own frame, so that they move and turn with it; null:
	// the chairs its model comes with.
	Chairs []Seat `json:"chairs"`
}

// Seat is where a chair stands at its table: its middle from the table's middle (X along the table's
// width, Y across it) and the way it faces, degrees from the table's width.
type Seat struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Facing float64 `json:"facing"`
}

// ItemDining is the Kind of the dining table.
const ItemDining = "dining"

// Layouts are the arrangements the planner makes.
const (
	LayoutStraight = "straight"
	LayoutL        = "l"
	LayoutU        = "u"
	LayoutGalley   = "galley"
	LayoutIsland   = "island"
)

// Layouts, in the order of the form.
var Layouts = []string{LayoutStraight, LayoutL, LayoutU, LayoutGalley, LayoutIsland}

// NewSpec is a new plan of a room shape with the catalog's defaults, not yet arranged.
func NewSpec(cat *catalog.Catalog, shapeID string) (*Spec, error) {
	shape, ok := cat.Shape(shapeID)
	if !ok {
		return nil, fmt.Errorf("no room shape %q", shapeID)
	}
	spec := &Spec{Name: "kitchen", Space: "kitchen", Layout: LayoutL, Finishes: map[string]catalog.Finish{},
		Room: Room{Shape: shape.ID, Sizes: map[string]float64{}, Height: cat.Height.Default}}
	for _, key := range shape.Params.Keys {
		spec.Room.Sizes[key] = shape.Params.Values[key].Default
	}
	for _, opening := range shape.Openings {
		spec.Room.Openings = append(spec.Room.Openings, DefaultOpening(cat, opening.Kind, opening.Wall, opening.Offset))
	}
	for _, key := range catalog.SurfaceKeys {
		spec.Finishes[key] = cat.Finishes.Values[key].Default
	}
	return spec, nil
}

// DefaultOpening is an opening of a kind with the catalog's sizes.
func DefaultOpening(cat *catalog.Catalog, kind string, wall int, offset float64) Opening {
	sizes := cat.Openings[kind]
	return Opening{Kind: kind, Wall: wall, Offset: offset, Width: sizes.Width, Height: sizes.Height, Sill: sizes.Sill}
}

// Clone is a deep copy of the plan.
func (s *Spec) Clone() *Spec {
	data, _ := json.Marshal(s)
	var copied Spec
	_ = json.Unmarshal(data, &copied)
	return &copied
}

// Check says whether the plan is one the planner can build, naming the field that is wrong. It does not
// judge the layout: the planning rules are Analyse's.
func (s *Spec) Check(cat *catalog.Catalog) error {
	if strings.TrimSpace(s.Name) == "" || strings.ContainsAny(s.Name, `/\:*?"<>|`) || strings.HasPrefix(s.Name, ".") {
		return fmt.Errorf("name %q: a name for the files, without / \\ : * ? \" < > | and not starting with a dot", s.Name)
	}
	if _, ok := cat.Space(s.Space); !ok {
		return fmt.Errorf("space %q is not a space of %s the planner plans", s.Space, catalog.SpacesFile)
	}
	shape, ok := cat.Shape(s.Room.Shape)
	if !ok {
		return fmt.Errorf("room.shape %q is not a shape of %s", s.Room.Shape, catalog.RoomsFile)
	}
	for _, key := range shape.Params.Keys {
		param, value := shape.Params.Values[key], s.Room.Sizes[key]
		if !(value >= param.Min-1e-9 && value <= param.Max+1e-9) {
			return fmt.Errorf("room.sizes.%s is %g: from %g to %g", key, value, param.Min, param.Max)
		}
	}
	for key := range s.Room.Sizes {
		if !slices.Contains(shape.Params.Keys, key) {
			return fmt.Errorf("room.sizes.%s: the shape %s takes %s", key, shape.ID, strings.Join(shape.Params.Keys, ", "))
		}
	}
	if err := checkShape(s.Room); err != nil {
		return err
	}
	if h := s.Room.Height; !(h >= cat.Height.Min-1e-9 && h <= cat.Height.Max+1e-9) {
		return fmt.Errorf("room.height is %g: from %g to %g", h, cat.Height.Min, cat.Height.Max)
	}
	walls := Walls(s.Room)
	for i, opening := range s.Room.Openings {
		key := fmt.Sprintf("room.openings[%d]", i)
		if _, ok := cat.Openings[opening.Kind]; !ok {
			return fmt.Errorf("%s.kind %q is not one of %s", key, opening.Kind, strings.Join(catalog.OpeningKeys, ", "))
		}
		if opening.Wall < 0 || opening.Wall >= len(walls) {
			return fmt.Errorf("%s.wall is %d: the room has walls 0 to %d", key, opening.Wall, len(walls)-1)
		}
		if length := walls[opening.Wall].Length; opening.Offset < -1e-9 || !(opening.Width > 0) || opening.Offset+opening.Width > length+1e-6 {
			return fmt.Errorf("%s: %g m wide from %g m does not fit wall %s of %.2f m", key, opening.Width, opening.Offset, WallName(opening.Wall), length)
		}
		if opening.Sill < 0 || opening.Height < 0 || opening.Sill+opening.Height > s.Room.Height+1e-6 {
			return fmt.Errorf("%s: sill %g and height %g go above the ceiling at %g", key, opening.Sill, opening.Height, s.Room.Height)
		}
	}
	if !slices.Contains(Layouts, s.Layout) {
		return fmt.Errorf("layout %q is not one of %s", s.Layout, strings.Join(Layouts, ", "))
	}
	for _, key := range catalog.SurfaceKeys {
		if err := cat.CheckFinish(key, s.Finishes[key]); err != nil {
			return fmt.Errorf("finishes.%s: %w", key, err)
		}
	}
	for key := range s.Finishes {
		if !slices.Contains(catalog.SurfaceKeys, key) {
			return fmt.Errorf("finishes.%s is not a surface", key)
		}
	}
	for i, run := range s.Runs {
		if err := s.checkRun(cat, walls, i, run); err != nil {
			return err
		}
	}
	for i, item := range s.Items {
		if item.Kind != ItemDining || math.IsNaN(item.X+item.Y+item.Angle) {
			return fmt.Errorf("items[%d]: a %s with a position", i, ItemDining)
		}
		if _, ok := cat.Appliance("dining", item.Model); !ok {
			return fmt.Errorf("items[%d].model %q is not a dining table of %s", i, item.Model, catalog.AppliancesFile)
		}
		for c, seat := range item.Chairs {
			if v := seat.X + seat.Y + seat.Facing; math.IsNaN(v) || math.IsInf(v, 0) {
				return fmt.Errorf("items[%d].chairs[%d]: a chair with a position and a facing", i, c)
			}
		}
	}
	return nil
}

func (s *Spec) checkRun(cat *catalog.Catalog, walls []Wall, i int, run Run) error {
	key := fmt.Sprintf("runs[%d]", i)
	switch {
	case run.Wall == Island:
		if run.Origin == nil {
			return fmt.Errorf("%s: an island needs its origin", key)
		}
	case run.Wall < 0 || run.Wall >= len(walls):
		return fmt.Errorf("%s.wall is %d: the room has walls 0 to %d", key, run.Wall, len(walls)-1)
	}
	for j, module := range run.Modules {
		mkey := fmt.Sprintf("%s.modules[%d]", key, j)
		kind, ok := cat.Module(module.Kind)
		if !ok {
			return fmt.Errorf("%s.kind %q is not a module of %s", mkey, module.Kind, catalog.ModulesFile)
		}
		if err := checkWidth(cat, kind, module.Width); err != nil {
			return fmt.Errorf("%s.width: %w", mkey, err)
		}
		if math.IsNaN(module.At) || math.IsInf(module.At, 0) {
			return fmt.Errorf("%s.at: a position along the run", mkey)
		}
		if module.Model != "" && !slices.Contains(kind.Models, module.Model) {
			return fmt.Errorf("%s.model %q: %s takes %s", mkey, module.Model, kind.ID, strings.Join(kind.Models, ", "))
		}
	}
	return nil
}

// checkWidth says whether a module of a kind may be that wide.
func checkWidth(cat *catalog.Catalog, kind catalog.Module, width float64) error {
	switch {
	case kind.Filler:
		if width < cat.Kitchen.Filler.Min-1e-6 || width > cat.Kitchen.Filler.Max+1e-6 {
			return fmt.Errorf("%g: a filler is from %g to %g", width, cat.Kitchen.Filler.Min, cat.Kitchen.Filler.Max)
		}
	case kind.Row == catalog.RowFree:
		if !(width > 0.2 && width < 1.5) {
			return fmt.Errorf("%g: from 0.2 to 1.5", width)
		}
	case !slices.ContainsFunc(kind.Widths, func(allowed float64) bool { return math.Abs(allowed-width) < 1e-6 }):
		return fmt.Errorf("%g is not one of the widths of %s, %v", width, kind.ID, kind.Widths)
	}
	return nil
}

// Model is the appliance a module holds: its own model, else the one its kind comes with; the zero
// appliance for a module that holds none.
func Model(cat *catalog.Catalog, module Module) catalog.Appliance {
	kind, _ := cat.Module(module.Kind)
	if kind.Holds == "" {
		return catalog.Appliance{}
	}
	id := module.Model
	if id == "" {
		id = kind.Models[0]
	}
	model, _ := cat.Appliance(kind.Holds, id)
	return model
}

// Also is the appliance of a kind a module holds besides its own (an oven under a hob), and whether it
// holds one.
func Also(cat *catalog.Catalog, module Module, kind string) (catalog.Appliance, bool) {
	unit, _ := cat.Module(module.Kind)
	id, ok := unit.Also[kind]
	if !ok {
		return catalog.Appliance{}, false
	}
	return cat.Appliance(kind, id)
}

// Table is the dining table an item is.
func Table(cat *catalog.Catalog, item Item) catalog.Appliance {
	table, _ := cat.Appliance("dining", item.Model)
	return table
}

// WallName is a wall's letter: A, B, C...
func WallName(wall int) string {
	if wall < 0 {
		return "island"
	}
	return string(rune('A' + wall))
}
