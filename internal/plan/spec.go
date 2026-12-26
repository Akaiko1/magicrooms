// Package plan is the kitchen plan: the room, the appliances and finishes chosen, the runs of cabinets
// along the walls; how the planner arranges them, where everything stands, and the planning rules.
package plan

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/Akaiko1/magicrooms/internal/catalog"
	"github.com/Akaiko1/magicrooms/internal/geom"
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
	// MeasureFrom is the corner of each wall its sizes are measured from, as seen from the room: MeasureLeft (left
	// out: the left) or MeasureRight. Where a thing is in the plan (At, Offset) is from the wall's start all the same.
	MeasureFrom string `json:"measure_from,omitempty"`
}

// The corners a plan measures from (Spec.MeasureFrom).
const (
	MeasureLeft  = "left"
	MeasureRight = "right"
)

// FromLeft says whether the plan measures its walls from their left corners, as seen from the room: their ends.
func (s *Spec) FromLeft() bool { return s.MeasureFrom != MeasureRight }

// Corner is the corner of its walls the plan measures from, in words.
func (s *Spec) Corner() string {
	if s.FromLeft() {
		return MeasureLeft
	}
	return MeasureRight
}

// Along is how far a place on a wall so long, at from its start, is from the corner the plan measures from; Near the
// same of the nearer edge of a stretch of it.
func (s *Spec) Along(length, at float64) float64 {
	if s.FromLeft() {
		return length - at
	}
	return at
}
func (s *Spec) Near(length, lo, hi float64) float64 {
	return math.Min(s.Along(length, lo), s.Along(length, hi))
}

// Room is the room's shape, sizes, ceiling and what stands in its walls.
type Room struct {
	Shape string             `json:"shape"`
	Sizes map[string]float64 `json:"sizes"`
	// Outline is the corners of a room of a shape of its own (catalog.ShapeCustom), counter-clockwise, the wall A from the
	// first to the second; a shape of rooms.yaml has sizes instead.
	Outline  []geom.Vec2 `json:"outline,omitempty"`
	Height   float64     `json:"height"`
	Openings []Opening   `json:"openings"`
}

// Opening is a door, an arch, a window, a radiator, a water riser or a niche in a wall.
type Opening struct {
	Kind   string  `json:"kind"`
	Wall   int     `json:"wall"`
	Offset float64 `json:"offset"` // from the wall's start to the opening's near edge
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Sill   float64 `json:"sill"`
	Rise   float64 `json:"rise,omitempty"`  // an arch's: how high its curve rises over its straight sides
	Hinge  string  `json:"hinge,omitempty"` // a door's: HingeEnd at the end of its opening along the wall, else at its start
	Swing  string  `json:"swing,omitempty"` // a door's: SwingOut out of the room, else into it
	Depth  float64 `json:"depth,omitempty"` // a niche's: how deep it goes into the wall, 0 for its kind's (NicheDepth)
	// A socket's or a switch's: what is in its frame (Gangs; none listed in a plan of an earlier version), and whether they
	// are one under another in it.
	Gangs   []string `json:"gangs,omitempty"`
	Upright bool     `json:"upright,omitempty"`
}

// How a door opens when not as a plain one does.
const (
	HingeEnd = "end"
	SwingOut = catalog.SwingOut
)

// Hinges and Swings are what the two may be, the plain door's first.
var (
	Hinges = []string{"", HingeEnd}
	Swings = []string{"", SwingOut}
)

