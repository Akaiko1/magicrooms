package catalog

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// SpaceKitchen is the space planned in units along the walls (kitchen.yaml, modules.yaml): every catalog has it.
const SpaceKitchen = "kitchen"

// How a space is planned (Space.Planner).
const (
	PlannerKitchen   = "kitchen"
	PlannerFurniture = "furniture"
)

// SwingOut is a door that opens out of the room (DefaultOpening.Swing); left out it opens into it.
const SwingOut = "out"

// KindPiece is the kind of the things of furniture.yaml among the catalog's appliances: an item of a plan standing,
// hanging or lying anywhere in a room that is no kitchen.
const KindPiece = "piece"

// Stands of a Piece: on the floor (left out), on a wall, flat on the floor.
const (
	StandFloor = ""
	StandWall  = "wall"
	StandFlat  = "flat"
)

// ShapeQuadrant is a quarter of a round, its square corner at its back on the left; BarL is the outline of a corner sofa
// too.
const ShapeQuadrant = "quadrant"

var (
	// PieceShapes are the outlines a thing of furniture.yaml may have, PieceForms the ways one is drawn, PieceFronts what a
	// cabinet has in its front.
	PieceShapes = []string{ShapeRectangle, ShapeOval, ShapeRound, ShapeQuadrant, BarL}
	PieceForms  = slices.Sorted(maps.Keys(pieceForms))
	PieceFronts = []string{"doors", "drawers", "sliding", "mirror", "open"}
	// pieceForms are what each form is drawn in (scene: pieces): the finished surfaces, which a thing of that form has to
	// show, and whether some of it is in a material of its own (body).
	pieceForms = map[string]struct {
		shows []string
		body  bool
	}{
		"basin": {nil, true}, "bath": {nil, true}, "bidet": {nil, true}, "dryer": {nil, true}, "heater": {nil, true}, "lamp": {nil, true}, "plant": {nil, true},
		"shower": {nil, true}, "toilet": {nil, true}, "towel_rail": {nil, true}, "tv": {nil, true}, "washer": {nil, true},
		"basket": {[]string{"wood"}, false}, "bed": {[]string{"wood", "upholstery", "bedding"}, false}, "cabinet": {[]string{"fronts"}, false},
		"chair": {[]string{"upholstery"}, false}, "cot": {[]string{"wood", "bedding"}, false}, "mirror": {[]string{"wood"}, false}, "picture": {[]string{"wood"}, false},
		"pouf": {[]string{"upholstery"}, false}, "rug": {[]string{"rug"}, false}, "shelf": {[]string{"wood"}, false}, "shelves": {[]string{"wood"}, false},
		"sofa": {[]string{"upholstery"}, false}, "table": {[]string{"wood"}, false}, "vanity": {[]string{"fronts", "worktop"}, true},
	}
	// pieceMaterials are those the things of furniture.yaml are drawn with besides their own (body), wanted where the
	// catalog has them.
	pieceMaterials = []string{"mirror", "shower_glass", "lampshade", "leaves", "canvas"}
	// PlacedAt are the ways Arrange places a thing (Furnish.At): against a wall, or by another.
	PlacedAt = []string{"wall", "corner", "beside", "before", "facing", "over", "under"}
	// spaceOffers are the kinds of appliances.yaml a space that is no kitchen may offer.
	spaceOffers = []string{KindDining}
)

