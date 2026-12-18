package plan

import (
	"fmt"
	"math"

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

// minWall is the shortest wall a shape may make: shorter ones would be slivers no opening fits.
const minWall = 0.2

// Outline is the room's floor outline, counter-clockwise from the bottom-left corner. The shapes' own
// geometry is here; their sizes are the catalog's.
func Outline(room Room) geom.Polygon {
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

// At is the point of a wall at s along it and t into the room.
func (w Wall) At(s, t float64) geom.Vec2 { return wallLine(w).At(s, t) }