// Run is the modules along a wall, or an island standing free.
type Run struct {
	Wall int `json:"wall"` // the wall it stands at, Island for an island
	// An island's back line: from Origin in the direction Angle (degrees); its fronts face the line's left.
	Origin *Point  `json:"origin,omitempty"`
	Angle  float64 `json:"angle,omitempty"`
	// Free says that a unit was placed freely by hand: it stands alone where it was put, with no seating overhang behind
	// its worktop, and moving it lines it up with no wall and no other unit. Left out: an island as the planner makes them.
	Free    bool     `json:"free,omitempty"`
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
	// From its back to its front and from its bottom to its top, when not as it comes; Gap is how far its
	// back stands off the wall.
	Depth  float64 `json:"depth,omitempty"`
	Height float64 `json:"height,omitempty"`
	Gap    float64 `json:"gap,omitempty"`
	// Bottom is how high over the floor a unit that may hang at a height of its own hangs (catalog.Module.Lowest: an
	// open shelf's board, the ends of a rail's hooks), when not as it comes.
	Bottom float64 `json:"bottom,omitempty"`
	// Finishes are its own, of the surfaces it shows (UnitShows), over the plan's.
	Finishes map[string]catalog.Finish `json:"finishes,omitempty"`
}

// Item is furniture standing free: a dining table with its chairs, a corner bench, or a bar counter with its bar stools;
// or a small appliance standing on what is under it (Small); or, in a room that is no kitchen, a thing of furniture.yaml
// standing, hanging or lying where it was put (Stood).
type Item struct {
	Kind  string  `json:"kind"`  // ItemDining, ItemBench, ItemBar, ItemSmall or ItemPiece, a kind of the catalog's appliances
	Model string  `json:"model"` // one of its options
	X     float64 `json:"x"`     // the middle of the floor it stands on: of the box round it, a bar counter's
	Y     float64 `json:"y"`
	Angle float64 `json:"angle"` // degrees; 0: its width along x, a bench's corner at the bottom left, a counter's back down
	// Its own shape (a table's or a bar counter's) and sizes, when not its model's.
	Shape string  `json:"shape,omitempty"`
	Width float64 `json:"width,omitempty"`
	Depth float64 `json:"depth,omitempty"`
	// Its own height, a bar counter's, a small appliance's or a piece's, when not its model's.
	Height float64 `json:"height,omitempty"`
	// How high the top a small appliance stands on is, where it is to be another than the lowest with room for it: an open
	// shelf over a worktop (Analysis.under). Of a piece that hangs on a wall, how high its bottom is, when not its model's.
	Level float64 `json:"level,omitempty"`
	// An L-shaped bar counter's or sofa's other arm, when not its model's.
	Side float64 `json:"side,omitempty"`
	// A piece's that is not the same on both sides (Mirrored): its arm, or its square corner, at the other one.
	Mirror bool `json:"mirror,omitempty"`
	// A bar counter's own: how many legs it stands on (null: its model's; 0 is one of them) and their kind, when not its
	// model's.
	Legs *int   `json:"legs,omitempty"`
	Leg  string `json:"leg,omitempty"`
	// Chairs of a table, or the stools of a bar counter, stand where these say, in its own frame, so that they move and
	// turn with it; null: those its model comes with.
	Chairs []Seat `json:"chairs"`
	// Finishes are its own, of the surfaces it shows (catalog.ItemSurfaces), over the plan's.
	Finishes map[string]catalog.Finish `json:"finishes,omitempty"`
}

// Seat is where a chair stands at its table: its middle from the table's middle (X along the table's
// width, Y across it) and the way it faces, degrees from the table's width.
type Seat struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Facing float64 `json:"facing"`
}

// Kinds of an Item.
const (
	ItemDining = catalog.KindDining
	ItemBench  = catalog.KindBench
	ItemBar    = catalog.KindBar
	ItemSmall  = catalog.KindSmall
	ItemPiece  = catalog.KindPiece
)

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

// defaultSpace is the kind of room a plan is of when it does not say: before there were others, a kitchen.
const defaultSpace = catalog.SpaceKitchen

// DefaultName is what a plan of a kind of room is called when nobody names it: as the room is, its id where files cannot be
// named so.
func DefaultName(space catalog.Space) string {
	if name := strings.ToLower(space.Name); checkName(name) == nil {
		return name
	}
	return space.ID
}