// Piece is what a thing of furniture.yaml says besides an appliance's name and sizes: how it stands, what it is drawn
// as, what of it can be changed and what it wants round it. furniture.yaml says what each key means.
type Piece struct {
	Form    string       `yaml:"form" json:"form,omitempty"`
	Group   string       `yaml:"group" json:"group,omitempty"`
	Stand   string       `yaml:"stand" json:"stand,omitempty"`
	Back    bool         `yaml:"back" json:"back,omitempty"`
	Shapes  []string     `yaml:"shapes" json:"shapes,omitempty"`
	Level   float64      `yaml:"level" json:"level,omitempty"`
	Limits  *PieceLimits `yaml:"limits" json:"limits,omitempty"`
	Sizes   [][]float64  `yaml:"sizes" json:"sizes,omitempty"`
	Shows   []string     `yaml:"shows" json:"shows,omitempty"`
	Front   string       `yaml:"front" json:"front,omitempty"`
	Drawers int          `yaml:"drawers" json:"drawers,omitempty"`
	Top     bool         `yaml:"top" json:"top,omitempty"`
	Under   float64      `yaml:"under" json:"under,omitempty"`
	Seat    float64      `yaml:"seat" json:"seat,omitempty"`
	Moves   bool         `yaml:"moves" json:"moves,omitempty"`
	Hides   bool         `yaml:"hides" json:"hides,omitempty"`
	Wet     bool         `yaml:"wet" json:"wet,omitempty"`
	Clear   *Clearing    `yaml:"clear" json:"clear,omitempty"`
}

// PieceLimits are the least and the most of each size of a thing that can be changed; nil for one that stays as it is.
type PieceLimits struct {
	Width  *Range `yaml:"width" json:"width,omitempty"`
	Depth  *Range `yaml:"depth" json:"depth,omitempty"`
	Height *Range `yaml:"height" json:"height,omitempty"`
	Side   *Range `yaml:"side" json:"side,omitempty"`
	Level  *Range `yaml:"level" json:"level,omitempty"`
}

// Clearing is the floor wanted free round a thing to use it, metres; 0 for none.
type Clearing struct {
	Front    float64 `yaml:"front" json:"front"`
	Beside   float64 `yaml:"beside" json:"beside"`
	BothFrom float64 `yaml:"both_from" json:"both_from"` // as wide or wider: at both sides
}

// FurnitureRules are the distances furniture.yaml has the plan warn by, how near a wall a dragged thing goes to it, and how
// far a thing turns at a time.
type FurnitureRules struct {
	SocketToWet float64 `yaml:"socket_to_wet" json:"socket_to_wet"`
	WetUpTo     float64 `yaml:"wet_up_to" json:"wet_up_to"`
	ToWall      float64 `yaml:"to_wall" json:"to_wall"`
	Turn        float64 `yaml:"turn" json:"turn"` // degrees
}

// PieceSize is a size of a thing by its name in a file, with the least and the most it can be: nil for one that stays as it is.
type PieceSize struct {
	Name  string
	Value float64
	Limit *Range
}

// SizesOf are the sizes a thing of furniture.yaml may be given, each with what it is of an appliance as it is now.
func SizesOf(piece Appliance) []PieceSize {
	limits := PieceLimits{}
	if piece.Limits != nil {
		limits = *piece.Limits
	}
	return []PieceSize{{"width", piece.Width, limits.Width}, {"depth", piece.Depth, limits.Depth}, {"height", piece.Height, limits.Height},
		{"side", piece.Side, limits.Side}, {"level", piece.Level, limits.Level}}
}

// Across is the size a thing's shape has besides its width: its depth, seen from above, of what stands; its height, seen
// from the front, of what hangs (a round mirror).
func (piece *Appliance) Across() *float64 {
	if piece.Stand == StandWall {
		return &piece.Height
	}
	return &piece.Depth
}

// ShapesOf are the shapes a thing of furniture.yaml may be given, its own first where the file names no others.
func ShapesOf(piece Appliance) []string {
	if len(piece.Shapes) > 0 {
		return piece.Shapes
	}
	return []string{piece.Shape}
}

