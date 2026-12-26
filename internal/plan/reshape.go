package plan

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/Akaiko1/magicrooms/internal/catalog"
	"github.com/Akaiko1/magicrooms/internal/geom"
)

// farthest is how far from 0 a corner of a room may be, metres: from much further away a step over the floor, or a millimetre,
// is lost in the rounding of its place.
const farthest = 10000.0

// checkCorners says whether the corners of a room of a shape of its own (catalog.Free) make walls the planner takes: as
// many as it may have, counter-clockwise, no wall too short, no corner too sharp, the room no larger than it may be. Walls
// that run into one another it leaves to Analyse.
func checkCorners(free catalog.Free, outline geom.Polygon) error {
	if n := len(outline); n < free.Corners[0] || n > free.Corners[1] {
		return fmt.Errorf("room.outline has %d corners: from %d to %d", n, free.Corners[0], free.Corners[1])
	}
	for i, p := range outline {
		if !(math.Abs(p.X) <= farthest && math.Abs(p.Y) <= farthest) {
			return fmt.Errorf("room.outline[%d]: a corner with x and y, no further from 0 than %g m", i, farthest)
		}
	}
	for _, axis := range []geom.Vec2{{X: 1}, {Y: 1}} {
		if lo, hi := geom.Extent(outline, axis); hi-lo > free.Across+1e-6 {
			return fmt.Errorf("room.outline: the room would be %.2f m across, %g m at most", hi-lo, free.Across)
		}
	}
	for i := range outline {
		if length := outline[i].Dist(outline[(i+1)%len(outline)]); length < free.Wall-1e-6 {
			return fmt.Errorf("room.outline: wall %s would be %s, %s at least", WallName(i), mm(length), mm(free.Wall))
		}
		if angle := CornerAngle(outline, i); angle < free.Angle-1e-6 || angle > 360-free.Angle+1e-6 {
			return fmt.Errorf("room.outline: the corner where wall %s starts would be of %.0f degrees, %g at least and as much under 360 at most", WallName(i), angle, free.Angle)
		}
	}
	if outline.Area() <= 0 {
		return fmt.Errorf("room.outline: the corners go round the room counter-clockwise")
	}
	return nil
}

// CornerAngle is the angle inside the room at the corner a wall starts from, degrees, over 180 where the room goes round it.
func CornerAngle(outline geom.Polygon, i int) float64 {
	n, at := len(outline), outline[i]
	next, prev := outline[(i+1)%n].Sub(at), outline[(i+n-1)%n].Sub(at)
	return math.Mod(math.Atan2(next.Cross(prev), next.Dot(prev))*180/math.Pi+360, 360)
}

// reshaped is a room whose walls went elsewhere: the walls it had, those it has, and which of those each it had is now,
// -1 for none.
type reshaped struct {
	was, now []Wall
	to       []int
}

// merged says whether a wall and another it had are one wall now.
func (r reshaped) merged(wall int) bool {
	return slices.ContainsFunc(r.was, func(w Wall) bool { return w.Index != wall && r.to[w.Index] == r.to[wall] })
}

// kept says whether a wall it had is as long as it was: what is at it stays where it is along it, a row an arrangement ended
// a hair past the corner too.
func (r reshaped) kept(wall int) bool {
	return !r.merged(wall) && math.Abs(r.now[r.to[wall]].Length-r.was[wall].Length) < 1e-6
}

// along is how far along the wall it is now a stretch of a wall it had starts: as far from the end it was nearer to, or,
// for what is part of the wall itself (fixed: an opening), from the end that stayed where it was; of two walls that are one
// now, beside where it was; in either case within the wall, where that is long enough.
func (r reshaped) along(wall int, from, length float64, fixed bool) float64 {
	was, now := r.was[wall], r.now[r.to[wall]]
	fromEnd := was.Length-from-length < from
	if fixed {
		stays := func(a, b geom.Vec2) bool { return a.Dist(b) < Touching }
		fromEnd = stays(was.B, now.B) && !stays(was.A, now.A)
	}
	at := from
	switch {
	case r.merged(wall):
		at = was.At(from+length/2, 0).Sub(now.A).Dot(now.Dir) - length/2
	case fromEnd:
		at += now.Length - was.Length
	}
	return math.Max(0, math.Min(at, now.Length-length))
}