// checkName says whether a plan can be called so: its files are.
func checkName(name string) error {
	if strings.TrimSpace(name) == "" || strings.ContainsAny(name, `/\:*?"<>|`) || strings.HasPrefix(name, ".") {
		return fmt.Errorf("name %q: a name for the files, without / \\ : * ? \" < > | and not starting with a dot", name)
	}
	return nil
}

// NewSpec is a new plan of a kind of room and a room shape with the catalog's defaults, not yet arranged.
func NewSpec(cat *catalog.Catalog, spaceID, shapeID string) (*Spec, error) {
	space, ok := cat.Space(spaceID)
	if !ok {
		return nil, fmt.Errorf("space %q is not a space of %s the planner plans", spaceID, catalog.SpacesFile)
	}
	shape, ok := space.Shape(shapeID)
	if !ok {
		return nil, fmt.Errorf("no room shape %q", shapeID)
	}
	own := shape.Free != nil // a shape of its own starts as the first the space has with sizes
	if own {
		shape = space.Shapes[slices.IndexFunc(space.Shapes, func(s catalog.Shape) bool { return s.Free == nil })]
	}
	spec := &Spec{Name: DefaultName(space), Space: space.ID, Room: Room{Shape: shape.ID, Sizes: map[string]float64{}, Height: cat.Height.Default}}
	if spec.kitchen() {
		spec.Layout = LayoutL
	}
	for _, key := range shape.Params.Keys {
		spec.Room.Sizes[key] = shape.Params.Values[key].Default
	}
	for _, o := range shape.Openings {
		opening := DefaultOpening(cat, o.Kind, o.Wall, o.Offset, spec.Room.Height)
		opening.Swing = o.Swing
		spec.Room.Openings = append(spec.Room.Openings, opening)
	}
	if own {
		spec.Room.Outline, spec.Room.Shape, spec.Room.Sizes = Outline(spec.Room), catalog.ShapeCustom, map[string]float64{}
	}
	spec.fillFinishes(cat)
	return spec, nil
}

// kitchen says whether the plan is of units along the walls; any other room has furniture alone.
func (s *Spec) kitchen() bool { return s.Space == catalog.SpaceKitchen }

// fillFinishes gives each surface the plan has no finish for the catalog's default.
func (s *Spec) fillFinishes(cat *catalog.Catalog) {
	if s.Finishes == nil {
		s.Finishes = map[string]catalog.Finish{}
	}
	space, _ := cat.Space(s.Space)
	for _, key := range space.Surfaces {
		if _, ok := s.Finishes[key]; ok {
			continue
		}
		finish, ok := space.Finishes[key]
		if !ok {
			finish = cat.Finishes.Values[key].Default
		}
		s.Finishes[key] = finish
	}
}

// DefaultOpening is an opening of a kind with the catalog's sizes, no higher than the ceiling; DefaultOpenings are one
// of each kind.
func DefaultOpening(cat *catalog.Catalog, kind string, wall int, offset, ceiling float64) Opening {
	sizes := cat.Openings[kind]
	o := Opening{Kind: kind, Wall: wall, Offset: offset, Width: sizes.Width, Height: sizes.Under(ceiling), Sill: sizes.Sill, Rise: sizes.Rise}
	if sizes.Clear == catalog.ClearPlate && cat.Blocks != nil {
		o.Gangs = []string{kind}
	}
	return o
}
func DefaultOpenings(cat *catalog.Catalog, ceiling float64) []Opening {
	kinds := cat.OpeningKinds()
	openings := make([]Opening, len(kinds))
	for i, kind := range kinds {
		openings[i] = DefaultOpening(cat, kind, 0, 0, ceiling)
	}
	return openings
}

