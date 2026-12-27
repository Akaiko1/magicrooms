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

// Wall is a wall of the room: from A to B along the outline, Normal pointing into the room.
type Wall struct {
	Index        int       `json:"index"`
	Name         string    `json:"name"`
	A, B         geom.Vec2 `json:"-"`
	Dir, Normal  geom.Vec2 `json:"-"`
	Length       float64   `json:"length"`
	PrevConvex90 bool      `json:"prev_square"` // the corner at A is an inner right angle (a run can turn there)
	NextConvex90 bool      `json:"next_square"` // the corner at B is
}

// minWall is the shortest wall a shape of rooms.yaml may make: shorter ones would be slivers no opening fits. How short one
// of a shape of its own may be is the catalog's (catalog.Free).
const minWall = 0.2

// Outline is the room's floor outline, counter-clockwise from the bottom-left corner. The shapes' own
// geometry is here; their sizes are the catalog's. A room of a shape of its own has its corners in the plan.
func Outline(room Room) geom.Polygon {
	if room.Shape == catalog.ShapeCustom {
		return room.Outline
	}
	w, d := room.Sizes["width"], room.Sizes["depth"]
	cw, cd, off := room.Sizes["cut_width"], room.Sizes["cut_depth"], room.Sizes["cut_offset"]
	switch room.Shape {
	case "l_shape":
		return geom.Polygon{pt(0, 0), pt(w, 0), pt(w, d-cd), pt(w-cw, d-cd), pt(w-cw, d), pt(0, d)}
	case "niche":
		return geom.Polygon{pt(0, 0), pt(w, 0), pt(w, d), pt(off+cw, d), pt(off+cw, d+cd), pt(off, d+cd), pt(off, d), pt(0, d)}
	case "chamfer":
		return geom.Polygon{pt(0, 0), pt(w, 0), pt(w, d-cw), pt(w-cw, d), pt(0, d)}
	default:
		return geom.Polygon{pt(0, 0), pt(w, 0), pt(w, d), pt(0, d)}
	}
}

func pt(x, y float64) geom.Vec2 { return geom.Vec2{X: x, Y: y} }

// checkShape says whether a room is of a shape of its space, in sizes or with corners that one takes.
func (room Room) checkShape(cat *catalog.Catalog, space catalog.Space) error {
	shape, ok := space.Shape(room.Shape)
	if !ok {
		return fmt.Errorf("room.shape %q is not a shape of %s", room.Shape, catalog.RoomsFile)
	}
	for _, key := range shape.Params.Keys {
		param, value := shape.Params.Values[key], room.Sizes[key]
		if !(value >= param.Min-1e-9 && value <= param.Max+1e-9) {
			return fmt.Errorf("room.sizes.%s is %g: from %g to %g", key, value, param.Min, param.Max)
		}
	}
	for key := range room.Sizes {
		if !slices.Contains(shape.Params.Keys, key) {
			return fmt.Errorf("room.sizes.%s: the shape %s takes %s", key, shape.ID, cmp.Or(strings.Join(shape.Params.Keys, ", "), "an outline"))
		}
	}
	if shape.Free != nil {
		return checkCorners(*shape.Free, room.Outline)
	}
	if len(room.Outline) > 0 {
		return fmt.Errorf("room.outline: a shape %s has it, a %s has sizes", catalog.ShapeCustom, shape.ID)
	}
	return checkWalls(room)
}

// checkWalls says whether the sizes make walls: every one at least minWall long.
func checkWalls(room Room) error {
	outline := Outline(room)
	for i := range outline {
		if length := outline[i].Dist(outline[(i+1)%len(outline)]); length < minWall-1e-9 {
			return fmt.Errorf("room.sizes: wall %s would be %.2f m; keep every wall at least %.1f m (a cut-out smaller than the room)", WallName(i), length, minWall)
		}
	}
	return nil
}

// closed says whether the walls go round a room: none meets another but at the corner they share.
func closed(walls []Wall) bool {
	for i, one := range walls {
		for j, other := range walls[:i] {
			if near := i-j == 1 || i-j == len(walls)-1; !near && geom.SegmentsMeet(one.A, one.B, other.A, other.B) {
				return false
			}
		}
	}
	return true
}

// Walls are the room's walls in order.
func Walls(room Room) []Wall {
	outline := Outline(room)
	walls := make([]Wall, len(outline))
	for i := range outline {
		a, b := outline[i], outline[(i+1)%len(outline)]
		dir := b.Sub(a).Unit()
		walls[i] = Wall{Index: i, Name: WallName(i), A: a, B: b, Dir: dir, Normal: dir.Left(), Length: a.Dist(b)}
	}
	for i := range walls {
		next := walls[(i+1)%len(walls)]
		rightAngle := math.Abs(walls[i].Dir.Dot(next.Dir)) < 1e-6 && walls[i].Dir.Cross(next.Dir) > 0
		walls[i].NextConvex90 = rightAngle
		walls[(i+1)%len(walls)].PrevConvex90 = rightAngle
	}
	return walls
}

// straightWall is a wall with those that go straight on from it, its corners there none of the room's: from the wall first to
// the wall last, with so much of them before it and after it.
type straightWall struct {
	first, last   int
	before, after float64
}

func (a *Analysis) straight(wall int) straightWall {
	n := len(a.Walls)
	s := straightWall{first: wall, last: wall}
	on := func(i, j int) bool { return a.Walls[i].Dir.Dot(a.Walls[j].Dir) > 1-1e-9 }
	for i := (wall + n - 1) % n; i != wall && on(i, s.first); i = (i + n - 1) % n {
		s.first, s.before = i, s.before+a.Walls[i].Length
	}
	for i := (wall + 1) % n; i != s.first && on(s.last, i); i = (i + 1) % n {
		s.last, s.after = i, s.after+a.Walls[i].Length
	}
	return s
}

// At is the point of a wall at s along it and t into the room.
func (w Wall) At(s, t float64) geom.Vec2 { return wallLine(w).At(s, t) }

// turns are the ways a thing in the open may stand in line with the walls, degrees: along x, across it, and along and across
// each wall that goes another way.
func (a *Analysis) turns() []float64 {
	out := []float64{0, 90}
	for _, wall := range a.Walls {
		angle := math.Mod(wall.Dir.Angle()+360, 90)
		if !slices.ContainsFunc(out, func(had float64) bool {
			off := math.Abs(math.Mod(had, 90) - angle)
			return math.Min(off, 90-off) < 0.5
		}) {
			out = append(out, angle, angle+90)
		}
	}
	return out
}

// seen says whether two walls that face one another have the room between them, seen from the middle of the stretch they
// share, and share one.
func (a *Analysis) seen(wall, other Wall) bool {
	from, to := wall.Dir.Dot(other.B.Sub(wall.A)), wall.Dir.Dot(other.A.Sub(wall.A))
	lo, hi := math.Max(0, from), math.Min(wall.Length, to)
	if lo >= hi {
		return false
	}
	near := wall.At((lo+hi)/2, 0)
	far := near.Add(wall.Normal.Scale(other.A.Sub(wall.A).Dot(wall.Normal)))
	return !slices.ContainsFunc(a.Walls, func(w Wall) bool {
		return w.Index != wall.Index && w.Index != other.Index && geom.SegmentsCross(near, far, w.A, w.B)
	})
}
