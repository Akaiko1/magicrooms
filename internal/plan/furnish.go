package plan

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/Akaiko1/magicrooms/internal/catalog"
	"github.com/Akaiko1/magicrooms/internal/geom"
)

// How Arrange looks for places in a room of furniture: it keeps so many part-furnished rooms from one thing to the next,
// and weighs a thing left out against the planning rules broken for it (Analysis.Score, 10 for a warning), a later choice
// of a thing, and each metre off where it would best be.
const (
	furnishKept  = 24
	leftOut      = 45.0
	laterChoice  = 3.0
	offBestMetre = 1.5
)

// furnished is a room part-furnished: its items, which of them the lines of spaces.yaml have named, what was left out,
// and how good it is (less is better).
type furnished struct {
	items []Item
	named map[string]int
	out   []string
	cost  float64 // of the choices and places; score adds the rules broken
	score float64
}

// spot is a place for a thing, and how far it is from where it would best be, metres.
type spot struct {
	item Item
	off  float64
}

// furnishRoom puts into a room of furniture what its space names (spaces.yaml, furnish), one thing after another, each
// where the rules are broken least, and says what found no place.
func furnishRoom(cat *catalog.Catalog, spec *Spec) []string {
	space, _ := cat.Space(spec.Space)
	kept := []furnished{{named: map[string]int{}}}
	trial := spec.Clone()
	trial.Runs = nil
	for _, line := range space.Furnish {
		var next []furnished
		for _, room := range kept {
			trial.Items = room.items
			a := Analyse(cat, trial)
			first, _ := cat.Appliance(ItemPiece, line.Things[0].ID)
			without := room
			without.cost += leftOut
			without.score = without.cost + a.Score()
			without.out = append(slices.Clone(room.out), "No room for the "+lower(first.Name)+": left out")
			next = append(next, without)
			for choice, sized := range line.Things {
				item := Item{Kind: ItemPiece, Model: sized.ID, Width: sized.Width, Depth: sized.Depth, Height: sized.Height}
				for _, at := range a.spots(cat, trial, line, item, room.named) {
					if !a.holds(cat, trial, at.item) {
						continue
					}
					with := furnished{items: append(slices.Clone(room.items), at.item), named: room.named, out: room.out,
						cost: room.cost + laterChoice*float64(choice) + offBestMetre*at.off}
					trial.Items = with.items
					tried := Analyse(cat, trial)
					if tried.errors() > a.errors() { // what is wrong with the room itself stays so, furnished or not
						continue
					}
					with.score = with.cost + tried.Score()
					if line.As != "" {
						with.named = map[string]int{line.As: len(room.items)}
						for name, item := range room.named {
							with.named[name] = item
						}
					}
					next = append(next, with)
				}
			}
			trial.Items = room.items
		}
		slices.SortStableFunc(next, func(x, y furnished) int { return cmp.Compare(x.score, y.score) })
		kept = next[:min(len(next), furnishKept)]
	}
	spec.Runs, spec.Items, spec.Edited = nil, kept[0].items, false
	return kept[0].out
}