// checkGangs: only a socket's or a switch's frame has something in it, of what the catalog has, its own kind among it.
func (o Opening) checkGangs(cat *catalog.Catalog) error {
	plates := cat.Plates()
	switch {
	case len(o.Gangs) == 0 && !o.Upright:
	case !slices.Contains(plates, o.Kind):
		return fmt.Errorf("gangs %q, upright %t: a socket's or a switch's, or left out", o.Gangs, o.Upright)
	case len(o.Gangs) > catalog.MostGangs:
		return fmt.Errorf("gangs: %d in a frame, %d at most", len(o.Gangs), catalog.MostGangs)
	case len(o.Gangs) > 0 && !slices.Contains(o.Gangs, o.Kind):
		return fmt.Errorf("gangs %q: its kind, %s, is not among them", o.Gangs, o.Kind)
	}
	for j, kind := range o.Gangs {
		if !slices.Contains(plates, kind) {
			return fmt.Errorf("gangs[%d] %q is not one of %s", j, kind, strings.Join(plates, ", "))
		}
	}
	return nil
}

// Lists gives the plan its lists where it has none: whoever reads it as JSON takes them for lists, and finds what is in
// the frame of each socket and switch (Gangs), of a plan of an earlier version too; with a catalog of an earlier version,
// that has no blocks to change it by, its size goes on saying so. A table's
// chairs stay as they are: none listed says something else than a list of none.
func (s *Spec) Lists(cat *catalog.Catalog) {
	if s.Runs == nil {
		s.Runs = []Run{}
	}
	if s.Items == nil {
		s.Items = []Item{}
	}
	if s.Room.Openings == nil {
		s.Room.Openings = []Opening{}
	}
	for i, o := range s.Room.Openings {
		if cat.Openings[o.Kind].Clear == catalog.ClearPlate && cat.Blocks != nil {
			s.Room.Openings[i].Gangs = Gangs(o)
		}
	}
	for i := range s.Runs {
		if s.Runs[i].Modules == nil {
			s.Runs[i].Modules = []Module{}
		}
	}
}

// Clone is a deep copy of the plan.
func (s *Spec) Clone() *Spec {
	data, _ := json.Marshal(s)
	var copied Spec
	_ = json.Unmarshal(data, &copied)
	return &copied
}