// Space is a kind of room the planner plans (spaces.yaml, which says what each key means).
type Space struct {
	ID       string               `yaml:"id" json:"id"`
	Name     string               `yaml:"name" json:"name"`
	Ready    bool                 `yaml:"ready" json:"ready"`
	Planner  string               `yaml:"planner" json:"planner"` // set on loading where left out
	Rooms    map[string]SpaceRoom `yaml:"rooms" json:"-"`
	Finishes map[string]Finish    `yaml:"finishes" json:"-"`
	Offers   []string             `yaml:"offers" json:"offers"`
	Wants    []Want               `yaml:"wants" json:"-"`
	Furnish  []Furnish            `yaml:"furnish" json:"-"`
	// Shapes are the room's shapes with the sizes and the openings a new room of this kind has, Surfaces what of it is
	// finished, in the order of SurfaceKeys (set on loading).
	Shapes   []Shape  `yaml:"-" json:"shapes"`
	Surfaces []string `yaml:"-" json:"surfaces"`
	// Models are the ids of what its tray offers of each kind of furniture, in the catalog's order (set on loading: Offered).
	Models map[string][]string `yaml:"-" json:"models"`
}

// Shape is a room shape of an id as a new room of the space has it, and whether there is one.
func (space Space) Shape(id string) (Shape, bool) {
	for _, shape := range space.Shapes {
		if shape.ID == id {
			return shape, true
		}
	}
	return Shape{}, false
}

// SpaceRoom is where a new room of a space differs from a kitchen of its shape: Least are sizes smaller than the shape's.
type SpaceRoom struct {
	Sizes    map[string]float64 `yaml:"sizes"`
	Least    map[string]float64 `yaml:"least"`
	Openings []DefaultOpening   `yaml:"openings"`
}

// Want is what a room is not itself without: one of some things, and what the plan says without any.
type Want struct {
	Things []string `yaml:"things"`
	Say    string   `yaml:"say"`
}

// Furnish is a thing Arrange puts in a room: the first of Things that fits, where At says, by the thing called To.
type Furnish struct {
	As     string  `yaml:"as"`
	Things []Sized `yaml:"things"`
	At     string  `yaml:"at"`
	To     string  `yaml:"to"`
	Gap    float64 `yaml:"gap"`
}

// Sized is a thing of furniture.yaml, by its id alone or with sizes of its own.
type Sized struct {
	ID     string  `yaml:"id"`
	Width  float64 `yaml:"width"`
	Depth  float64 `yaml:"depth"`
	Height float64 `yaml:"height"`
}

// UnmarshalYAML reads an id, or {id, width, depth, height}.
func (s *Sized) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		return node.Decode(&s.ID)
	}
	for i := 0; i+1 < len(node.Content); i += 2 { // node.Decode takes any key: one this has no place for is a slip
		if key := node.Content[i].Value; !slices.Contains([]string{"id", "width", "depth", "height"}, key) {
			return fmt.Errorf("line %d: field %s not found: id, width, depth or height", node.Content[i].Line, key)
		}
	}
	type sized Sized
	return node.Decode((*sized)(s))
}

// furnitureFile is what furniture.yaml says.
type furnitureFile struct {
	Groups Ordered[string] `yaml:"groups"`
	Rules  FurnitureRules  `yaml:"rules"`
	Things []Appliance     `yaml:"things"`
}

// Pieces says whether the catalog has furniture for the rooms that are no kitchen.
func (cat *Catalog) Pieces() bool { return len(cat.Appliances.Values[KindPiece].Options) > 0 }

// ItemClass is the point class an item of a plan is of, by its kind and model.
func (cat *Catalog) ItemClass(kind, model string) string {
	if made, ok := cat.Appliance(kind, model); ok && made.Class != "" {
		return made.Class
	}
	if kind == KindDining {
		return "table"
	}
	return kind
}

// Offered says whether a kind of furniture, or a model of it, is one a space offers: a kitchen tables, benches, bar
// counters and what stands on a worktop, another space what names it.
func (space Space) Offered(kind string, model Appliance) bool {
	switch {
	case len(model.Spaces) > 0:
		return slices.Contains(model.Spaces, space.ID)
	case space.Planner == PlannerKitchen:
		return true
	}
	return slices.Contains(space.Offers, kind)
}

