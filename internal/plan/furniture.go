package plan

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/Akaiko1/magicrooms/internal/catalog"
	"github.com/Akaiko1/magicrooms/internal/geom"
)

// Dining is a table with its chairs where it stands.
type Dining struct {
	Table  geom.Rect   `json:"table"` // an oval or a round top fills it edge to edge
	Shape  string      `json:"shape"`
	Chairs []geom.Rect `json:"chairs"` // each from its back (Depth 0) to its front: see SeatRect
	Item   int         `json:"item"`
}

// Bench is a corner bench where it stands: its two seats, each from its back (Depth 0) to its front.
type Bench struct {
	Seats [2]geom.Rect `json:"seats"`
	Item  int          `json:"item"`
}

// itemRect is the floor an item of a size stands on, about its middle.
func itemRect(piece catalog.Appliance, item Item) geom.Rect {
	dir := geom.FromAngle(item.Angle)
	centre := geom.Vec2{X: item.X, Y: item.Y}
	return geom.Rect{Origin: centre.Sub(dir.Scale(piece.Width / 2)).Sub(dir.Left().Scale(piece.Depth / 2)), Dir: dir, Length: piece.Width, Depth: piece.Depth}
}

// furnish places the plan's items, but the small appliances (appliances): they stand on what else there is.
func (a *Analysis) furnish(cat *catalog.Catalog, spec *Spec) {
	for i, item := range spec.Items {
		switch item.Kind {
		case ItemSmall:
			continue
		case ItemPiece:
			a.Pieces = append(a.Pieces, stand(cat, i, item))
			continue
		}
		piece := Furniture(cat, item)
		floor := itemRect(piece, item)
		if item.Kind == ItemBar {
			bar := placeBar(cat, i, item, a.ceiling)
			seats := item.Chairs
			if seats == nil {
				seats = BarSeats(cat, piece)
			}
			for _, seat := range seats {
				bar.Chairs = append(bar.Chairs, SeatRect(SeatSize(cat, item.Kind), bar.Box, seat))
			}
			a.Bars = append(a.Bars, bar)
			continue
		}
		if item.Kind == ItemBench {
			along, side, deep := floor.Dir, floor.Dir.Left(), cat.Kitchen.Bench.SeatDepth
			a.Benches = append(a.Benches, Bench{Item: i, Seats: [2]geom.Rect{
				{Origin: floor.Origin, Dir: along, Length: floor.Length, Depth: deep},
				{Origin: floor.Origin.Add(side.Scale(floor.Depth)), Dir: side.Scale(-1), Length: floor.Depth - deep, Depth: deep},
			}})
			continue
		}
		seats := item.Chairs
		if seats == nil {
			seats = DefaultSeats(cat, piece)
		}
		rects := make([]geom.Rect, len(seats))
		for c, seat := range seats {
			rects[c] = SeatRect(SeatSize(cat, item.Kind), floor, seat)
		}
		a.Dining = append(a.Dining, Dining{Table: floor, Shape: piece.Shape, Chairs: rects, Item: i})
	}
}

// SeatSize is the floor a seat of an item of a kind takes, across and from its back to its front: a bar counter's stool,
// a table's chair.
func SeatSize(cat *catalog.Catalog, kind string) geom.Vec2 {
	if kind == ItemBar {
		return stoolSize(cat)
	}
	return geom.Vec2{X: cat.Kitchen.Chair.Width, Y: cat.Kitchen.Chair.Depth}
}

// SeatRect is the floor a seat of a size (SeatSize) takes where it stands in the frame of the box round its table or its
// counter, from its back (Depth 0) to its front.
func SeatRect(size geom.Vec2, table geom.Rect, seat Seat) geom.Rect {
	along, side := table.Dir, table.Dir.Left()
	centre := table.Centre().Add(along.Scale(seat.X)).Add(side.Scale(seat.Y))
	turn := geom.FromAngle(seat.Facing)
	facing := along.Scale(turn.X).Add(side.Scale(turn.Y))
	dir := facing.Left().Scale(-1)
	back := centre.Sub(facing.Scale(size.Y / 2))
	return geom.Rect{Origin: back.Sub(dir.Scale(size.X / 2)), Dir: dir, Length: size.X, Depth: size.Y}
}

