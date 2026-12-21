package plan

import (
	"math"
	"slices"

	"github.com/Akaiko1/magicrooms/internal/catalog"
	"github.com/Akaiko1/magicrooms/internal/geom"
)

// A niche is a recess in a wall, an opening of a kind that is one (catalog.ClearRecess): from its offset along its wall
// as wide as it is, from its sill (its bottom) as high as it is, and so deep into the wall. A window, a radiator or the
// riser whose stretch and heights lie within one stands at its back (NicheOf); a tall unit or an appliance standing free
// that fits into one from the floor stands in it (setback). The room's outline and its walls stay as they are. The page
// does the same (edit.js: nicheFor, setback and sunk).

// Niche is a niche of the room as the plan reads it.
type Niche struct {
	Opening int     `json:"opening"` // its place in the plan's openings
	Wall    int     `json:"wall"`
	S0      float64 `json:"s0"` // along its wall
	S1      float64 `json:"s1"`
	Z0      float64 `json:"z0"` // its bottom
	Z1      float64 `json:"z1"` // its top
	Depth   float64 `json:"depth"`
	backs   []back  // what stands at its back: a radiator, the riser
}

// back is the stretch along its wall a thing at the back of a niche keeps what stands in the niche off: its own, with
// the clearance round it of one that keeps its body clear (a radiator: catalog.OpeningKind.Clearance; the riser keeps
// nothing); its heights,
// and how far out from that back it comes.
type back struct{ s0, s1, z0, z1, out float64 }

// NicheDepth is how deep a niche goes into its wall: its own depth, else its kind's.
func NicheDepth(cat *catalog.Catalog, o Opening) float64 {
	if o.Depth > 0 {
		return o.Depth
	}
	return cat.Openings[o.Kind].Depth
}

// Niches are the room's niches, in the order of its openings, each with what stands at its back.
func Niches(cat *catalog.Catalog, room Room) []Niche {
	out := []Niche{}
	for i, o := range room.Openings {
		if cat.Openings[o.Kind].Clear == catalog.ClearRecess {
			out = append(out, Niche{Opening: i, Wall: o.Wall, S0: o.Offset, S1: o.Offset + o.Width, Z0: o.Sill, Z1: o.Sill + o.Height, Depth: NicheDepth(cat, o)})
		}
	}
	for i, o := range room.Openings {
		clear := cat.Openings[o.Kind].Clear
		if clear != catalog.ClearBody && clear != catalog.ClearNone {
			continue
		}
		if at := slices.IndexFunc(out, func(n Niche) bool { return n.Opening == nicheOf(cat, room, out, i) }); at >= 0 {
			_, to := Stands(cat, o)
			z0, z1 := heights(cat, o, room.Height)
			side := 0.0
			if clear == catalog.ClearBody {
				side = cat.Openings[o.Kind].Clearance
			}
			out[at].backs = append(out[at].backs, back{o.Offset - side, o.Offset + o.Width + side, z0, z1, to})
		}
	}
	return out
}

// heights are how high an opening is in its wall: from its sill as high as it is, a riser (of no height) from the floor
// to the ceiling.
func heights(cat *catalog.Catalog, o Opening, ceiling float64) (float64, float64) {
	if cat.Openings[o.Kind].Height > 0 {
		return o.Sill, o.Sill + o.Height
	}
	return 0, ceiling
}

// NicheOf is the niche an opening of the room stands in, at its back (its place in the plan's openings): the first niche
// of its wall whose stretch and heights hold its own; -1 for none, and for a niche, a door or an arch, which stand in
// none.
func NicheOf(cat *catalog.Catalog, room Room, i int) int {
	return nicheOf(cat, room, Niches(cat, room), i)
}

// nicheOf is NicheOf among the room's niches.
func nicheOf(cat *catalog.Catalog, room Room, niches []Niche, i int) int {
	o := room.Openings[i]
	if clear := cat.Openings[o.Kind].Clear; clear == catalog.ClearRecess || clear == catalog.ClearPassage {
		return -1
	}
	z0, z1 := heights(cat, o, room.Height)
	for _, n := range niches {
		if n.Wall == o.Wall && n.S0 <= o.Offset+1e-6 && o.Offset+o.Width <= n.S1+1e-6 && n.Z0 <= z0+1e-6 && z1 <= n.Z1+1e-6 {
			return n.Opening
		}
	}
	return -1
}