// checkFurnitureFile: furniture.yaml's things, taken among the appliances as those of KindPiece.
func (cat *Catalog) checkFurnitureFile(file furnitureFile) error {
	if len(file.Things) == 0 {
		return nil
	}
	for _, rule := range []struct {
		key    string
		number float64
	}{{"rules.socket_to_wet", file.Rules.SocketToWet}, {"rules.wet_up_to", file.Rules.WetUpTo}, {"rules.to_wall", file.Rules.ToWall}, {"rules.turn", file.Rules.Turn}} {
		if err := positive(FurnitureFile, rule.key, rule.number); err != nil {
			return err
		}
	}
	for _, id := range file.Groups.Keys {
		if file.Groups.Values[id] == "" {
			return fileError(FurnitureFile, "groups."+id, "it needs the name the tray shows")
		}
	}
	ids := map[string]bool{}
	for i := range file.Things {
		thing, key := &file.Things[i], fmt.Sprintf("things[%d]", i)
		if thing.ID == "" || thing.Name == "" || ids[thing.ID] {
			return fileError(FurnitureFile, key, "an id no other thing has and a name are required")
		}
		ids[thing.ID] = true
		if thing.Shape == "" {
			thing.Shape = ShapeRectangle
		}
		if err := cat.checkPiece(key, file.Groups.Keys, *thing); err != nil {
			return err
		}
	}
	cat.Groups, cat.Rules = file.Groups, file.Rules
	cat.Appliances.Keys = append(cat.Appliances.Keys, KindPiece)
	cat.Appliances.Values[KindPiece] = ApplianceKind{Options: file.Things}
	return nil
}