// spots are the places a line of spaces.yaml may put a thing (item, wherever it says it is) in the room as it is
// (furnish: at); over nothing in particular, it hangs over what is lower along a wall. Whether it can stand there is
// Analyse's to say.
func (a *Analysis) spots(cat *catalog.Catalog, spec *Spec, line catalog.Furnish, item Item, named map[string]int) []spot {
	made := Furniture(cat, item)
	deep := boxDepth(made)
	place := func(on Line, s, t, off float64) spot {
		at := item
		middle := on.At(s, t)
		at.X, at.Y, at.Angle = middle.X, middle.Y, on.Dir.Angle()
		return spot{at, off}
	}
	var out []spot
	if line.To == "" {
		for _, wall := range a.Walls {
			on, beside := wallLine(wall), 0.0
			if made.Clear != nil {
				beside = made.Clear.Beside
			}
			for _, free := range a.freeAt(cat, spec, on, wall.Length, made, line.At == "over") {
				last := math.Inf(-1)
				places := []float64{free.Lo, free.Lo + beside, wall.Length/2 - made.Width/2, (free.Lo+free.Hi)/2 - made.Width/2, free.Hi - beside - made.Width, free.Hi - made.Width}
				slices.Sort(places)
				for _, s := range places {
					if s < free.Lo-1e-9 || s+made.Width > free.Hi+1e-9 || s-last < 0.01 {
						continue
					}
					last = s
					off := math.Abs(s + made.Width/2 - wall.Length/2)
					if line.At == "corner" {
						off = math.Min(s, wall.Length-s-made.Width)
					}
					out = append(out, place(on, s+made.Width/2, deep/2, off))
				}
			}
		}
		return out
	}
	index, ok := named[line.To]
	if !ok { // it was left out: so is what goes by it
		return nil
	}
	to := a.Pieces[slices.IndexFunc(a.Pieces, func(s Stood) bool { return s.Item == index })]
	by, middle := to.line(), to.Box.Length/2
	comes, front := to.front()
	seat := (comes.Lo + comes.Hi) / 2
	switch line.At {
	case "beside":
		out = append(out, place(by, -made.Width/2, deep/2, 0), place(by, to.Box.Length+made.Width/2, deep/2, 0))
	case "before":
		out = append(out, place(by, seat, front+cmp.Or(line.Gap, beforeGap)+deep/2, 0))
	case "under":
		t := to.Box.Depth / 2
		if line.Gap > 0 {
			t = front + line.Gap - deep/2
		}
		out = append(out, place(by, seat, t, 0))
	case "over":
		if over := math.Max(made.Level, to.Z1+overGap); over > made.Level {
			if made.Limits == nil || made.Limits.Level == nil || !made.Limits.Level.Holds(over) {
				return nil // it does not hang so high
			}
			item.Level = over
		}
		out = append(out, place(by, middle, deep/2, 0))
	case "facing":
		seen, opposite := by.At(seat, 0), -1+1e-6
		if !slices.ContainsFunc(a.Walls, func(w Wall) bool { return w.Normal.Dot(by.Normal) <= opposite }) {
			opposite = -math.Cos(facingWithin * math.Pi / 180)
		}
		for _, wall := range a.Walls {
			towards := wall.Normal.Dot(by.Normal)
			if towards > opposite {
				continue
			}
			on := wallLine(wall)
			ahead := seen.Add(by.Normal.Scale(on.Origin.Sub(seen).Dot(wall.Normal) / towards)) // where it looks at the wall
			across := ahead.Sub(on.Origin).Dot(on.Dir)
			for _, free := range a.freeAt(cat, spec, on, wall.Length, made, false) {
				if free.Len() < made.Width-1e-9 {
					continue
				}
				s := math.Min(math.Max(across, free.Lo+made.Width/2), free.Hi-made.Width/2)
				out = append(out, place(on, s, deep/2, math.Abs(s-across)))
			}
		}
	}
	return out
}

const (
	// floorStep is how far apart the places on the open floor are that Place tries, floorAcross how many it tries one way
	// at most: in a very large room they are further apart. Of those that have room for the thing it weighs, the nearest
	// first, so many that they take no longer than floorWork pairs of things looked at, and floorWeighed at least.
	floorStep    = 0.20
	floorAcross  = 60
	floorWork    = 1e6
	floorWeighed = 100
	// facingWithin is how far from straight across a wall may be and still be the one a thing looks at (spots, facing),
	// degrees, in a room with no wall straight across from it.
	facingWithin = 60
)