// DefaultSeats are the chairs a table comes with: round one evenly, a long one along its long sides, an
// odd one at an end and, past four seats, one at each end; each pushed in under the table (kitchen.yaml,
// chair.tuck), between the legs of one with sides.
func DefaultSeats(cat *catalog.Catalog, table catalog.Appliance) []Seat {
	chair := cat.Kitchen.Chair
	tuck := chair.Depth * chair.Tuck
	out := []Seat{}
	// put stands a chair with its front at (x, y) of the table's frame, facing the table along facing.
	put := func(x, y, facing float64) {
		back := geom.FromAngle(facing + 180).Scale(chair.Depth / 2)
		out = append(out, Seat{X: x + back.X, Y: y + back.Y, Facing: facing})
	}
	if table.Shape == catalog.ShapeRound {
		for k := range table.Seats {
			outward := 360 * (float64(k) + 0.5) / float64(table.Seats)
			front := geom.FromAngle(outward).Scale(table.Width/2 - tuck)
			put(front.X, front.Y, outward+180)
		}
		return out
	}
	if table.Depth > table.Width {
		// Its long sides run across its frame: the chairs of the table lying along it, a quarter turn on.
		table.Width, table.Depth = table.Depth, table.Width
		for _, seat := range DefaultSeats(cat, table) {
			out = append(out, Seat{X: -seat.Y, Y: seat.X, Facing: seat.Facing + 90})
		}
		return out
	}
	ends := table.Seats % 2
	if table.Seats > 4 && ends == 0 {
		ends = 2
	}
	perSide, between := (table.Seats-ends)/2, table.Width
	if table.Shape == catalog.ShapeRectangle {
		between -= 2 * (cat.Kitchen.Table.Under + cat.Kitchen.Table.Leg)
	}
	for _, sign := range []float64{-1, 1} {
		for k := range perSide {
			offset := (float64(k) + 0.5 - float64(perSide)/2) * between / float64(perSide)
			edge := table.Depth / 2
			if table.Shape == catalog.ShapeOval {
				edge *= math.Sqrt(1 - math.Pow(2*offset/table.Width, 2))
			}
			put(offset, sign*(edge-tuck), -sign*90)
		}
	}
	for k := range ends {
		sign := []float64{1, -1}[k%2]
		put(sign*(table.Width/2-tuck), 0, 90+sign*90)
	}
	return out
}

// CheckSeats says which of the catalog's tables and bar counters comes with chairs or stools that would stand in one
// another or, at a counter, in one of its legs, if one does.
func CheckSeats(cat *catalog.Catalog) error {
	for _, kind := range []string{catalog.KindDining, catalog.KindBar} {
		for i, option := range cat.Appliances.Values[kind].Options { // none of a kind the catalog leaves out
			item := Item{Kind: kind, Model: option.ID}
			a := &Analysis{ceiling: cat.Height.Default}
			a.furnish(cat, &Spec{Items: []Item{item}})
			pieces := a.pieces(cat, &Spec{Items: []Item{item}})
			for k, p := range pieces {
				if p.chair < 0 {
					continue
				}
				if slices.ContainsFunc(pieces[:k], func(other piece) bool { return clash(cat, p, other) }) {
					return fmt.Errorf("%s: appliances.%s.options[%d].seats: %s has no room round it for %d seats", catalog.AppliancesFile, kind, i, option.ID, option.Seats)
				}
			}
		}
	}
	return nil
}

// The pieces of furniture there are besides the things of furniture.yaml, as they are called (piece.is): a table, a bench's
// seat, a bar counter with its legs, each of its stools.
const (
	tablePiece = "table"
	benchPiece = "bench"
	barPiece   = "bar counter"
	stoolPiece = "stool"
)

// piece is a piece of furniture that takes its own floor: a table, one of its chairs, a bench's seat, a bar counter
// with its legs, one of its stools, a thing of furniture.yaml.
type piece struct {
	name        string
	rect        geom.Rect // a bar counter's: the box round it
	oval        bool      // its outline is the ellipse in rect: a round table's too, a stool's
	height      float64
	item, chair int         // chair is -1 but for a chair or a stool
	outline     []geom.Vec2 // of one of its own shape: its edge, parts its convex parts
	parts       [][]geom.Vec2
	// A bar counter's: its top goes from under to height, over its legs.
	under float64
	legs  []body
	stood *Stood // a thing of furniture.yaml, as it stands
}