// Check says whether the plan is one the planner can build, naming the field that is wrong. What is wrong with the
// room or the layout it leaves to Analyse: a plan saved once has to open, whatever the planner has learnt to find
// in it since.
func (s *Spec) Check(cat *catalog.Catalog) error {
	if s.MeasureFrom != "" && s.MeasureFrom != MeasureLeft && s.MeasureFrom != MeasureRight {
		return fmt.Errorf("measure_from %q: %q or %q, left out for the left", s.MeasureFrom, MeasureLeft, MeasureRight)
	}
	if err := checkName(s.Name); err != nil {
		return err
	}
	space, ok := cat.Space(s.Space)
	if !ok {
		return fmt.Errorf("space %q is not a space of %s the planner plans", s.Space, catalog.SpacesFile)
	}
	if err := s.Room.checkShape(cat, space); err != nil {
		return err
	}
	if h := s.Room.Height; !(h >= cat.Height.Min-1e-9 && h <= cat.Height.Max+1e-9) {
		return fmt.Errorf("room.height is %g: from %g to %g", h, cat.Height.Min, cat.Height.Max)
	}
	walls := Walls(s.Room)
	for i, opening := range s.Room.Openings {
		key := fmt.Sprintf("room.openings[%d]", i)
		if _, ok := cat.Openings[opening.Kind]; !ok {
			return fmt.Errorf("%s.kind %q is not one of %s", key, opening.Kind, strings.Join(cat.OpeningKinds(), ", "))
		}
		if opening.Wall < 0 || opening.Wall >= len(walls) {
			return fmt.Errorf("%s.wall is %d: the room has walls 0 to %d", key, opening.Wall, len(walls)-1)
		}
		if length := walls[opening.Wall].Length; opening.Offset < -1e-9 || !(opening.Width > 0) || opening.Offset+opening.Width > length+1e-6 {
			return fmt.Errorf("%s: %g m wide from %g m does not fit wall %s of %.2f m", key, opening.Width, opening.Offset, WallName(opening.Wall), length)
		}
		// A socket or a switch of an earlier version has as many in a row as its height says (Gangs): it has a height. Another
		// opening of an old plan with no height opens, with its issue (catalog.OpeningKind.Wrong).
		if kind := cat.Openings[opening.Kind]; kind.Clear == catalog.ClearPlate && !(opening.Height > 0) {
			return fmt.Errorf("%s.height is %g: a %s is higher than that", key, opening.Height, strings.ToLower(kind.Name))
		}
		if err := opening.checkGangs(cat); err != nil {
			return fmt.Errorf("%s.%w", key, err)
		}
		if opening.Sill < 0 || opening.Height < 0 || opening.Sill+opening.Height > s.Room.Height+1e-6 {
			return fmt.Errorf("%s: sill %g and height %g go above the ceiling at %g", key, opening.Sill, opening.Height, s.Room.Height)
		}
		if err := catalog.CheckRise(opening.Kind, opening.Rise, opening.Height); err != nil {
			return fmt.Errorf("%s.%w", key, err)
		}
		if h, w := opening.Hinge, opening.Swing; !slices.Contains(Hinges, h) || !slices.Contains(Swings, w) || h+w != "" && opening.Kind != "door" {
			return fmt.Errorf("%s: hinge %q, swing %q: a door's, %q and %q or left out", key, h, w, HingeEnd, SwingOut)
		}
		if kind := cat.Openings[opening.Kind]; opening.Depth < 0 || opening.Depth > 0 && (kind.Clear != catalog.ClearRecess || opening.Depth > kind.Deepest+1e-9) {
			return fmt.Errorf("%s.depth is %g: a niche's, no deeper than its kind's deepest (%s), or left out", key, opening.Depth, catalog.RoomsFile)
		}
	}
	if !slices.Contains(Layouts, s.Layout) && (s.kitchen() || s.Layout != "") {
		return fmt.Errorf("layout %q is not one of %s", s.Layout, strings.Join(Layouts, ", "))
	}
	if !s.kitchen() && len(s.Runs) > 0 {
		return fmt.Errorf("runs: units stand along the walls of a kitchen, a %s has furniture alone", strings.ToLower(space.Name))
	}
	for _, key := range space.Surfaces {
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
		if err := checkItem(cat, space, item); err != nil {
			return fmt.Errorf("items[%d]%w", i, err)
		}
	}
	return nil
}