// Place finds a place for the last item of a plan, a thing of furniture.yaml newly put in its room: one spaces.yaml has it
// at (furnish), or against a wall, and on the open floor with none of those; what lies flat goes there at once. Of the
// places it brings no error in, it takes the one where the rules are broken least, nearest to another item (near, -1 for
// none).
func Place(cat *catalog.Catalog, spec *Spec, near int) error {
	last := len(spec.Items) - 1
	if last < 0 || spec.Items[last].Kind != ItemPiece {
		return errors.New("the plan's last item is no thing of " + catalog.FurnitureFile)
	}
	item, trial := spec.Items[last], spec.Clone()
	trial.Items = trial.Items[:last]
	a, made := Analyse(cat, trial), Furniture(cat, item)
	space, _ := cat.Space(spec.Space)
	var by *geom.Vec2
	if near >= 0 && near < last {
		by = &geom.Vec2{X: spec.Items[near].X, Y: spec.Items[near].Y}
	}
	lies := made.Stand == catalog.StandFlat
	covered := func(at Item) bool { // by another that lies there
		own := stand(cat, last, at).Parts[0]
		return lies && slices.ContainsFunc(a.Pieces, func(s Stood) bool { return s.Lies() && collide([]body{{own, 0, 1}}, []body{{s.Parts[0], 0, 1}}) })
	}
	wrong, before := a.errors(), a.Score()
	trial.Items = append(trial.Items, item)
	best, found := math.Inf(1), false
	// away is how far a place is from where the thing would best be: by the other item, where there is one.
	away := func(at spot) float64 {
		if by != nil {
			return by.Dist(pt(at.item.X, at.item.Y))
		}
		return at.off
	}
	try := func(places []spot, cost float64) {
		for _, at := range places {
			if !a.holds(cat, spec, at.item) {
				continue
			}
			trial.Items[last] = at.item
			tried := Analyse(cat, trial)
			if tried.errors() > wrong {
				continue
			}
			own := cost + tried.Score() - before + offBestMetre*away(at)
			if covered(at.item) {
				own += leftOut
			}
			if own < best-1e-9 {
				best, found, spec.Items[last] = own, true, at.item
			}
		}
	}
	asked := map[string]bool{}
	for _, line := range space.Furnish {
		key := fmt.Sprint(line.At, line.To, line.Gap)
		if asked[key] || !slices.ContainsFunc(line.Things, func(sized catalog.Sized) bool { return sized.ID == item.Model }) {
			continue
		}
		asked[key] = true
		if line.To == "" {
			try(a.spots(cat, spec, line, item, nil), 0)
			continue
		}
		for _, other := range space.Furnish {
			if other.As != line.To {
				continue
			}
			for _, to := range a.Pieces {
				cost := math.Inf(1)
				for _, sized := range other.Things {
					switch like, _ := cat.Appliance(ItemPiece, sized.ID); {
					case sized.ID == to.Made.ID:
						cost = 0
					case like.Class == to.Made.Class && like.Stand == to.Made.Stand: // by a corner sofa as by a sofa
						cost = math.Min(cost, laterChoice)
					}
				}
				if !math.IsInf(cost, 1) {
					try(a.spots(cat, spec, line, item, map[string]int{line.To: to.Item}), cost)
				}
			}
		}
	}
	if !lies {
		try(a.spots(cat, spec, catalog.Furnish{At: "wall"}, item, nil), laterChoice)
	}
	if !found && made.Stand == catalog.StandWall { // no wall is bare: over what stands there
		try(a.spots(cat, spec, catalog.Furnish{At: "over"}, item, nil), laterChoice)
	}
	if found && !covered(spec.Items[last]) { // on another rug it is only where the floor has no other place
		return nil
	}
	if made.Stand == catalog.StandWall {
		return fmt.Errorf("there is no room on the walls for the %s", lower(made.Name))
	}
	// Nothing it is put by, no wall: the open floor, up to where no place further off can be better. A thing the room is not
	// itself without (checkWants) is all that makes a plan better than it was.
	least := 0.0
	for _, check := range a.Checks {
		if check.Rule == ruleMissing {
			least -= check.weight()
		}
	}
	weighed, most := 0, max(floorWeighed, floorWork/(last+1)/(last+1))
	turns := a.turns()
	if made.Shape == catalog.ShapeRound { // the same whichever way it is turned
		turns = turns[:1]
	}
	for _, at := range a.floor(item, away) {
		if weighed >= most || least+offBestMetre*away(at) >= best {
			break
		}
		for _, turn := range turns {
			at.item.Angle = math.Mod(item.Angle+turn, 360)
			if a.holds(cat, spec, at.item) {
				weighed++
				try([]spot{at}, 0)
			}
		}
	}
	if !found {
		return fmt.Errorf("there is no room on the floor for the %s", lower(made.Name))
	}
	return nil
}