// is says whether it is one of the kitchen's (tablePiece and so on): never a thing of furniture.yaml, whatever it is called.
func (p piece) is(name string) bool { return p.stood == nil && p.name == name }

// bar says whether it is a bar counter: held up by its legs, its top reaching over what is lower.
func (p piece) bar() bool { return p.is(barPiece) }

// outlines are the floor the piece takes in convex parts, less a margin all round: of a bar counter its top's.
func (p piece) outlines(margin float64) [][]geom.Vec2 {
	if p.parts != nil {
		out := make([][]geom.Vec2, len(p.parts))
		for i, part := range p.parts {
			out[i] = geom.Inset(part, margin)
		}
		return out
	}
	rect := p.rect.Grow(-margin)
	if p.oval {
		return [][]geom.Vec2{rect.Ellipse()}
	}
	corners := rect.Corners()
	return [][]geom.Vec2{corners[:]}
}

// top are the bodies of a bar counter's top.
func (p piece) top() []body {
	out := make([]body, len(p.parts))
	for i, part := range p.parts {
		out[i] = body{part, p.under, p.height}
	}
	return out
}

// bodies are what the piece takes of the room: all its height; a table its top and, in from its edge, the room its legs
// stand round; a bar counter its top and its legs.
func (p piece) bodies(cat *catalog.Catalog) []body {
	switch {
	case p.stood != nil:
		return p.stood.bodies(cat)
	case p.bar():
		return append(p.top(), p.legs...)
	}
	outline := p.outlines(0)[0]
	if !p.is(tablePiece) {
		return []body{{outline, 0, p.height}}
	}
	table := cat.Kitchen.Table
	return []body{{outline, p.height - table.Top, p.height}, {p.outlines(table.Under)[0], 0, p.height - table.Top}}
}

// pieces are the furniture of the plan in the order of its items.
func (a *Analysis) pieces(cat *catalog.Catalog, spec *Spec) []piece {
	var out []piece
	for _, d := range a.Dining {
		height := Furniture(cat, spec.Items[d.Item]).Height
		out = append(out, piece{name: tablePiece, rect: d.Table, oval: d.Shape != catalog.ShapeRectangle, height: height, item: d.Item, chair: -1})
		for c, chair := range d.Chairs {
			out = append(out, piece{name: "chair", rect: chair, height: cat.Kitchen.Chair.Back, item: d.Item, chair: c})
		}
	}
	for _, bench := range a.Benches {
		height := Furniture(cat, spec.Items[bench.Item]).Height
		for _, seat := range bench.Seats {
			out = append(out, piece{name: benchPiece, rect: seat, height: height, item: bench.Item, chair: -1})
		}
	}
	for _, bar := range a.Bars {
		legs := make([]body, len(bar.Legs))
		for i, leg := range bar.Legs {
			legs[i] = body{leg.Outline, leg.Z0, leg.Z1}
		}
		out = append(out, piece{name: barPiece, rect: bar.Box, height: bar.Height, item: bar.Item, chair: -1, outline: bar.Outline, parts: bar.Parts, under: bar.Under, legs: legs})
		for c, stool := range bar.Chairs {
			out = append(out, piece{name: stoolPiece, rect: stool, oval: true, height: bar.Seat, item: bar.Item, chair: c})
		}
	}
	for i := range a.Pieces {
		out = append(out, pieceOf(&a.Pieces[i]))
	}
	slices.SortStableFunc(out, func(x, y piece) int { return cmp.Compare(x.item, y.item) })
	return out
}

// pieceOf is a thing of furniture.yaml as a piece of furniture.
func pieceOf(s *Stood) piece {
	return piece{name: lower(s.Made.Name), rect: s.Box, height: s.Z1, item: s.Item, chair: -1, outline: s.Outline, parts: s.Parts, stood: s}
}