// Recessed is how far behind its wall an opening stands: as deep as the niche it stands in goes, 0 in none.
func Recessed(cat *catalog.Catalog, room Room, i int) float64 {
	if n := NicheOf(cat, room, i); n >= 0 {
		return NicheDepth(cat, room.Openings[n])
	}
	return 0
}

// Holes are the openings that leave no wall at the face of a wall (its place in the walls), or at the back of a niche in
// it (its place in the openings; -1 for the face itself): those through it that stand in that niche, and at the face the
// niches.
func Holes(cat *catalog.Catalog, room Room, wall, niche int) []Opening {
	var out []Opening
	for i, o := range room.Openings {
		kind := cat.Openings[o.Kind]
		if o.Wall == wall && (kind.Through() || kind.Clear == catalog.ClearRecess && niche < 0) && NicheOf(cat, room, i) == niche {
			out = append(out, o)
		}
	}
	return out
}

// Walled says whether a wall's face (its place in the walls) is there to fix a thing to over a stretch of it between two
// heights: nowhere along the stretch do the holes in it there (Holes) take all of those heights between them, so a
// bracket under a counter before a window from its sill down still holds, and one before two niches, one over the
// other, that meet does not.
func Walled(cat *catalog.Catalog, room Room, wall int, s0, s1, z0, z1 float64) bool {
	holes := slices.DeleteFunc(Holes(cat, room, wall, -1), func(o Opening) bool { return !geom.Shares(s0, s1, o.Offset, o.Offset+o.Width) })
	cuts := []float64{s0, s1} // where along the stretch a hole begins or ends: between two, the same ones there
	for _, o := range holes {
		cuts = append(cuts, math.Min(math.Max(o.Offset, s0), s1), math.Min(math.Max(o.Offset+o.Width, s0), s1))
	}
	slices.Sort(cuts)
	for k := 1; k < len(cuts); k++ {
		middle := (cuts[k-1] + cuts[k]) / 2
		var there []geom.Interval
		for _, o := range holes {
			if o.Offset < middle && middle < o.Offset+o.Width {
				there = append(there, geom.Interval{Lo: o.Sill, Hi: o.Sill + o.Height})
			}
		}
		if cuts[k]-cuts[k-1] > 1e-6 && slices.ContainsFunc(merged(there), func(h geom.Interval) bool { return h.Lo <= z0+1e-6 && z1 <= h.Hi+1e-6 }) {
			return false
		}
	}
	return true
}

// setback is how far behind its line a unit on the floor stands for a niche it stands in (the niches of its wall): a
// tall unit or one standing free, not a corner unit of two walls, whose stretch lies within a niche from the floor as
// high as it or higher stands as deep in it as the niche is free there, before what stands at its back at its heights (a
// radiator, the riser) where it comes within the stretch that keeps it off (back: a radiator's with the clearance round
// it), but no further than its front (front, from the line) comes to the wall, so that its front is never hidden in the
// niche; 0 for any other. Standing back, it takes no floor of the room it would not take on the line.
func setback(niches []Niche, kind catalog.Module, s0, s1, z1, front float64) float64 {
	if kind.Row != catalog.RowTall && kind.Row != catalog.RowFree || kind.TwoWalls() {
		return 0
	}
	for _, n := range niches {
		if n.Z0 <= 1e-6 && n.S0 <= s0+1e-6 && s1 <= n.S1+1e-6 && z1 <= n.Z1+1e-6 {
			free := n.Depth
			for _, b := range n.backs {
				if geom.Shares(s0, s1, b.s0, b.s1) && geom.Shares(0, z1, b.z0, b.z1) {
					free = math.Min(free, n.Depth-b.out)
				}
			}
			return math.Max(0, math.Min(free, front))
		}
	}
	return 0
}

// recess is the floor a niche takes behind its wall.
func (n Niche) recess(walls []Wall) geom.Rect {
	return wallLine(walls[n.Wall]).Rect(n.S0, n.S1, -n.Depth, 0)
}