// floor are the places in a room a thing's middle may be at, on a grid about the room's middle, the nearest first (away).
func (a *Analysis) floor(item Item, away func(spot) float64) []spot {
	var lo, hi geom.Vec2
	lo.X, hi.X = geom.Extent(a.Outline, geom.Vec2{X: 1})
	lo.Y, hi.Y = geom.Extent(a.Outline, geom.Vec2{Y: 1})
	middle, step := lo.Add(hi).Scale(0.5), math.Max(floorStep, math.Max(hi.X-lo.X, hi.Y-lo.Y)/floorAcross)
	across, deep := int((middle.X-lo.X)/step), int((middle.Y-lo.Y)/step)
	var places []spot
	for i := -across; i <= across; i++ {
		for k := -deep; k <= deep; k++ {
			at := middle.Add(pt(float64(i)*step, float64(k)*step))
			if a.Outline.Contains(at) {
				item.X, item.Y = at.X, at.Y
				places = append(places, spot{item, at.Dist(middle)})
			}
		}
	}
	slices.SortStableFunc(places, func(x, y spot) int { return cmp.Compare(away(x), away(y)) })
	return places
}

// How far before a thing another is put when spaces.yaml does not say, and how far above it what hangs over it is.
const (
	beforeGap = 0.40
	overGap   = 0.10
)

// freeAt are the stretches of a wall with nothing before it as far out as a thing is deep: no other furniture, no riser and
// nothing an opening keeps clear, but the light of a window a lower thing leaves alone, under it either where it hangs;
// over lets it hang wherever it may, over what ends below it (furniture, a radiator) and over a door (letsThing). For what
// hangs there is wall to hang it on (Holes, as hung has it).
func (a *Analysis) freeAt(cat *catalog.Catalog, spec *Spec, on Line, length float64, made catalog.Appliance, over bool) []geom.Interval {
	var cuts []geom.Interval
	from, to := 0.0, made.Level+made.Height
	if over {
		from = made.Level
	}
	cut := func(b body) {
		if !geom.Shares(from, to, b.z0, b.z1) {
			return
		}
		if at, ok := on.within(b.outline, 1e-6, boxDepth(made)-1e-6); ok {
			cuts = append(cuts, at)
		}
	}
	for _, p := range a.furniture {
		for _, b := range p.bodies(cat) {
			cut(b)
		}
	}
	for _, f := range a.Fixtures {
		cut(f.body()[0])
	}
	for _, keep := range a.Keepouts {
		if keep.Clear != catalog.ClearRecess && !(over && letsThing(spec, keep, made.Level)) {
			cut(keep.body())
		}
	}
	if made.Stand == catalog.StandWall {
		for _, hole := range Holes(cat, spec.Room, on.Wall, -1) {
			if geom.Shares(made.Level, to, hole.Sill, hole.Sill+hole.Height) {
				cuts = append(cuts, geom.Interval{Lo: hole.Offset, Hi: hole.Offset + hole.Width})
			}
		}
	}
	return geom.Subtract(geom.Interval{Hi: length}, append(cuts, a.wallsBefore(on, boxDepth(made))...))
}