// clash says whether two pieces of furniture stand in one place. A table's top may reach over a bench's
// seat; its own chairs, a counter's own stools, may stand under its top as far as their middles, never in its legs.
func clash(cat *catalog.Catalog, one, other piece) bool {
	if one.rect.Centre().Dist(other.rect.Centre()) > (math.Hypot(one.rect.Length, one.rect.Depth)+math.Hypot(other.rect.Length, other.rect.Depth))/2 {
		return false // the boxes round them do not meet, whatever their shapes
	}
	if one.chair < 0 {
		one, other = other, one
	}
	if one.item == other.item && other.chair < 0 {
		return one.chair >= 0 && (onTop(other, one.rect.Centre()) || collide(one.bodies(cat), other.legs))
	}
	for _, pair := range [][2]*piece{{&one, &other}, {&other, &one}} {
		if pair[0].is(benchPiece) && pair[1].is(tablePiece) {
			pair[0].rect.Depth -= cat.Kitchen.Bench.TableOver
		}
	}
	return collide(one.bodies(cat), other.bodies(cat))
}

// onTop says whether a point of the floor is under a table's or a counter's top, off its edge: a counter's whole top,
// where two of its parts meet too.
func onTop(table piece, point geom.Vec2) bool {
	if table.parts != nil {
		return geom.Polygon(table.outline).StrictlyContains(point)
	}
	local := point.Sub(table.rect.Centre())
	x, y := 2*local.Dot(table.rect.Dir)/table.rect.Length, 2*local.Dot(table.rect.Dir.Left())/table.rect.Depth
	if table.oval {
		return math.Hypot(x, y) < 1-1e-6
	}
	return math.Max(math.Abs(x), math.Abs(y)) < 1-1e-6
}

// checkFurniture: every piece in the room, off the units, what the openings keep clear and the other pieces, a bar
// counter and a thing of furniture.yaml off a water riser and a sink's tap too, that thing under the ceiling and, where it
// hangs, on a wall (hung), and with room behind each chair or stool to pull it out and sit; each bar counter held up
// (checkBars), each thing with the floor it wants free round it (checkPieces). One error names a piece, the first that
// holds.
func (a *Analysis) checkFurniture(cat *catalog.Catalog, spec *Spec) {
	var units []body
	for _, placed := range a.units() {
		units = append(units, placed.bodies()...)
	}
	a.Fixtures = a.fixtures(cat, spec)
	fixtures := a.Fixtures
	pieces := a.furniture
	wrong := make([]bool, len(pieces))
	for i, p := range pieces {
		count, rule := 0, "dining"
		if p.stood != nil {
			rule = ruleFurniture
		}
		stands, what := a.misplaced(cat, spec, p, units)
		for j, other := range pieces[:i] {
			if !clash(cat, p, other) {
				continue
			}
			wrong[i], wrong[j] = true, true
			count++
			switch {
			case what != "":
			case p.stood != nil || other.stood != nil:
				what = "where the " + other.name + " does"
			default:
				what = "on a " + other.name
			}
		}
		wrong[i] = wrong[i] || what != ""
		if what == "" {
			continue
		}
		// A bench's two seats are one thing to move.
		if p.is(benchPiece) && i > 0 && pieces[i-1].item == p.item && wrong[i-1] {
			a.Checks[len(a.Checks)-1].Count += max(1, count)
			continue
		}
		article := "The "
		if p.chair >= 0 {
			article = "A "
		}
		a.notePiece(Error, rule, p, 1, "%s%s %s %s", article, p.name, stands, what).Count = max(1, count)
	}
	standing := map[int]bool{}
	for i, p := range pieces {
		standing[p.item] = standing[p.item] || wrong[i]
	}
	a.checkPieces(cat, spec, standing)
	a.checkBars(cat, spec, units, fixtures, wrong)
	// The tightest chair of each table and stool of each counter, of those that stand right: the room behind it, and
	// before a stool the room for the knees under the counter.
	type short struct {
		by, have, want float64
		p              piece
	}
	behind, knees := map[int]short{}, map[int]short{}
	tighter := func(of map[int]short, p piece, have, want float64) {
		if want-have > of[p.item].by+1e-9 {
			of[p.item] = short{want - have, have, want, p}
		}
	}
	for i, p := range pieces {
		if p.chair < 0 || wrong[i] {
			continue
		}
		if room, ok := a.behindSeat(p); ok {
			tighter(behind, p, room, cat.Kitchen.Rules.Seating)
		}
		if room, ok := a.kneeRoom(p, units); ok {
			tighter(knees, p, room, cat.Kitchen.Rules.KneesWanted(a.barOf(p.item).Height))
		}
	}
	for item := range spec.Items {
		if s, ok := behind[item]; ok {
			parent := "table"
			if s.p.is(stoolPiece) {
				parent = "counter"
			}
			a.notePiece(Warning, "dining", s.p, s.by, "Behind a %s: %s from the %s to a wall or a unit, %s wanted to pull it out and sit", s.p.name, mm(s.have), parent, mm(s.want))
		}
		if s, ok := knees[item]; ok {
			a.notePiece(Warning, "dining", s.p, s.by, "Before a stool: %s for the knees under the counter, to what stands there as high as the seat; %s wanted at its height", mm(s.have), mm(s.want))
		}
	}
}