// Refit is a plan whose room has other walls than it had (was), with everything at the walls as it was before: it goes with
// its wall. to says which wall each of those the room had is now, -1 for none; left out (nil), each is its own. An opening,
// a kitchen's units and what stands or hangs at a wall are at that wall still (reshaped.along), side by side as they were,
// as far off it and turned as it turned; in a room of furniture what stands free goes where the thing at a wall nearest to
// it went, and what stands on another with it. What no longer has a place there is refused where the plan would not hold it, else the checks say so.
func Refit(cat *catalog.Catalog, spec *Spec, was Room, to []int) error {
	before := spec.Clone()
	before.Room = was
	if err := before.Check(cat); err != nil {
		return fmt.Errorf("the room as it was: %w", err)
	}
	space, _ := cat.Space(spec.Space)
	if err := spec.Room.checkShape(cat, space); err != nil {
		return err
	}
	a := Analyse(cat, before)
	r := reshaped{was: a.Walls, now: Walls(spec.Room), to: to}
	if to == nil {
		for i := range r.was {
			r.to = append(r.to, i)
		}
	}
	if len(r.to) != len(r.was) || slices.ContainsFunc(r.to, func(wall int) bool { return wall < -1 || wall >= len(r.now) }) {
		return fmt.Errorf("to: which of the walls 0 to %d each of the %d the room had is now, -1 for none", len(r.now)-1, len(r.was))
	}
	spec.Room.Openings = slices.Clone(was.Openings)
	inWalls := make([]atWall, len(was.Openings))
	for i, o := range was.Openings {
		wall, name := r.to[o.Wall], strings.ToLower(o.Named(cat))
		if wall < 0 {
			return fmt.Errorf("wall %s would go, and the %s with it: move that first", WallName(o.Wall), name)
		}
		if length := r.now[wall].Length; o.Width > length+1e-6 {
			return fmt.Errorf("wall %s would be %s, too short for its %s", WallName(wall), mm(length), name)
		}
		inWalls[i] = atWall{o.Wall, geom.Interval{Lo: o.Offset, Hi: o.Offset + o.Width}}
	}
	places, tight := r.goes(inWalls, true)
	for wall, takes := range tight {
		if takes > 0 {
			return fmt.Errorf("wall %s would be %s, too short for what is in it: %s side by side", WallName(wall), mm(r.now[wall].Length), mm(takes))
		}
	}
	for i := range spec.Room.Openings {
		o := &spec.Room.Openings[i]
		o.Offset, o.Wall = places[i], r.to[o.Wall]
	}
	var runs []*Run
	var rows []atWall
	for i := range spec.Runs {
		run := &spec.Runs[i]
		if run.Wall < 0 || len(run.Modules) == 0 {
			continue
		}
		if r.to[run.Wall] < 0 {
			return fmt.Errorf("wall %s would go, and the units at it with it: move them first", WallName(run.Wall))
		}
		at := geom.Interval{Lo: math.Inf(1), Hi: math.Inf(-1)}
		for _, m := range run.Modules {
			at.Lo, at.Hi = math.Min(at.Lo, m.At), math.Max(at.Hi, m.At+m.Width)
		}
		runs, rows = append(runs, run), append(rows, atWall{run.Wall, at})
	}
	starts, _ := r.goes(rows, false)
	for i, run := range runs {
		for k := range run.Modules {
			run.Modules[k].At += starts[i] - rows[i].at.Lo
		}
		run.Wall = r.to[run.Wall]
	}
	if !spec.kitchen() {
		a.carry(spec, r)
	}
	return spec.Check(cat)
}

// atWall is the stretch of a wall something is at.
type atWall struct {
	wall int
	at   geom.Interval
}

// group is what goes along a wall as one: things, by their places in a list, and the stretch they take together, where it
// is and where it goes to; order is its place among the others at that wall.
type group struct {
	things    []int
	at        geom.Interval
	to, order float64
}

// together are the things at a wall by those that go along it as one: side by side, a bed and its bedside tables, or one
// over another, a mirror and its chest, a window in its recess. They come in their order along the wall.
func together(things []atWall, wall int) (groups []*group) {
	var order []int
	for i, thing := range things {
		if thing.wall == wall {
			order = append(order, i)
		}
	}
	slices.SortStableFunc(order, func(i, j int) int { return cmp.Compare(things[i].at.Lo, things[j].at.Lo) })
	for _, i := range order {
		at := things[i].at
		if last := len(groups) - 1; last < 0 || at.Lo > groups[last].at.Hi+Touching+1e-6 {
			groups = append(groups, &group{at: at})
		}
		g := groups[len(groups)-1]
		g.things, g.at.Hi = append(g.things, i), math.Max(g.at.Hi, at.Hi)
	}
	return groups
}

