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

// furnish places the plan's items.
func (a *Analysis) furnish(cat *catalog.Catalog, spec *Spec) {
	for i, item := range spec.Items {
		piece := Furniture(cat, item)
		floor := itemRect(piece, item)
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
			rects[c] = SeatRect(cat, floor, seat)
		}
		a.Dining = append(a.Dining, Dining{Table: floor, Shape: piece.Shape, Chairs: rects, Item: i})
	}
}

// SeatRect is the floor a chair takes where a seat puts it at a table, from its back (Depth 0) to its front.
func SeatRect(cat *catalog.Catalog, table geom.Rect, seat Seat) geom.Rect {
	chair := cat.Kitchen.Chair
	along, side := table.Dir, table.Dir.Left()
	centre := table.Centre().Add(along.Scale(seat.X)).Add(side.Scale(seat.Y))
	turn := geom.FromAngle(seat.Facing)
	facing := along.Scale(turn.X).Add(side.Scale(turn.Y))
	dir := facing.Left().Scale(-1)
	back := centre.Sub(facing.Scale(chair.Depth / 2))
	return geom.Rect{Origin: back.Sub(dir.Scale(chair.Width / 2)), Dir: dir, Length: chair.Width, Depth: chair.Depth}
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

// CheckSeats says which of the catalog's tables comes with chairs that would stand in one another, if one does.
func CheckSeats(cat *catalog.Catalog) error {
	for i, table := range cat.Appliances.Values[catalog.KindDining].Options {
		floor, seats := itemRect(table, Item{}), DefaultSeats(cat, table)
		for k, seat := range seats {
			if slices.ContainsFunc(seats[:k], func(other Seat) bool {
				return geom.RectsOverlap(SeatRect(cat, floor, seat), SeatRect(cat, floor, other))
			}) {
				return fmt.Errorf("%s: appliances.%s.options[%d].seats: %s has no room round it for %d chairs", catalog.AppliancesFile, catalog.KindDining, i, table.ID, table.Seats)
			}
		}
	}
	return nil
}

// piece is a piece of furniture that takes its own floor: a table, one of its chairs, a bench's seat.
type piece struct {
	name        string
	rect        geom.Rect
	oval        bool // its outline is the ellipse in rect: a round table's too
	height      float64
	item, chair int // chair is -1 but for a chair
}

// outline is the floor the piece takes, less a margin all round.
func (p piece) outline(margin float64) []geom.Vec2 {
	rect := p.rect.Grow(-margin)
	if p.oval {
		return rect.Ellipse()
	}
	corners := rect.Corners()
	return corners[:]
}

// bodies are what the piece takes of the room: all its height, a table its top and, in from its edge, the
// room its legs stand round.
func (p piece) bodies(cat *catalog.Catalog) []body {
	if p.name != "table" {
		return []body{{p.outline(0), 0, p.height}}
	}
	table := cat.Kitchen.Table
	return []body{{p.outline(0), p.height - table.Top, p.height}, {p.outline(table.Under), 0, p.height - table.Top}}
}

// pieces are the furniture of the plan in the order of its items.
func (a *Analysis) pieces(cat *catalog.Catalog, spec *Spec) []piece {
	var out []piece
	for _, d := range a.Dining {
		height := Furniture(cat, spec.Items[d.Item]).Height
		out = append(out, piece{"table", d.Table, d.Shape != catalog.ShapeRectangle, height, d.Item, -1})
		for c, chair := range d.Chairs {
			out = append(out, piece{"chair", chair, false, cat.Kitchen.Chair.Back, d.Item, c})
		}
	}
	for _, bench := range a.Benches {
		height := Furniture(cat, spec.Items[bench.Item]).Height
		for _, seat := range bench.Seats {
			out = append(out, piece{"bench", seat, false, height, bench.Item, -1})
		}
	}
	slices.SortStableFunc(out, func(x, y piece) int { return cmp.Compare(x.item, y.item) })
	return out
}

// clash says whether two pieces of furniture stand in one place. A table's top may reach over a bench's
// seat, its own chairs may stand under it as far as their middles.
func clash(cat *catalog.Catalog, one, other piece) bool {
	if one.chair < 0 {
		one, other = other, one
	}
	if one.item == other.item && other.chair < 0 {
		return one.chair >= 0 && onTop(other, one.rect.Centre())
	}
	for _, pair := range [][2]*piece{{&one, &other}, {&other, &one}} {
		if pair[0].name == "bench" && pair[1].name == "table" {
			pair[0].rect.Depth -= cat.Kitchen.Bench.TableOver
		}
	}
	return collide(one.bodies(cat), other.bodies(cat))
}

// onTop says whether a point of the floor is under a table's top, off its edge.
func onTop(table piece, point geom.Vec2) bool {
	local := point.Sub(table.rect.Centre())
	x, y := 2*local.Dot(table.rect.Dir)/table.rect.Length, 2*local.Dot(table.rect.Dir.Left())/table.rect.Depth
	if table.oval {
		return math.Hypot(x, y) < 1-1e-6
	}
	return math.Max(math.Abs(x), math.Abs(y)) < 1-1e-6
}

// checkFurniture: every piece in the room, off the units, what the openings keep clear and the other pieces,
// and with room behind each chair to pull it out and sit. One error names a piece, the first that holds.
func (a *Analysis) checkFurniture(cat *catalog.Catalog, spec *Spec) {
	add := func(severity string, p piece, excess float64, format string, args ...any) *Check {
		at := p.rect.Centre()
		if p.chair < 0 {
			// The mark goes on a corner: the middle is where the piece is picked up.
			at = p.rect.Corners()[2]
		}
		check := a.note(severity, "dining", excess, format, args...)
		check.Item, check.Chair, check.At = p.item, p.chair, &at
		return check
	}
	var units []body
	for _, placed := range a.units() {
		units = append(units, placed.bodies()...)
	}
	pieces := a.furniture
	wrong := make([]bool, len(pieces))
	for i, p := range pieces {
		what, count, own := "", 0, p.bodies(cat)
		switch {
		case !a.Outline.ContainsOutline(p.outline(InsideFurniture)):
			what = "outside the room"
		case collide(own, units):
			what = "on the units"
		default:
			if keep := a.blocks(own); keep != nil {
				what = "in the way of " + a.theOpening(cat, spec, keep.Opening)
			}
		}
		for j, other := range pieces[:i] {
			if !clash(cat, p, other) {
				continue
			}
			wrong[i], wrong[j] = true, true
			count++
			if what == "" {
				what = "on a " + other.name
			}
		}
		wrong[i] = wrong[i] || what != ""
		if what == "" {
			continue
		}
		// A bench's two seats are one thing to move.
		if p.name == "bench" && i > 0 && pieces[i-1].item == p.item && wrong[i-1] {
			a.Checks[len(a.Checks)-1].Count += max(1, count)
			continue
		}
		article := "The "
		if p.chair >= 0 {
			article = "A "
		}
		add(Error, p, 1, "%s%s stands %s", article, p.name, what).Count = max(1, count)
	}
	// The tightest chair of each table, of those that stand right.
	need, worst, tightest := cat.Kitchen.Rules.Seating, map[int]float64{}, map[int]piece{}
	for i, p := range pieces {
		if p.chair < 0 || wrong[i] {
			continue
		}
		table := a.Dining[slices.IndexFunc(a.Dining, func(d Dining) bool { return d.Item == p.item })]
		if behind, ok := a.behindChair(table, p.rect); ok && need-behind > worst[p.item]+1e-9 {
			worst[p.item], tightest[p.item] = need-behind, p
		}
	}
	for _, d := range a.Dining {
		if p, ok := tightest[d.Item]; ok {
			add(Warning, p, worst[d.Item], "Behind a chair: %s from the table to a wall or a unit, %s wanted to pull it out and sit", mm(need-worst[d.Item]), mm(need))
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