// misplaced says what is wrong with where a piece of furniture is, whatever other furniture there is, and how it is there:
// stands, hangs or is; "" for nothing.
func (a *Analysis) misplaced(cat *catalog.Catalog, spec *Spec, p piece, units []body) (stands, what string) {
	stands = "stands"
	if p.stood != nil {
		if p.stood.Hangs() {
			stands, what = "hangs", a.hung(cat, spec.Room, *p.stood)
		}
		if over := p.height - a.ceiling; over > 1e-6 {
			stands, what = "is", mm(over)+" too high for the ceiling"
		}
	}
	if what != "" {
		return stands, what
	}
	if slices.ContainsFunc(p.outlines(InsideFurniture), func(part []geom.Vec2) bool { return !a.Outline.ContainsOutline(part) }) {
		return stands, "outside the room"
	}
	own := p.bodies(cat)
	if collide(own, units) {
		return stands, "on the units"
	}
	if keep := a.inWayOfPiece(cat, spec, p); keep != nil {
		return stands, "in the way of " + a.theOpening(cat, spec, keep.Opening)
	}
	if i := slices.IndexFunc(a.Fixtures, func(f Fixture) bool { return (p.bar() || p.stood != nil) && collide(own, f.body()) }); i >= 0 {
		return stands, "in the way of " + a.Fixtures[i].Name
	}
	return stands, ""
}

// holds says whether a room of furniture (a, the plan as it is without it) has room for one more of its things where it is
// said to be: what is not wrong there by the first of the checks, and in no other furniture. It is far quicker than
// Analyse, which has the rest of the rules.
func (a *Analysis) holds(cat *catalog.Catalog, spec *Spec, item Item) bool {
	stood := stand(cat, -1, item)
	p := pieceOf(&stood)
	if _, what := a.misplaced(cat, spec, p, nil); what != "" {
		return false
	}
	return !slices.ContainsFunc(a.furniture, func(other piece) bool { return clash(cat, p, other) })
}

// notePiece adds a check of a rule about a piece of furniture, marked on it: a chair or a stool in its middle, anything
// else (whose middle is where it is picked up) on a corner of it. A bar counter's own (checkBars) are of "bar", so that
// one of them is not taken for a collision the counter had before (the page's fresh).
func (a *Analysis) notePiece(severity, rule string, p piece, excess float64, format string, args ...any) *Check {
	at := p.rect.Centre()
	switch {
	case p.bar():
		at = geom.Mean(p.parts[len(p.parts)-1]) // on its top: of a convex part
	case p.chair < 0:
		at = p.rect.Corners()[2]
	}
	check := a.note(severity, rule, excess, format, args...)
	check.Item, check.Chair, check.At = p.item, p.chair, &at
	return check
}

// inWayOfPiece is the keepout a piece of furniture stands in, nil when none. A bar counter's top may go before a window,
// as a worktop may (checkBars warns of it), never its legs. A thing of furniture.yaml may stand in more (letsThing).
func (a *Analysis) inWayOfPiece(cat *catalog.Catalog, spec *Spec, p piece) *Keepout {
	if p.stood != nil {
		return a.blocks(p.bodies(cat), func(k Keepout) bool { return letsThing(spec, k, p.stood.Z0) })
	}
	if !p.bar() {
		return a.blocks(p.bodies(cat), nil)
	}
	if keep := a.blocks(p.legs, nil); keep != nil {
		return keep
	}
	return a.blocks(p.top(), func(k Keepout) bool { return k.Clear == catalog.ClearLight })
}