func (cat *Catalog) checkPiece(key string, groups []string, thing Appliance) error {
	at := func(name string) string { return fmt.Sprintf("%s (%s).%s", key, thing.ID, name) }
	for _, pick := range []struct {
		name, value string
		of          []string
	}{{"class", thing.Class, cat.classKeys()}, {"group", thing.Group, groups}, {"form", thing.Form, PieceForms},
		{"stand", thing.Stand, []string{StandFloor, StandWall, StandFlat}}, {"shape", thing.Shape, PieceShapes}} {
		if err := oneOf(FurnitureFile, at(pick.name), pick.value, pick.of); err != nil {
			return err
		}
	}
	if err := cat.checkSpacesOf(FurnitureFile, at("spaces"), thing.Spaces); err != nil {
		return err
	}
	if thing.Stand == StandWall != (thing.Level > 0) {
		return fileError(FurnitureFile, at("level"), "%g: how high what hangs is off the floor, above 0; none for what stands", thing.Level)
	}
	if (thing.Shape == BarL) != (thing.Side > 0) {
		return fileError(FurnitureFile, at("side"), "%g: an l's second arm; none for another shape", thing.Side)
	}
	if len(thing.Shapes) > 0 && !slices.Contains(thing.Shapes, thing.Shape) {
		return fileError(FurnitureFile, at("shapes"), "%s: its own, %s, among them", strings.Join(thing.Shapes, ", "), thing.Shape)
	}
	for _, shape := range thing.Shapes {
		if err := oneOf(FurnitureFile, at("shapes"), shape, PieceShapes); err != nil {
			return err
		}
	}
	if across := thing.Across(); thing.Shape == ShapeRound && thing.Width != *across {
		return fileError(FurnitureFile, key, "%s is round: as wide one way as the other, %g x %g", thing.ID, thing.Width, *across)
	}
	for _, size := range SizesOf(thing) {
		if size.Name != "level" && size.Name != "side" {
			if err := positive(FurnitureFile, at(size.Name), size.Value); err != nil {
				return err
			}
		}
		if limit := size.Limit; limit != nil && (!(limit[0] > 0 && limit[0] < limit[1]) || !limit.Holds(size.Value)) {
			return fileError(FurnitureFile, at("limits."+size.Name), "%v: the least and the most, above 0, with %g between them", *limit, size.Value)
		}
	}
	if limits := thing.Limits; limits != nil && slices.Contains(ShapesOf(thing), ShapeRound) {
		across := limits.Depth
		if thing.Stand == StandWall {
			across = limits.Height
		}
		if (limits.Width == nil) != (across == nil) {
			return fileError(FurnitureFile, at("limits"), "a round one is as wide one way as the other: the least and the most of both, or of neither")
		}
	}
	for i, size := range thing.Sizes {
		if len(size) != 2 && len(size) != 3 {
			return fileError(FurnitureFile, at(fmt.Sprintf("sizes[%d]", i)), "%v: width and depth, or width, depth and height", size)
		}
		for k, of := range SizesOf(thing)[:len(size)] {
			if of.Limit == nil && !near(size[k], of.Value) || of.Limit != nil && !of.Limit.Holds(size[k]) {
				return fileError(FurnitureFile, at(fmt.Sprintf("sizes[%d]", i)), "%v: a %s outside limits", size, of.Name)
			}
		}
	}
	for _, surface := range thing.Shows {
		if err := oneOf(FurnitureFile, at("shows"), surface, SurfaceKeys); err != nil {
			return err
		}
	}
	form := pieceForms[thing.Form]
	for _, surface := range form.shows {
		if !slices.Contains(thing.Shows, surface) {
			return fileError(FurnitureFile, at("shows"), "a %s is drawn in %s: all of them are wanted", thing.Form, strings.Join(form.shows, ", "))
		}
	}
	if _, ok := cat.Materials[thing.Body]; !ok && (thing.Body != "" || form.body) {
		return fileError(FurnitureFile, at("body"), "%q is not a material of %s", thing.Body, MaterialsFile)
	}
	if cabinet := thing.Form == "cabinet" || thing.Form == "vanity"; cabinet != (thing.Front != "") || cabinet && !slices.Contains(PieceFronts, thing.Front) {
		return fileError(FurnitureFile, at("front"), "%q: a cabinet's or a vanity's, one of %s", thing.Front, strings.Join(PieceFronts, ", "))
	}
	if (thing.Front == "drawers") != (thing.Drawers > 0) {
		return fileError(FurnitureFile, at("drawers"), "%d: how many a front of drawers has", thing.Drawers)
	}
	if (thing.Form == "table") != (thing.Under > 0) || thing.Under >= thing.Height {
		return fileError(FurnitureFile, at("under"), "%g: how thick a table's top is, less than it is high", thing.Under)
	}
	if (thing.Form == "chair") != (thing.Seat > 0) || thing.Seat >= thing.Height {
		return fileError(FurnitureFile, at("seat"), "%g: how high a chair's seat is, lower than its back", thing.Seat)
	}
	if clear := thing.Clear; clear != nil && !(clear.Front >= 0 && clear.Beside >= 0 && clear.BothFrom >= 0) {
		return fileError(FurnitureFile, at("clear"), "%+v: 0 or more", *clear)
	}
	return nil
}

func (cat *Catalog) classKeys() []string { return slices.Sorted(maps.Keys(cat.classByKey)) }

// checkSpacesOf: the spaces something is offered in, at least one, each of spaces.yaml.
func (cat *Catalog) checkSpacesOf(file, key string, spaces []string) error {
	if len(spaces) == 0 {
		return fileError(file, key, "a space of %s at least", SpacesFile)
	}
	for _, id := range spaces {
		if !slices.ContainsFunc(cat.Spaces, func(space Space) bool { return space.ID == id }) {
			return fileError(file, key, "%q is not a space of %s", id, SpacesFile)
		}
	}
	return nil
}