// checkItem: a piece of furniture of a kind and a model its space offers, with what its kind may have and no more, each
// size in its limits.
func checkItem(cat *catalog.Catalog, space catalog.Space, item Item) error {
	if !catalog.Furniture(item.Kind) || !finite(item.X+item.Y+item.Angle) {
		return fmt.Errorf(": a %s, a %s, a %s, a %s or a %s with a position", ItemDining, ItemBench, ItemBar, ItemSmall, ItemPiece)
	}
	file := catalog.AppliancesFile
	if item.Kind == ItemPiece {
		file = catalog.FurnitureFile
	}
	model, ok := cat.Appliance(item.Kind, item.Model)
	if !ok {
		return fmt.Errorf(".model %q is not a model of %s in %s", item.Model, item.Kind, file)
	}
	if !space.Offered(item.Kind, model) {
		return fmt.Errorf(".model %q is not for a %s: %s and %s say what is", item.Model, strings.ToLower(space.Name), file, catalog.SpacesFile)
	}
	limits, shapes := cat.Kitchen.Sizes.Table, catalog.TableShapes
	switch item.Kind {
	case ItemPiece:
		return checkPiece(cat, model, item)
	case ItemBench:
		limits = cat.Kitchen.Sizes.Bench
		if item.Shape != "" || len(item.Chairs) > 0 {
			return fmt.Errorf(": a bench has no shape and no chairs")
		}
	case ItemSmall:
		limits = cat.Kitchen.Sizes.Small
		if item.Shape != "" || len(item.Chairs) > 0 {
			return fmt.Errorf(": a small appliance has its model's shape and no chairs")
		}
		if !finite(item.Level) || item.Level < 0 {
			return fmt.Errorf(".level is %g: how high what it stands on is", item.Level)
		}
	case ItemBar:
		limits, shapes = cat.Kitchen.Sizes.Bar, catalog.BarShapes
		bar := cat.Kitchen.Bar
		if item.Legs != nil && (*item.Legs < 0 || *item.Legs > bar.MostLegs) {
			return fmt.Errorf(".legs is %d: from 0 to %d", *item.Legs, bar.MostLegs)
		}
		if _, ok := bar.Leg(item.Leg); item.Leg != "" && !ok {
			return fmt.Errorf(".leg %q is not one of bar.legs in %s", item.Leg, catalog.KitchenFile)
		}
	}
	if item.Kind != ItemBar && (item.Side != 0 || item.Legs != nil || item.Leg != "") {
		return fmt.Errorf(": a %s has no other arm and no legs to choose", item.Kind)
	}
	if item.Height != 0 && item.Kind != ItemBar && item.Kind != ItemSmall {
		return fmt.Errorf(": a %s has its model's height", item.Kind)
	}
	if item.Level != 0 && item.Kind != ItemSmall {
		return fmt.Errorf(": a %s stands on the floor", item.Kind)
	}
	if item.Mirror {
		return fmt.Errorf(": a %s is not one to mirror", item.Kind)
	}
	if err := checkShape(item.Shape, shapes); err != nil {
		return err
	}
	for _, size := range []struct {
		name  string
		value float64
		limit catalog.Range
	}{{"width", item.Width, limits.Width}, {"depth", item.Depth, limits.Depth}, {"height", item.Height, *limits.Height}, {"side", item.Side, limits.Width}} {
		if size.value != 0 && !size.limit.Holds(size.value) {
			return fmt.Errorf(".%s is %g: from %g to %g", size.name, size.value, size.limit[0], size.limit[1])
		}
	}
	for c, seat := range item.Chairs {
		if !finite(seat.X + seat.Y + seat.Facing) {
			return fmt.Errorf(".chairs[%d]: a chair with a position and a facing", c)
		}
	}
	return checkOwn(cat, item.Finishes)
}

func checkShape(shape string, of []string) error {
	if shape != "" && !slices.Contains(of, shape) {
		return fmt.Errorf(".shape %q is not one of %s", shape, strings.Join(of, ", "))
	}
	return nil
}

// checkPiece: a thing of furniture.yaml, in a shape of its model's and each size its model lets change in its limits.
func checkPiece(cat *catalog.Catalog, model catalog.Appliance, item Item) error {
	if item.Legs != nil || item.Leg != "" || item.Chairs != nil {
		return fmt.Errorf(": %s has no legs to choose and no chairs of its own", model.ID)
	}
	if err := checkShape(item.Shape, catalog.ShapesOf(model)); err != nil {
		return err
	}
	own := map[string]float64{"width": item.Width, "depth": item.Depth, "height": item.Height, "side": item.Side, "level": item.Level}
	for _, size := range catalog.SizesOf(model) {
		switch value := own[size.Name]; {
		case value == 0:
		case size.Limit == nil:
			return fmt.Errorf(".%s is %g: %s has its model's", size.Name, value, model.ID)
		case !size.Limit.Holds(value):
			return fmt.Errorf(".%s is %g: from %g to %g", size.Name, value, size.Limit[0], size.Limit[1])
		}
	}
	return checkOwn(cat, item.Finishes)
}