// letsThing says whether a keepout lets a thing of furniture.yaml there that is so far up from the floor: before a window
// (checkPieces warns of it), a recess or an arch, and over a door (hung says what is wrong with one hanging on a hole in
// its wall).
func letsThing(spec *Spec, k Keepout, from float64) bool {
	switch k.Clear {
	case catalog.ClearLight, catalog.ClearRecess, catalog.ClearOpen:
		return true
	case catalog.ClearPassage:
		door := spec.Room.Openings[k.Opening]
		return from >= door.Sill+door.Height-1e-6
	}
	return false
}

// Fixture is what stands in the kitchen that a bar counter's top could run into though a unit's body is clear of it: a
// water riser up to the ceiling, what stands on a unit's worktop (onWorktop: a sink's tap, a hob's top); the floor it
// takes, from Z0 to Z1. The page keeps a counter off them as checkFurniture does (edit.js, clashes).
type Fixture struct {
	Name    string      `json:"name"`
	Ref     *Ref        `json:"ref"` // the opening or unit it belongs to
	Outline []geom.Vec2 `json:"outline"`
	Z0      float64     `json:"z0"`
	Z1      float64     `json:"z1"`
}

func (f Fixture) body() []body { return []body{{f.Outline, f.Z0, f.Z1}} }

func (a *Analysis) fixtures(cat *catalog.Catalog, spec *Spec) []Fixture {
	out := []Fixture{}
	for i, opening := range spec.Room.Openings {
		if opening.Kind != "riser" {
			continue
		}
		centre, radius := Riser(cat, a.Walls[opening.Wall], opening, Recessed(cat, spec.Room, i))
		out = append(out, Fixture{a.theOpening(cat, spec, i), refOpening(i), geom.Circle(centre, radius, LegCorners), 0, a.ceiling})
	}
	for _, p := range a.Placed {
		what, bodies := p.onWorktop(cat)
		for _, b := range bodies {
			out = append(out, Fixture{"the " + what + " of the " + lower(p.Name), refUnit(&p), b.outline, b.z0, b.z1})
		}
	}
	return out
}

// behindSeat is how far from its table or its counter the wall or the unit behind a chair or a stool is, and whether it
// faces its table or its counter at all.
func (a *Analysis) behindSeat(p piece) (float64, bool) {
	if d := slices.IndexFunc(a.Dining, func(d Dining) bool { return d.Item == p.item }); d >= 0 {
		room, ok := a.behindChair(a.Dining[d], p.rect)
		if back := p.rect.Dir.Left().Scale(-1); ok {
			far, _ := a.ray(p.rect.Centre(), back, -1)
			for _, s := range a.Pieces { // furniture behind it stops it as a wall does, but what is moved aside
				if s.Lies() || s.Made.Moves || s.Z0 >= p.height {
					continue
				}
				for _, part := range s.Parts {
					if d := rayTo(p.rect.Centre(), back, part); d < far {
						room, far = room-(far-d), d
					}
				}
			}
		}
		return room, ok
	}
	edge, ok := a.toCounter(p)
	if !ok {
		return 0, false
	}
	facing, centre := p.rect.Dir.Left(), p.rect.Centre()
	// Behind it: a wall, a unit, or a table, a bench or a counter, its own other arm too; not the edge of its own that its
	// middle is on, when it is pushed in that far.
	back, leave := facing.Scale(-1), 1e-5
	behind, _ := a.ray(centre, back, -1)
	for _, other := range a.furniture {
		if other.chair >= 0 {
			continue
		}
		for _, part := range other.outlines(0) {
			if other.item == p.item {
				behind = math.Min(behind, rayTo(centre.Add(back.Scale(leave)), back, part)+leave)
			} else {
				behind = math.Min(behind, rayTo(centre, back, part))
			}
		}
	}
	return edge + behind, true
}

// toCounter is how far before a stool, the way it faces, the edge of its counter's top is, and whether it faces it at
// all.
func (a *Analysis) toCounter(p piece) (float64, bool) {
	edge, facing, centre := math.Inf(1), p.rect.Dir.Left(), p.rect.Centre()
	for _, part := range a.barOf(p.item).Parts {
		edge = math.Min(edge, rayTo(centre, facing, part))
	}
	return edge, !math.IsInf(edge, 1)
}