func (cat *Catalog) checkSpaces() error {
	ids := map[string]bool{}
	for i := range cat.Spaces {
		space, key := &cat.Spaces[i], fmt.Sprintf("spaces[%d]", i)
		if space.ID == "" || space.Name == "" || ids[space.ID] {
			return fileError(SpacesFile, key, "an id no other space has and a name are required")
		}
		ids[space.ID] = true
		if space.Planner == "" && space.ID == SpaceKitchen {
			space.Planner = PlannerKitchen
		}
		if !space.Ready { // of an earlier version, or of one yet to come
			space.Shapes, space.Surfaces, space.Offers, space.Models = []Shape{}, []string{}, []string{}, map[string][]string{}
			continue
		}
		if strings.ContainsAny(space.ID, `/\:*?"<>|. `) {
			return fileError(SpacesFile, key+".id", "%q: it goes into the names of files", space.ID)
		}
		if (space.ID == SpaceKitchen) != (space.Planner == PlannerKitchen) || space.Planner != PlannerKitchen && space.Planner != PlannerFurniture {
			return fileError(SpacesFile, key+".planner", "%q: %s for the space %s, %s for any other", space.Planner, PlannerKitchen, SpaceKitchen, PlannerFurniture)
		}
		if err := cat.checkSpace(key, space); err != nil {
			return err
		}
	}
	if !ids[SpaceKitchen] {
		return fileError(SpacesFile, "spaces", "the space %q is missing: the planner plans it", SpaceKitchen)
	}
	return nil
}

// checkSpace: what a space that is ready says of its rooms and what goes into them, and what comes of it (Shapes,
// Surfaces, Models).
func (cat *Catalog) checkSpace(key string, space *Space) error {
	if space.Planner == PlannerFurniture && !slices.ContainsFunc(cat.Appliances.Values[KindPiece].Options, func(thing Appliance) bool { return space.Offered(KindPiece, thing) }) {
		return fileError(SpacesFile, key+".ready", "%s has nothing for a space %s", FurnitureFile, space.ID)
	}
	space.Offers, space.Models = append([]string{}, space.Offers...), map[string][]string{}
	for kind := range ItemSurfaces {
		space.Models[kind] = []string{}
		for _, model := range cat.Appliances.Values[kind].Options {
			if space.Offered(kind, model) {
				space.Models[kind] = append(space.Models[kind], model.ID)
			}
		}
	}
	for _, kind := range space.Offers {
		if err := oneOf(SpacesFile, key+".offers", kind, spaceOffers); err != nil {
			return err
		}
	}
	for _, id := range slices.Sorted(maps.Keys(space.Rooms)) {
		if !slices.ContainsFunc(cat.Shapes, func(shape Shape) bool { return shape.ID == id }) {
			return fileError(SpacesFile, key+".rooms."+id, "not a shape of %s", RoomsFile)
		}
	}
	for _, shape := range cat.Shapes {
		room, ok := space.Rooms[shape.ID]
		if ok {
			var err error
			if shape, err = cat.shapeOf(key+".rooms."+shape.ID, shape, room); err != nil {
				return err
			}
		}
		space.Shapes = append(space.Shapes, shape)
	}
	shown := map[string]bool{}
	for _, kind := range cat.Appliances.Keys {
		for _, option := range cat.Appliances.Values[kind].Options {
			if Furniture(kind) && space.Offered(kind, option) {
				for _, surface := range append(slices.Clone(ItemSurfaces[kind]), option.Shows...) {
					shown[surface] = true
				}
			}
		}
	}
	for _, surface := range SurfaceKeys {
		if surface == "walls" || surface == "floor" || shown[surface] || space.Planner == PlannerKitchen && slices.Contains(kitchenSurfaces, surface) {
			space.Surfaces = append(space.Surfaces, surface)
			if _, ok := cat.Finishes.Values[surface]; !ok {
				return fileError(MaterialsFile, "finishes", "the surface %q is missing: a %s shows it", surface, strings.ToLower(space.Name))
			}
		}
	}
	for _, surface := range slices.Sorted(maps.Keys(space.Finishes)) {
		if !slices.Contains(space.Surfaces, surface) {
			return fileError(SpacesFile, key+".finishes."+surface, "not a surface of it: %s", strings.Join(space.Surfaces, ", "))
		}
		if err := cat.CheckFinish(surface, space.Finishes[surface]); err != nil {
			return fileError(SpacesFile, key+".finishes."+surface, "%v", err)
		}
	}
	for i, want := range space.Wants {
		if len(want.Things) == 0 || want.Say == "" {
			return fileError(SpacesFile, fmt.Sprintf("%s.wants[%d]", key, i), "things and what to say without them are required")
		}
		for _, id := range want.Things {
			if err := cat.checkOffered(fmt.Sprintf("%s.wants[%d].things", key, i), *space, id); err != nil {
				return err
			}
		}
	}
	var names []string
	for i, line := range space.Furnish {
		lkey := fmt.Sprintf("%s.furnish[%d]", key, i)
		if len(line.Things) == 0 {
			return fileError(SpacesFile, lkey+".things", "one at least")
		}
		if err := oneOf(SpacesFile, lkey+".at", line.At, PlacedAt); err != nil {
			return err
		}
		if by := line.At != "wall" && line.At != "corner"; by && !slices.Contains(names, line.To) || !by && line.To != "" {
			return fileError(SpacesFile, lkey+".to", "%q: what an earlier line calls its thing (as), for one placed by another", line.To)
		}
		for j, sized := range line.Things {
			tkey := fmt.Sprintf("%s.things[%d]", lkey, j)
			if err := cat.checkOffered(tkey, *space, sized.ID); err != nil {
				return err
			}
			thing, _ := cat.Appliance(KindPiece, sized.ID)
			if hangs := line.At == "over"; hangs != (thing.Stand == StandWall) && (hangs || line.At != "wall" && line.At != "corner") {
				return fileError(SpacesFile, tkey, "%s: what is over another hangs on a wall, what is by it stands", sized.ID)
			}
			if (line.At == "under") != (thing.Stand == StandFlat) {
				return fileError(SpacesFile, tkey, "%s: what is under another lies flat, and nothing else does", sized.ID)
			}
			for k, size := range []float64{sized.Width, sized.Depth, sized.Height} {
				if limit := SizesOf(thing)[k]; size != 0 && (limit.Limit == nil || !limit.Limit.Holds(size)) {
					return fileError(SpacesFile, tkey+"."+limit.Name, "%g: outside limits of %s", size, FurnitureFile)
				}
			}
		}
		names = append(names, line.As)
	}
	return nil
}