// goes is how far along its wall each thing at a wall starts once that is the wall it is now: where it was at one as long as
// it was (kept), else as along says (fixed: it is part of the wall), what goes as one (together) as far from one another as
// it was, the groups in the order they were in, none in another where the wall has room for them side by side. tight is how much of a wall they take where it has not, 0 where
// it has: each is where it would be on its own there. The page says of the openings of a wall whether they fit
// (outline.js, hindered).
func (r reshaped) goes(things []atWall, fixed bool) (starts, tight []float64) {
	starts, tight = make([]float64, len(things)), make([]float64, len(r.now))
	rows := make([][]*group, len(r.now))
	for wall, now := range r.to {
		if now < 0 {
			continue
		}
		if r.kept(wall) {
			for i, thing := range things {
				if thing.wall == wall {
					starts[i] = thing.at.Lo
				}
			}
			continue
		}
		for _, g := range together(things, wall) {
			g.to, g.order = r.along(wall, g.at.Lo, g.at.Len(), fixed), g.at.Lo
			if r.merged(wall) { // among those of the other as they were in the room
				g.order = r.was[wall].At(g.at.Lo+g.at.Len()/2, 0).Dot(r.now[now].Dir)
			}
			for _, i := range g.things {
				if g.at.Len() > r.now[now].Length { // they do not go there side by side: each by itself
					starts[i] = r.along(wall, things[i].at.Lo, things[i].at.Len(), fixed)
				} else {
					starts[i] = things[i].at.Lo + (g.to - g.at.Lo)
				}
			}
			rows[now] = append(rows[now], g)
		}
	}
	for now, row := range rows {
		takes := 0.0
		for _, g := range row {
			takes += g.at.Len()
		}
		if takes > r.now[now].Length+1e-6 {
			tight[now] = takes
			continue
		}
		slices.SortStableFunc(row, func(x, y *group) int { return cmp.Compare(x.order, y.order) })
		from := 0.0
		for _, g := range row { // each past the one before it, then before the one after it
			g.to = math.Max(g.to, from)
			from = g.to + g.at.Len()
		}
		upTo := r.now[now].Length
		for _, g := range slices.Backward(row) {
			g.to = math.Max(0, math.Min(g.to, upTo-g.at.Len()))
			upTo = g.to
			for _, i := range g.things {
				starts[i] = things[i].at.Lo + (g.to - g.at.Lo)
			}
		}
	}
	return starts, tight
}

// carry takes the furniture of a plan along with the walls of its room (Refit), a being the plan as it was.
func (a *Analysis) carry(spec *Spec, r reshaped) {
	moved, turned, middles := map[int]geom.Vec2{}, map[int]float64{}, map[int]geom.Vec2{}
	var there []Stood
	var at []atWall
	for _, s := range a.Pieces {
		if wall, from, ok := a.StandsAt(s); ok && r.to[wall.Index] >= 0 {
			there, at = append(there, s), append(at, atWall{wall.Index, geom.Interval{Lo: from, Hi: from + s.Box.Length}})
		}
	}
	starts, _ := r.goes(at, false)
	for i, s := range there {
		wall, now, middle := r.was[at[i].wall], r.now[r.to[at[i].wall]], s.Box.Centre()
		middles[s.Item] = middle
		moved[s.Item] = now.At(starts[i]+s.Box.Length/2, middle.Sub(wall.A).Dot(wall.Normal)).Sub(middle)
		if turn := now.Dir.Angle() - wall.Dir.Angle(); math.Abs(turn) > 1e-6 {
			turned[s.Item] = turn
		}
	}
	follow := func(at geom.Vec2) geom.Vec2 {
		near, by := math.Inf(1), geom.Vec2{}
		for item := range spec.Items { // in their order: the first of two as near
			if middle, ok := middles[item]; ok && middle.Dist(at) < near-1e-9 {
				near, by = middle.Dist(at), moved[item]
			}
		}
		return by
	}
	on := map[int]int{}
	for _, small := range a.Smalls {
		if small.On != nil && small.On.Item >= 0 {
			on[small.Item] = small.On.Item
		}
	}
	for i := range spec.Items {
		if _, ok := moved[i]; !ok && spec.Items[i].Kind != ItemSmall {
			moved[i] = follow(pt(spec.Items[i].X, spec.Items[i].Y))
		}
	}
	for i := range spec.Items {
		item := &spec.Items[i]
		by, own := moved[i], i
		if under, stands := on[i]; stands { // round the middle of what it stands on, as that turns
			own, by = under, moved[under]
			if turn, ok := turned[under]; ok {
				middle := middles[under]
				rel, way := pt(item.X, item.Y).Sub(middle), geom.FromAngle(turn)
				by = by.Add(way.Scale(rel.X).Add(way.Left().Scale(rel.Y)).Sub(rel))
			}
		}
		item.X, item.Y = item.X+by.X, item.Y+by.Y
		if turn := turned[own]; turn != 0 {
			item.Angle = math.Mod(item.Angle+turn+360, 360)
		}
	}
}