// kneeRoom is how far under a stool's counter, the way the stool faces it, its knees go from the edge of the top: to a
// wall, or to a unit (of those given), a radiator or a leg of the counter that is there at the height of the seat, where
// the knees are: from its bottom up to, not at, its top, so that a worktop on its cabinet is there at the seam and what
// is no higher than the seat the knees pass over. Whether it is a stool that faces its counter, too; infinite when
// nothing is that way.
func (a *Analysis) kneeRoom(p piece, units []body) (float64, bool) {
	if !p.is(stoolPiece) {
		return 0, false
	}
	edge, ok := a.toCounter(p)
	if !ok {
		return 0, false
	}
	facing, centre, knees := p.rect.Dir.Left(), p.rect.Centre(), p.height
	stop := rayInside(centre, facing, a.Outline)
	stopAt := func(b body) {
		if b.z0-1e-6 <= knees && knees < b.z1-1e-6 {
			stop = math.Min(stop, rayTo(centre, facing, b.outline))
		}
	}
	for _, b := range units {
		stopAt(b)
	}
	if own := slices.IndexFunc(a.furniture, func(o piece) bool { return o.item == p.item && o.bar() }); own >= 0 {
		for _, leg := range a.furniture[own].legs {
			stopAt(leg)
		}
	}
	for _, keep := range a.Keepouts {
		if keep.solid() {
			stopAt(keep.body())
		}
	}
	return math.Max(0, stop-edge), true
}

// barOf is the bar counter of an item.
func (a *Analysis) barOf(item int) *Bar {
	return &a.Bars[slices.IndexFunc(a.Bars, func(b Bar) bool { return b.Item == item })]
}

// legsMeet says whether any two of a counter's legs stand in one another.
func legsMeet(legs []body) bool {
	for i, leg := range legs {
		for _, other := range legs[:i] {
			if geom.Overlap(leg.outline, other.outline) {
				return true
			}
		}
	}
	return false
}

// RestOn is how far a counter's underside may be from the top of a unit under it and still rest on it.
const RestOn = 0.005

// checkBars: each bar counter is held up, by its legs, by the brackets that fit along a wall its edge runs at and by a
// unit it rests on, its legs apart; and where it stands right (wrong: not), none of its ends reaching too far past what
// holds it nor too long a stretch between two (kitchen.yaml rules), a radiator under it far enough under its top, its
// top not over a window's sill.
// The brackets that fit are kept for the drawing.
func (a *Analysis) checkBars(cat *catalog.Catalog, spec *Spec, units []body, fixtures []Fixture, wrong []bool) {
	rules := cat.Kitchen.Rules
	for i, p := range a.furniture {
		if !p.bar() {
			continue
		}
		bar := a.barOf(p.item)
		bar.Brackets = a.bracketsOf(cat, spec.Room, bar, func(b body) bool {
			if collide([]body{b}, units) || a.blocks([]body{b}, nil) != nil || slices.ContainsFunc(fixtures, func(f Fixture) bool { return collide([]body{b}, f.body()) }) {
				return false
			}
			return !slices.ContainsFunc(a.furniture, func(other piece) bool { return other.item != p.item && collide([]body{b}, other.bodies(cat)) })
		})
		// Its legs and what holds it up are told whatever else is wrong with it (the page has them so, Layout.clashes):
		// moved clear of the rest, it has the error it had. How far apart they hold it waits until it stands where it may.
		if legsMeet(p.legs) {
			a.notePiece(Error, "bar", p, 1, "The bar counter's legs stand in one another: give it fewer legs, or another kind")
			continue
		}
		var holds []support
		for _, leg := range bar.Legs {
			holds = append(holds, support{leg.Along, leg.Along})
		}
		for _, bracket := range bar.Brackets {
			s := onPath(bar.Path, bracket.Centre())
			holds = append(holds, support{s, s})
		}
		for _, unit := range units {
			if math.Abs(unit.z1-bar.Under) <= RestOn {
				holds = append(holds, restsOn(bar, unit.outline)...)
			}
		}
		if len(holds) == 0 {
			a.notePiece(Error, "bar", p, 1, "The bar counter stands on nothing: give it legs, or stand it at a wall or on a unit")
			continue
		}
		if wrong[i] {
			continue
		}
		slices.SortFunc(holds, func(x, y support) int { return cmp.Compare(x.lo, y.lo) })
		reach, gap, held := holds[0].lo, 0.0, holds[0].hi
		for _, h := range holds[1:] {
			gap = math.Max(gap, h.lo-held)
			held = math.Max(held, h.hi)
		}
		reach = math.Max(reach, pathLength(bar.Path)-held)
		if reach >= rules.BarOverhang-1e-6 {
			a.notePiece(Warning, "bar", p, reach-rules.BarOverhang, "An end of the bar counter reaches %s past its last leg or bracket: from %s it wants a leg under it", mm(reach), mm(rules.BarOverhang))
		}
		if gap > rules.BarSpan+1e-6 {
			a.notePiece(Warning, "bar", p, gap-rules.BarSpan, "The bar counter goes %s between two of its legs or brackets: %s at most is the planning rule", mm(gap), mm(rules.BarSpan))
		}
		warned := map[int]bool{} // a window keeps two keepouts: its glass and its sill
		for _, keep := range a.Keepouts {
			switch {
			case keep.solid() && slices.ContainsFunc(bar.Parts, func(part []geom.Vec2) bool { corners := keep.Zone.Corners(); return geom.Overlap(part, corners[:]) }):
				// Under it: one standing where its top is would be in its way; one over it is far from its heat.
				if over := bar.Under - keep.To; over > -1e-6 && over < rules.OverRadiator-1e-6 {
					a.notePiece(Warning, "bar", p, rules.OverRadiator-over, "The bar counter is %s over %s: %s or more is wanted for its heat", mm(over), a.theOpening(cat, spec, keep.Opening), mm(rules.OverRadiator)).With = refOpening(keep.Opening)
				}
			case keep.Clear == catalog.ClearLight && !warned[keep.Opening] && collide(p.top(), []body{keep.body()}):
				warned[keep.Opening] = true
				a.notePiece(Warning, "bar", p, bar.Height-keep.From, "The bar counter rises %s over the sill of %s: its top runs into the window", mm(bar.Height-keep.From), a.theOpening(cat, spec, keep.Opening)).With = refOpening(keep.Opening)
			}
		}
	}
}