// checkOffered: a thing of furniture.yaml that is for a space.
func (cat *Catalog) checkOffered(key string, space Space, id string) error {
	if thing, ok := cat.Appliance(KindPiece, id); !ok || !space.Offered(KindPiece, thing) {
		return fileError(SpacesFile, key, "%q is not a thing of %s for a space %s", id, FurnitureFile, space.ID)
	}
	return nil
}

// shapeOf is a room's shape with the sizes and the openings a new room of a space has.
func (cat *Catalog) shapeOf(key string, shape Shape, room SpaceRoom) (Shape, error) {
	values := maps.Clone(shape.Params.Values)
	for _, given := range []struct {
		name  string
		sizes map[string]float64
	}{{"least", room.Least}, {"sizes", room.Sizes}} {
		for _, param := range slices.Sorted(maps.Keys(given.sizes)) {
			value, ok := values[param]
			if !ok {
				return shape, fileError(SpacesFile, key+"."+given.name+"."+param, "the shape takes %s", strings.Join(shape.Params.Keys, ", "))
			}
			if given.name == "least" {
				value.Min = given.sizes[param]
			} else {
				value.Default = given.sizes[param]
			}
			if !(value.Min > 0 && value.Min <= value.Default && value.Default <= value.Max) {
				return shape, fileError(SpacesFile, key+"."+given.name+"."+param, "%g: from %g to %g", given.sizes[param], value.Min, value.Max)
			}
			values[param] = value
		}
	}
	shape.Params.Values = values
	if room.Openings != nil {
		if err := cat.checkDefaults(SpacesFile, key, shape.ID, room.Openings); err != nil {
			return shape, err
		}
		shape.Openings = room.Openings
	}
	return shape, nil
}