// checkOwn checks the finishes a unit or a piece of furniture has of its own: each of a surface, as the plan's are. One
// of a surface it does not show (it showed it as another kind, or with other legs) is kept, and shows nowhere.
func checkOwn(cat *catalog.Catalog, own map[string]catalog.Finish) error {
	for _, key := range slices.Sorted(maps.Keys(own)) {
		if !slices.Contains(catalog.SurfaceKeys, key) {
			return fmt.Errorf(".finishes.%s is not a surface", key)
		}
		if err := cat.CheckFinish(key, own[key]); err != nil {
			return fmt.Errorf(".finishes.%s: %w", key, err)
		}
	}
	return nil
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func (s *Spec) checkRun(cat *catalog.Catalog, walls []Wall, i int, run Run) error {
	key := fmt.Sprintf("runs[%d]", i)
	switch {
	case run.Wall == Island:
		if run.Origin == nil {
			return fmt.Errorf("%s: an island needs its origin", key)
		}
	case run.Wall < 0 || run.Wall >= len(walls):
		return fmt.Errorf("%s.wall is %d: the room has walls 0 to %d", key, run.Wall, len(walls)-1)
	case run.Free:
		return fmt.Errorf("%s.free: a run at a wall stands at it; free is an island's (wall %d)", key, Island)
	}
	if run.Free && len(run.Modules) != 1 {
		return fmt.Errorf("%s.free: a unit placed freely stands alone, the run has %d", key, len(run.Modules))
	}
	for j, module := range run.Modules {
		mkey := fmt.Sprintf("%s.modules[%d]", key, j)
		kind, ok := cat.Module(module.Kind)
		if !ok {
			return fmt.Errorf("%s.kind %q is not a module of %s", mkey, module.Kind, catalog.ModulesFile)
		}
		if err := checkSizes(cat, kind, module, run.Wall); err != nil {
			return fmt.Errorf("%s.%w", mkey, err)
		}
		if !finite(module.At) {
			return fmt.Errorf("%s.at: a position along the run", mkey)
		}
		if module.Model != "" && !slices.Contains(kind.Models, module.Model) {
			return fmt.Errorf("%s.model %q: %s takes %s", mkey, module.Model, kind.ID, strings.Join(kind.Models, ", "))
		}
		if err := checkOwn(cat, module.Finishes); err != nil {
			return fmt.Errorf("%s%w", mkey, err)
		}
	}
	return nil
}

// checkSizes says whether a module of a kind may have the sizes it has, on a wall or on an island.
func checkSizes(cat *catalog.Catalog, kind catalog.Module, module Module, wall int) error {
	limits := kind.Limits
	for _, size := range []struct {
		name  string
		value float64
		limit catalog.Range
		given bool // else 0 says: as it comes
	}{{"width", module.Width, limits.Width, true}, {"depth", module.Depth, limits.Depth, module.Depth != 0},
		{"height", module.Height, *limits.Height, module.Height != 0}, {"gap", module.Gap, catalog.Range{0, cat.Kitchen.Sizes.WallGap}, true}} {
		switch {
		case size.given && size.name == "height" && kind.HeightBy != "":
			return fmt.Errorf("height is %g: %s sets the height of %s", size.value, kind.HeightBy, kind.ID)
		case size.given && !size.limit.Holds(size.value):
			return fmt.Errorf("%s is %g: from %g to %g", size.name, size.value, size.limit[0], size.limit[1])
		}
	}
	if module.Gap > 0 && wall == Island {
		return fmt.Errorf("gap is %g: there is no wall behind an island", module.Gap)
	}
	if module.Gap > 0 && kind.TwoWalls() {
		return fmt.Errorf("gap is %g: %s stands in its corner, against both walls", module.Gap, kind.ID)
	}
	switch {
	case module.Bottom == 0:
	case kind.Lowest == 0:
		return fmt.Errorf("bottom is %g: %s hangs where it comes", module.Bottom, kind.ID)
	case !(module.Bottom >= kind.Lowest-1e-9 && module.Bottom <= cat.Height.Max):
		return fmt.Errorf("bottom is %g: from %g to %g", module.Bottom, kind.Lowest, cat.Height.Max)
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
	model, _ := cat.Appliance(kind.Holds, kind.ModelID(module.Model))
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

// Furniture is the table, the bench, the bar counter, the small appliance or the piece an item is: its model with the
// item's own shape, sizes and legs.
// What a shape cannot have gives way, the rest staying for when it is given another shape: a round table is as wide as
// the lesser of its sizes; a counter is no deeper than it is wide, a half-moon one than half that, and an L-shaped one's
// other arm is no shorter than it is deep. Its other arm, of a counter of another shape, is its model's or else as long
// as it is wide. A corner sofa is wider than its arm (as wide as it is deep), and that reaches past its seat.
func Furniture(cat *catalog.Catalog, item Item) catalog.Appliance {
	piece, _ := cat.Appliance(item.Kind, item.Model)
	if item.Shape != "" {
		piece.Shape = item.Shape
	}
	for _, own := range []struct {
		value float64
		to    *float64
	}{{item.Width, &piece.Width}, {item.Depth, &piece.Depth}, {item.Height, &piece.Height}, {item.Side, &piece.Side}, {item.Level, &piece.Level}} {
		if own.value > 0 {
			*own.to = own.value
		}
	}
	if item.Legs != nil {
		piece.Legs = *item.Legs
	}
	if item.Leg != "" {
		piece.Leg = item.Leg
	}
	if item.Kind == ItemPiece && piece.Shape == catalog.BarL {
		piece.Depth = math.Min(piece.Depth, piece.Width)
		piece.Side = math.Max(piece.Side, piece.Depth)
		return piece
	}
	switch piece.Shape {
	case catalog.ShapeRound:
		across := piece.Across()
		piece.Width = math.Min(piece.Width, *across)
		*across = piece.Width
	case catalog.BarStraight, catalog.BarRounded, catalog.BarL:
		piece.Depth = math.Min(piece.Depth, piece.Width)
	case catalog.BarArc:
		piece.Depth = math.Min(piece.Depth, piece.Width/2)
	}
	if piece.Shape == catalog.BarL {
		if piece.Side == 0 {
			piece.Side = piece.Width
		}
		piece.Side = math.Max(piece.Side, piece.Depth)
	}
	return piece
}

// Shows are the finished surfaces a piece of furniture shows as it is now (catalog.ItemSurfaces): a bar counter its end
// panels where it stands on them.
func Shows(cat *catalog.Catalog, item Item) []string {
	piece := Furniture(cat, item)
	if item.Kind == ItemPiece {
		return piece.Shows
	}
	leg, _ := cat.Kitchen.Bar.Leg(piece.Leg)
	return slices.DeleteFunc(slices.Clone(catalog.ItemSurfaces[item.Kind]), func(surface string) bool {
		return surface == "panels" && !(piece.Legs > 0 && leg.Shape == catalog.LegPanel)
	})
}

// Owner names a unit (its run and its place there) or a piece of furniture (item; -1 for none) as the page names what
// is selected, with the finishes of its own it shows: those of the surfaces it shows as it is now (UnitShows, Shows). One of another surface is kept and shows nowhere
// (checkOwn); the page offers a unit's own finish of those alone (edit.js: surfacesOf). "" and none for anything else.
func Owner(cat *catalog.Catalog, spec *Spec, run, index, item int) (string, map[string]catalog.Finish) {
	shown := func(own map[string]catalog.Finish, shows []string) map[string]catalog.Finish {
		out := map[string]catalog.Finish{}
		for surface, finish := range own {
			if slices.Contains(shows, surface) {
				out[surface] = finish
			}
		}
		return out
	}
	switch {
	case item >= 0 && item < len(spec.Items):
		return fmt.Sprintf("item:%d", item), shown(spec.Items[item].Finishes, Shows(cat, spec.Items[item]))
	case run >= 0 && run < len(spec.Runs) && index >= 0 && index < len(spec.Runs[run].Modules):
		module := spec.Runs[run].Modules[index]
		return fmt.Sprintf("module:%d:%d", run, index), shown(module.Finishes, UnitShows(cat, module))
	}
	return "", nil
}

// WallName is a wall's letter: A, B, C...
func WallName(wall int) string {
	if wall < 0 {
		return "island"
	}
	return string(rune('A' + wall))
}