// behindChair is how far from its table the wall or the unit behind a chair is, and whether the chair
// faces the table at all.
func (a *Analysis) behindChair(d Dining, chair geom.Rect) (float64, bool) {
	facing, centre := chair.Dir.Left(), chair.Centre()
	local := centre.Sub(d.Table.Centre())
	across, side := geom.Vec2{X: local.Dot(d.Table.Dir), Y: local.Dot(d.Table.Dir.Left())}, geom.Vec2{X: facing.Dot(d.Table.Dir), Y: facing.Dot(d.Table.Dir.Left())}
	edge, ok := intoTable(d.Shape, d.Table.Length/2, d.Table.Depth/2, across, side)
	if !ok {
		return 0, false
	}
	behind, _ := a.ray(centre, facing.Scale(-1), -1)
	return edge + behind, true
}

// intoTable is how far a point outside a table or on its edge, in its frame, is from the edge along a
// direction, and whether that way leads to it.
func intoTable(shape string, halfWidth, halfDepth float64, from, dir geom.Vec2) (float64, bool) {
	if shape == catalog.ShapeRectangle {
		enter, leave := math.Inf(-1), math.Inf(1)
		for _, axis := range [][3]float64{{from.X, dir.X, halfWidth}, {from.Y, dir.Y, halfDepth}} {
			at, step, half := axis[0], axis[1], axis[2]
			if math.Abs(step) < 1e-9 {
				if math.Abs(at) > half {
					return 0, false
				}
				continue
			}
			t0, t1 := (-half-at)/step, (half-at)/step
			enter, leave = math.Max(enter, math.Min(t0, t1)), math.Min(leave, math.Max(t0, t1))
		}
		return enter, enter <= leave && enter > -1e-6
	}
	// An ellipse: the nearer of the two points where the line meets it.
	p, d := geom.Vec2{X: from.X / halfWidth, Y: from.Y / halfDepth}, geom.Vec2{X: dir.X / halfWidth, Y: dir.Y / halfDepth}
	qa, qb, qc := d.Dot(d), p.Dot(d), p.Dot(p)-1
	root := qb*qb - qa*qc
	if root < 0 {
		return 0, false
	}
	t := (-qb - math.Sqrt(root)) / qa
	return t, t > -1e-6
}
