package export

import (
	"cmp"
	"fmt"
	"html"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/Akaiko1/magicrooms/internal/catalog"
	"github.com/Akaiko1/magicrooms/internal/geom"
	"github.com/Akaiko1/magicrooms/internal/plan"
	"github.com/Akaiko1/magicrooms/internal/scene"
)

// drawingStyle makes a saved drawing readable on its own; its rules hold under the drawing's root class only,
// so a drawing inlined into the page styles nothing else, and the page restyles them under the same class. A class
// wins over an element's own attribute, so a variant of a class is a class too.
const drawingStyle = `<style>
.drawing .paper{fill:#fbfaf6}
.drawing .floor{fill:#f1ede4}
.drawing .wall{fill:#3a3734;fill-rule:evenodd}
.drawing .gap{fill:#fbfaf6}
.drawing .line{fill:none;stroke:#3a3734;stroke-width:8}
.drawing .line.ground{stroke-width:16}
.drawing .thin{fill:none;stroke:#3a3734;stroke-width:4}
.drawing .module{fill:#fbfaf6;stroke:#3a3734;stroke-width:8}
.drawing .module.tall{fill:#e6e0d4}
.drawing .module.free{fill:#ece8e0}
.drawing .upper{fill:none;stroke:#7a746c;stroke-width:6;stroke-dasharray:40 28}
.drawing .overhang{fill:none;stroke:#7a746c;stroke-width:6;stroke-dasharray:18 18}
.drawing .symbol{fill:none;stroke:#3a3734;stroke-width:6}
.drawing .count{font:600 62px 'IBM Plex Mono',ui-monospace,monospace;fill:#3a3734;text-anchor:middle;dominant-baseline:central;pointer-events:none}
.drawing .blind{stroke:#9a948a;stroke-width:4}
.drawing .table{fill:#f3ece0;stroke:#3a3734;stroke-width:8}
.drawing .small{fill:#fbfaf6;stroke:#3a3734;stroke-width:6}
.drawing .rug{fill:#e4dccd;stroke:#7a746c;stroke-width:6}
.drawing .piece-dark{fill:#a29d97;stroke:#3a3734;stroke-width:8}
.drawing .chair{fill:#fbfaf6;stroke:#3a3734;stroke-width:6}
.drawing .chair-back{fill:none;stroke:#3a3734;stroke-width:28;stroke-linecap:butt}
.drawing .dim{stroke:#6b665f;stroke-width:4;fill:none}
.drawing .dim-text{font:500 78px 'IBM Plex Mono',ui-monospace,monospace;fill:#4a4640;text-anchor:middle}
.drawing .dim-text.side{text-anchor:start}
.drawing .label{font:500 74px 'IBM Plex Sans',system-ui,sans-serif;fill:#3a3734;text-anchor:middle}
.drawing .size{font:500 70px 'IBM Plex Mono',ui-monospace,monospace;fill:#6b665f;text-anchor:middle}
.drawing .letter{font:600 120px 'IBM Plex Sans',system-ui,sans-serif;fill:#3a3734;text-anchor:middle;dominant-baseline:central}
.drawing .letter-ring{fill:#fbfaf6;stroke:#3a3734;stroke-width:6}
.drawing .triangle{fill:rgba(181,98,54,.07);stroke:#b56236;stroke-dasharray:36 22}
.drawing .triangle,.drawing .triangle-text{pointer-events:none}
.drawing .triangle-text{font:600 74px 'IBM Plex Mono',ui-monospace,monospace;fill:#9a4f29;text-anchor:middle}
.drawing .issue-warning{fill:#d8a237;stroke:#fbfaf6;stroke-width:10}
.drawing .issue-error{fill:#c8473a;stroke:#fbfaf6;stroke-width:10}
.drawing .way{fill:none;pointer-events:all}
.drawing .face{stroke:#3a3734;stroke-width:5;stroke-linejoin:round}
.drawing .title{font:600 110px 'IBM Plex Sans',system-ui,sans-serif;fill:#3a3734}
</style>`

// extent is how far elements of a drawing reach, in mm: nothing yet as it comes from none().
type extent struct{ minX, minY, maxX, maxY float64 }

func none() extent { return extent{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)} }

func (e *extent) grow(x, y float64) {
	e.minX, e.minY = math.Min(e.minX, x), math.Min(e.minY, y)
	e.maxX, e.maxY = math.Max(e.maxX, x), math.Max(e.maxY, y)
}

// box is the extent with a margin round it: x, y, width, height.
func (e extent) box(margin float64) (float64, float64, float64, float64) {
	return e.minX - margin, e.minY - margin, e.maxX - e.minX + 2*margin, e.maxY - e.minY + 2*margin
}

// svg collects a drawing: its elements in mm, y down the sheet, and how far they reach. asked is how far what a page
// shows only when asked to reaches (the plan's running rows), past the drawing's own extent: nil where nothing is so.
type svg struct {
	b strings.Builder
	extent
	asked *extent
}

func (s *svg) add(format string, args ...any) { fmt.Fprintf(&s.b, format, args...) }

// done is the drawing, its sheet the extent with a margin round it; with what is shown when asked, data-asked is the
// sheet that takes that in too.
func (s *svg) done(margin float64) string {
	x, y, w, h := s.box(margin)
	asked := ""
	if s.asked != nil && s.asked.minX <= s.asked.maxX {
		all := s.extent
		all.grow(s.asked.minX, s.asked.minY)
		all.grow(s.asked.maxX, s.asked.maxY)
		ax, ay, aw, ah := all.box(margin)
		asked = fmt.Sprintf(` data-asked="%.0f %.0f %.0f %.0f"`, ax, ay, aw, ah)
	}
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" class="drawing" viewBox="%.0f %.0f %.0f %.0f" width="%.0fmm" height="%.0fmm"%s>%s<rect class="paper" x="%.0f" y="%.0f" width="%.0f" height="%.0f"/>%s</svg>`,
		x, y, w, h, w/10, h/10, asked, drawingStyle, x, y, w, h, s.b.String())
}

// sheet maps plan metres to the sheet: mm, y flipped.
type sheet struct{ top float64 }

func (sh sheet) x(v geom.Vec2) float64 { return v.X * 1000 }
func (sh sheet) y(v geom.Vec2) float64 { return (sh.top - v.Y) * 1000 }
func (sh sheet) pt(v geom.Vec2) string { return fmt.Sprintf("%.1f,%.1f", sh.x(v), sh.y(v)) }

func (sh sheet) poly(points ...geom.Vec2) string {
	parts := make([]string, len(points))
	for i, p := range points {
		parts[i] = sh.pt(p)
	}
	return strings.Join(parts, " ")
}

// outer is the room's outline grown outwards by the walls' thickness, a corner so sharp that its two edges would meet
// further out than miter times that cut off square.
func outer(outline geom.Polygon, walls []plan.Wall, thick float64) geom.Polygon {
	const miter = 3
	var out geom.Polygon
	for i, corner := range outline {
		prev, next := walls[(i+len(walls)-1)%len(walls)], walls[i]
		p1, p2 := corner.Sub(prev.Normal.Scale(thick)), corner.Sub(next.Normal.Scale(thick))
		denominator := prev.Dir.Cross(next.Dir)
		if math.Abs(denominator) < 1e-9 {
			out = append(out, p2)
			continue
		}
		meet := p1.Add(prev.Dir.Scale(p2.Sub(p1).Cross(next.Dir) / denominator))
		if meet.Dist(corner) <= miter*thick {
			out = append(out, meet)
			continue
		}
		reach := math.Copysign(miter*thick, denominator) // on past an outer corner, back from an inner one
		out = append(out, p1.Add(prev.Dir.Scale(reach)), p2.Sub(next.Dir.Scale(reach)))
	}
	return out
}

// Plan is the plan drawing: walls with their openings, the runs, the wall cabinets dashed, the table, the
// work triangle, the walls' dimensions and the checks. Modules, items and openings are groups with data
// attributes the planner's page picks them by; for the page (page) it has the dimensions it shows at its asking
// too (dimensions).
func Plan(cat *catalog.Catalog, spec *plan.Spec, a *plan.Analysis, page bool) string {
	thick := cat.WallThickness
	walls := a.Walls
	shell := outer(a.Outline, walls, thick)
	sh := sheet{top: PlanTop(cat, a)}
	s := &svg{extent: none()}
	if page {
		asked := none()
		s.asked = &asked
	}
	for _, p := range shell {
		s.grow(sh.x(p), sh.y(p))
	}
	s.add(`<polygon class="floor" points="%s"/>`, sh.poly(a.Outline...))
	s.add(`<path class="wall" d="M%sZ M%sZ"/>`, strings.ReplaceAll(sh.poly(shell...), " ", " L"), strings.ReplaceAll(sh.poly(a.Outline...), " ", " L"))
	// The niches go first, what stands at their backs over them.
	var order []int
	for _, n := range plan.Niches(cat, spec.Room) {
		order = append(order, n.Opening)
	}
	for i, opening := range spec.Room.Openings {
		if clear := cat.Openings[opening.Kind].Clear; clear != catalog.ClearRecess && clear != catalog.ClearPlate { // a plate over all
			order = append(order, i)
		}
	}
	for _, i := range order {
		opening := spec.Room.Openings[i]
		kind, wall, back := cat.Openings[opening.Kind], walls[opening.Wall], plan.Recessed(cat, spec.Room, i)
		at := func(s, t float64) geom.Vec2 { return wall.At(s, t-back) } // at the back of a niche it stands in
		s0, s1 := opening.Offset, opening.Offset+opening.Width
		s.add(`<g class="opening %s" data-opening="%d"><title>%s, wall %s</title>`, opening.Kind, i, html.EscapeString(kind.Name), plan.WallName(opening.Wall))
		across := func(class string, t float64) {
			s.add(`<polyline class="%s" points="%s"/>`, class, sh.poly(at(s0, t), at(s1, t)))
		}
		if kind.Through() {
			s.add(`<polygon class="gap" points="%s"/>`, sh.poly(at(s0, 0.002), at(s1, 0.002), at(s1, -thick-0.002), at(s0, -thick-0.002)))
		}
		switch opening.Kind {
		case "niche":
			// Cut across, the wall goes round it, as thick as walls are; under the cut or over it, it is dashed.
			d := plan.NicheDepth(cat, opening)
			reach := []geom.Vec2{at(s0-thick, -d-thick), at(s1+thick, -d-thick)}
			if opening.Sill < cat.PlanCut && cat.PlanCut < opening.Sill+opening.Height {
				s.add(`<polygon class="wall" points="%s"/>`, sh.poly(at(s0-thick, -thick), reach[0], reach[1], at(s1+thick, -thick)))
				s.add(`<polygon class="floor" points="%s"/>`, sh.poly(at(s0, 0.002), at(s1, 0.002), at(s1, -d), at(s0, -d)))
			} else {
				s.add(`<polyline class="overhang" points="%s"/>`, sh.poly(at(s0, 0), at(s0, -d), at(s1, -d), at(s1, 0)))
				reach = []geom.Vec2{at(s0, -d), at(s1, -d)}
			}
			for _, p := range reach {
				s.grow(sh.x(p), sh.y(p))
			}
		case "window":
			for _, t := range []float64{0, -thick * 0.35, -thick * 0.65, -thick} {
				across("thin", t)
			}
		case "arch":
			// What is overhead is dashed, as the edge of an island's worktop.
			across("overhang", 0)
			across("overhang", -thick)
		case "door":
			on := func(v geom.Vec2) (float64, float64) { p := at(v.X, v.Y); return sh.x(p), sh.y(p) }
			s.add(`%s`, door(opening, thick, on))
			_, open, _ := opening.Leaf(thick)
			s.grow(on(open))
		case "radiator":
			corners := plan.Radiator(cat, wall, opening, back).Corners()
			s.add(`<polygon class="symbol" points="%s"/>`, sh.poly(corners[:]...))
		case "riser":
			c, r := plan.Riser(cat, wall, opening, back)
			s.add(`<circle class="symbol" cx="%.1f" cy="%.1f" r="%.0f"/>`, sh.x(c), sh.y(c), r*1000)
		}
		s.add(`</g>`)
	}
	named := func(class string) string { return html.EscapeString(cat.Class(class).Name) }
	pieces(s, sh, cat, a)
	for _, bench := range a.Benches {
		s.add(`<g class="item" data-item="%d"><title>%s</title>`, bench.Item, named("bench"))
		for _, seat := range bench.Seats {
			c := seat.Corners()
			s.add(`<polygon class="table" points="%s"/>`, sh.poly(c[:]...))
		}
		// The backs of the two seats meet in the corner: one bold line shows the way they face.
		one, two := bench.Seats[0].Corners(), bench.Seats[1].Corners()
		s.add(`<polyline class="chair-back" points="%s"/></g>`, sh.poly(two[0], one[0], one[1]))
	}
	for _, d := range a.Dining {
		s.add(`<g class="item" data-item="%d"><title>%s</title>`, d.Item, named("table"))
		for k, chair := range d.Chairs {
			c := chair.Corners()
			// Its back is the edge at Depth 0: the line drawn bold shows the way it faces.
			s.add(`<g class="chair-group" data-item="%d" data-chair="%d"><title>%s</title><polygon class="chair" points="%s"/><polyline class="chair-back" points="%s"/></g>`,
				d.Item, k, named("chair"), sh.poly(c[:]...), sh.poly(c[0], c[1]))
		}
		if d.Shape == catalog.ShapeRectangle {
			c := d.Table.Corners()
			s.add(`<polygon class="table" points="%s"/>`, sh.poly(c[:]...))
		} else {
			c := d.Table.Centre()
			s.add(`<ellipse class="table" cx="%.1f" cy="%.1f" rx="%.0f" ry="%.0f" transform="rotate(%.2f %.1f %.1f)"/>`,
				sh.x(c), sh.y(c), d.Table.Length*500, d.Table.Depth*500, sheetAngle(d.Table.Dir), sh.x(c), sh.y(c))
		}
		s.add(`</g>`)
	}
	for _, bar := range a.Bars {
		s.add(`<g class="item" data-item="%d"><title>%s</title>`, bar.Item, named("bar"))
		for k, stool := range bar.Chairs {
			c := stool.Centre()
			s.add(`<g class="chair-group" data-item="%d" data-chair="%d"><title>%s</title><circle class="chair" cx="%.1f" cy="%.1f" r="%.0f"/></g>`,
				bar.Item, k, named("stool"), sh.x(c), sh.y(c), stool.Length*500)
		}
		s.add(`<polygon class="table" points="%s"/>`, sh.poly(bar.Outline...))
		// Its legs and its brackets are under its top: dashed, as all that is hidden or overhead.
		for _, leg := range bar.Legs {
			s.add(`<polygon class="overhang" points="%s"/>`, sh.poly(leg.Outline...))
		}
		for _, bracket := range bar.Brackets {
			c := bracket.Corners()
			s.add(`<polygon class="overhang" points="%s"/>`, sh.poly(c[:]...))
		}
		s.add(`</g>`)
	}
	for _, p := range a.Placed {
		module(s, sh, cat, a, p)
	}
	// A bar counter over units is dashed over them, its edge taking the pointer.
	for _, bar := range a.Bars {
		over := func(p plan.Placed) bool {
			return slices.ContainsFunc(p.Parts(p.Back, p.Depth), func(part []geom.Vec2) bool {
				return slices.ContainsFunc(bar.Parts, func(top []geom.Vec2) bool { return geom.Overlap(top, part) })
			})
		}
		if slices.ContainsFunc(a.Placed, over) {
			s.add(`<g class="item" data-item="%d"><polygon class="overhang" points="%s"/></g>`, bar.Item, sh.poly(bar.Outline...))
		}
	}
	// What stands on the worktops, on tables and shelves: its outline, the line along its front the way it faces.
	for _, small := range a.Smalls {
		made := plan.Furniture(cat, spec.Items[small.Item])
		c, front := small.Box.Corners(), small.Box
		front.Origin = front.Origin.Add(front.Dir.Left().Scale(front.Depth * 0.88))
		f := front.Corners()
		s.add(`<g class="item small-item" data-item="%d"><title>%s</title><polygon class="small" points="%s"/><polyline class="thin" points="%s"/></g>`,
			small.Item, html.EscapeString(made.Name), sh.poly(c[:]...), sh.poly(f[0], f[1]))
	}
	// A radiator behind units or under a bar counter is dashed over them, as all that is hidden or overhead, and takes
	// the pointer.
	for i, opening := range spec.Room.Openings {
		if opening.Kind != "radiator" {
			continue
		}
		at := plan.Radiator(cat, walls[opening.Wall], opening, plan.Recessed(cat, spec.Room, i))
		corners := at.Corners()
		meets := func(part []geom.Vec2) bool { return geom.Overlap(corners[:], part) }
		takes := func(p plan.Placed) bool { return slices.ContainsFunc(p.Parts(p.Back, p.Depth), meets) }
		under := func(bar plan.Bar) bool { return slices.ContainsFunc(bar.Parts, meets) }
		if slices.ContainsFunc(a.Placed, takes) || slices.ContainsFunc(a.Bars, under) {
			corners := at.Corners()
			s.add(`<g class="opening" data-opening="%d"><polygon class="overhang" points="%s"/></g>`, i, sh.poly(corners[:]...))
		}
	}
	for _, unit := range a.Uppers {
		c := unit.Footprint().Corners()
		group(s, "module-group upper-group", "wall", unit)
		s.add(`<polygon class="upper" points="%s"/>`, sh.poly(unit.Shape(unit.Back, unit.Depth)...))
		switch {
		case unit.Kind.Chimney():
			s.add(`<polyline class="upper" points="%s"/><polyline class="upper" points="%s"/>`, sh.poly(c[0], c[2]), sh.poly(c[1], c[3]))
		case unit.Holds() == "boiler":
			m := unit.Footprint().Centre()
			s.add(`<circle class="upper" cx="%.1f" cy="%.1f" r="%.0f"/>`, sh.x(m), sh.y(m), math.Min(unit.S1-unit.S0, unit.Depth-unit.Gap)*300)
		}
		s.add(`</g>`)
	}
	plates(s, sh, cat, spec, a)
	if t := a.Triangle; t != nil {
		s.add(`<polygon class="triangle" stroke-width="%.0f" points="%s"/>`, legWidth*1000, sh.poly(t.Legs[0].From, t.Legs[1].From, t.Legs[2].From))
		for _, size := range legSizes(t) {
			s.add(`<text class="triangle-text" x="%.1f" y="%.1f">%s</text>`, sh.x(size.at), sh.y(size.at)+25, size.text)
		}
	}
	dimensions(s, sh, cat, spec, a, page)
	for i, check := range a.Checks {
		if check.At == nil {
			continue
		}
		s.add(`<circle class="issue issue-%s" data-check="%d" cx="%.1f" cy="%.1f" r="55"><title>%s</title></circle>`,
			check.Severity, i, sh.x(*check.At), sh.y(*check.At), html.EscapeString(check.Message))
	}
	return s.done(150)
}

// plates draws each socket and switch over all at its wall (at the back of a niche it stands in), as the symbols of
// electrical plans have them: a socket a cup on the wall with the bar of its earth, a switch a ring off the wall with
// its lever, each taken by the room round it too. A block is one of each kind in it, the first in its frame at the left
// as seen from the room, with how many where there are several. Plates one over another on a wall, whose symbols would
// lie on each other, step into the room one after another, the lowest where it is (stacked).
func plates(s *svg, sh sheet, cat *catalog.Catalog, spec *plan.Spec, a *plan.Analysis) {
	const ring, lever, step = 0.03, 0.08, 0.18
	in := stacked(cat, spec, cup, step)
	for i, opening := range spec.Room.Openings {
		if cat.Openings[opening.Kind].Clear != catalog.ClearPlate {
			continue
		}
		wall, back := a.Walls[opening.Wall], -in[i]
		mid, _ := opening.Middle()
		at := func(s, t float64) geom.Vec2 { return wall.At(mid+s, t-back) } // from its middle, into the room
		round := func(c geom.Vec2, r, from, to float64) []geom.Vec2 {
			var out []geom.Vec2
			for k := range 13 {
				a := from + (to-from)*float64(k)/12
				out = append(out, at(c.X+r*math.Cos(a), c.Y+r*math.Sin(a)))
			}
			return out
		}
		kinds := inBlock(opening)
		wide := cup * float64(len(kinds))
		s.add(`<g class="opening %s" data-opening="%d"><title>%s, wall %s</title><polygon class="way" points="%s"/>`, opening.Kind, i, html.EscapeString(a.Names[i]), plan.WallName(opening.Wall),
			sh.poly(at(-wide, 0), at(wide, 0), at(wide, 2*cup), at(-wide, 2*cup)))
		for k, kind := range kinds {
			own := wide - cup*float64(2*k+1) // its middle: seen from the room a wall runs from the right to the left
			count := geom.Vec2{X: own, Y: cup / 2}
			if kind.name == "socket" {
				s.add(`<polyline class="symbol" points="%s"/><polyline class="symbol" points="%s"/>`, sh.poly(round(geom.Vec2{X: own}, cup, 0, math.Pi)...), sh.poly(at(own-cup, cup), at(own+cup, cup)))
			} else {
				c, way := geom.Vec2{X: own, Y: 2 * ring}, geom.Vec2{X: math.Sqrt2 / 2, Y: math.Sqrt2 / 2}
				from, to := c.Add(way.Scale(ring)), c.Add(way.Scale(ring+lever))
				s.add(`<polyline class="symbol" points="%s"/><polyline class="symbol" points="%s"/>`, sh.poly(round(c, ring, 0, 2*math.Pi)...),
					sh.poly(at(from.X, from.Y), at(to.X, to.Y), at(to.X+way.Y*ring, to.Y-way.X*ring)))
				count = geom.Vec2{X: own - cup*0.8, Y: 2 * ring}
			}
			if kind.count > 1 {
				p := at(count.X, count.Y)
				s.add(`<text class="count" x="%.1f" y="%.1f">%d</text>`, sh.x(p), sh.y(p), kind.count)
			}
		}
		s.add(`</g>`)
	}
}

// cup is how wide a socket's symbol is from its middle, in metres; a switch's has as much room.
const cup = 0.08

// ofKind is how many of a kind a plate has in its frame.
type ofKind struct {
	name  string
	count int
}

// inBlock are the kinds a plate has in its frame (plan.Gangs), in the order they come there.
func inBlock(o plan.Opening) []ofKind {
	var out []ofKind
	for _, kind := range plan.Gangs(o) {
		k := slices.IndexFunc(out, func(own ofKind) bool { return own.name == kind })
		if k < 0 {
			k, out = len(out), append(out, ofKind{name: kind})
		}
		out[k].count++
	}
	return out
}

// stacked is how far into the room each plate's symbol is drawn (by its opening's index): at its wall, or less than
// nothing at the back of a niche it stands in (Recessed), unless a symbol of one lower on its wall (or as low, and
// before it in the plan) that would meet its own along the wall, each half as wide (a block's by the kinds in it) from
// its middle, is less than a step from there; then as many steps further in as take it a step from each of those.
func stacked(cat *catalog.Catalog, spec *plan.Spec, half, step float64) map[int]float64 {
	var order []int
	for i, opening := range spec.Room.Openings {
		if cat.Openings[opening.Kind].Clear == catalog.ClearPlate {
			order = append(order, i)
		}
	}
	openings := spec.Room.Openings
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(openings[a].Sill, openings[b].Sill) })
	in := map[int]float64{}
	for k, i := range order {
		var near []float64
		for _, j := range order[:k] {
			one, _ := openings[i].Middle()
			other, _ := openings[j].Middle()
			apart := half * float64(len(inBlock(openings[i]))+len(inBlock(openings[j])))
			if openings[i].Wall == openings[j].Wall && math.Abs(one-other) < apart {
				near = append(near, in[j])
			}
		}
		at := -plan.Recessed(cat, spec.Room, i)
		for slices.ContainsFunc(near, func(t float64) bool { return math.Abs(t-at) < step-1e-9 }) {
			at += step
		}
		in[i] = at
	}
	return in
}

// legSize is the length of a leg of the work triangle, and the middle of where it is written.
type legSize struct {
	text string
	at   geom.Vec2
}

// legSizes are the lengths of a triangle's legs, each inside the triangle: a leg along a run would put it on the units'
// widths. Where the triangle is too thin, as with all three in one run, they go before it, the whole over its parts. Each
// is as near its leg as its letters let it, whichever way that runs, and by its middle, or farther along where another
// leg or length is in the way there.
func legSizes(t *plan.Triangle) [3]legSize {
	var centroid geom.Vec2
	longest := 0.0
	for _, leg := range t.Legs {
		centroid, longest = centroid.Add(leg.From.Scale(1.0/3)), max(longest, leg.Length)
	}
	var out [3]legSize
	var taken []geom.Rect
	for i, leg := range t.Legs {
		side, text := leg.To.Sub(leg.From).Unit().Left(), strconv.Itoa(int(math.Round(leg.Length*1000)))
		width := lettering * float64(len(text))
		in, off := centroid.Sub(leg.From).Dot(side), beside+(math.Abs(side.X)*width+math.Abs(side.Y)*letterHeight)/2
		if math.Abs(in) < off {
			in = t.Facing.Dot(side)
			if leg.Length == longest {
				off += lineHeight
			}
		}
		least := math.Inf(1)
		var place geom.Rect
		for _, along := range []float64{0.5, 0.4, 0.6, 0.3, 0.7} {
			at := leg.From.Lerp(leg.To, along).Add(side.Scale(math.Copysign(off, in)))
			box := geom.Rect{Origin: at.Sub(geom.Vec2{X: width / 2, Y: letterHeight / 2}), Dir: geom.Vec2{X: 1}, Length: width, Depth: letterHeight}
			inWay := 0.0
			for k, other := range t.Legs {
				line := geom.Rect{Origin: other.From, Dir: other.To.Sub(other.From).Unit(), Length: other.Length}
				if k != i && geom.RectsOverlap(box, line.Grow(legWidth/2)) {
					inWay++
				}
			}
			for _, other := range taken {
				if geom.RectsOverlap(box.Grow(beside/2), other.Grow(beside/2)) {
					inWay += 2 // worse than a line through it
				}
			}
			if inWay < least {
				least, place, out[i] = inWay, box, legSize{text, at}
			}
		}
		taken = append(taken, place)
	}
	return out
}

// PlanTop is the plan's y at the top of the plan drawing: the drawing's y runs down from it, in mm.
func PlanTop(cat *catalog.Catalog, a *plan.Analysis) float64 {
	top := math.Inf(-1)
	for _, p := range outer(a.Outline, a.Walls, cat.WallThickness) {
		top = math.Max(top, p.Y)
	}
	return top
}

// door is the symbol of a door on a plan: its leaf standing open and the arc it turns on, at maps the
// wall's own coordinates (along it, off it into the room) to the drawing's.
func door(o plan.Opening, thick float64, at func(geom.Vec2) (float64, float64)) string {
	hinges, open, shut := o.Leaf(thick)
	hx, hy := at(hinges)
	ox, oy := at(open)
	sx, sy := at(shut)
	sweep := 0
	if (ox-hx)*(sy-hy)-(oy-hy)*(sx-hx) > 0 {
		sweep = 1
	}
	r := math.Hypot(ox-hx, oy-hy)
	return fmt.Sprintf(`<polyline class="line" points="%.1f,%.1f %.1f,%.1f"/><path class="thin" d="M%.1f,%.1f A%.1f %.1f 0 0 %d %.1f,%.1f"/>`,
		hx, hy, ox, oy, ox, oy, r, r, sweep, sx, sy)
}

// DoorWay is a way a door can open, with its symbol for the form in a box of 24 by 24: a stretch of the wall
// with the door in it, the wall's start on the left and the room above, as the plan shows its bottom wall.
type DoorWay struct {
	Hinge  string `json:"hinge"`
	Swing  string `json:"swing"`
	Symbol string `json:"symbol"`
}

// DoorWays are the ways a door can open, the plain one first.
func DoorWays() []DoorWay {
	var out []DoorWay
	for _, swing := range plan.Swings {
		for _, hinge := range plan.Hinges {
			o, y := plan.Opening{Offset: 5, Width: 14, Hinge: hinge, Swing: swing}, 19.0
			if o.SwingsOut() {
				y = 5
			}
			out = append(out, DoorWay{Hinge: hinge, Swing: swing, Symbol: fmt.Sprintf(`<path class="line" d="M0 %.0f h5 m14 0 h5"/>`, y) +
				door(o, 0, func(v geom.Vec2) (float64, float64) { return v.X, y - v.Y })})
		}
	}
	return out
}

// sheetAngle is a direction of the plan as an angle of the sheet, degrees clockwise.
func sheetAngle(dir geom.Vec2) float64 { return geom.Vec2{X: dir.X, Y: -dir.Y}.Angle() }

// group opens the group of a module: what the page picks it by, its name and sizes on hover.
func group(s *svg, class, level string, p plan.Placed) {
	s.add(`<g class="%s" data-run="%d" data-index="%d" data-kind="%s" data-level="%s"><title>%s, %.0f × %.0f mm</title>`,
		class, p.Run, p.Index, p.Module.Kind, level, html.EscapeString(p.Name), (p.S1-p.S0)*1000, (p.Depth-p.Gap)*1000)
}

// module draws a module on the plan: what it takes of the floor, a symbol of what it holds, its width.
func module(s *svg, sh sheet, cat *catalog.Catalog, a *plan.Analysis, p plan.Placed) {
	group(s, "module-group", "floor", p)
	if p.Seats() {
		over := p.Rect(p.Back, 0).Corners()
		s.add(`<polygon class="overhang" points="%s"/>`, sh.poly(over[:]...))
	}
	from := p.Back // a unit in a niche from its back in there, an island's under its worktop's overhang
	if p.Seats() {
		from = 0
	}
	s.add(`<polygon class="module %s" points="%s"/>`, p.Kind.Row, sh.poly(p.Shape(from, p.Depth)...))
	mid, width := (p.S0+p.S1)/2, strconv.Itoa(int(math.Round((p.S1-p.S0)*1000)))
	at := func(ds, t float64) geom.Vec2 { return p.Line.At(mid+ds, t) }
	switch p.Holds() {
	case "sink":
		hole := plan.OnTop(cat, p)
		for _, bowl := range hole.Bowls(plan.Model(cat, p.Module).Bowls) {
			s.add(`<polygon class="symbol" points="%s"/>`, sh.poly(p.Line.At(bowl.S0, bowl.T0), p.Line.At(bowl.S1, bowl.T0), p.Line.At(bowl.S1, bowl.T1), p.Line.At(bowl.S0, bowl.T1)))
		}
		tap := p.Line.At(hole.Tap())
		s.add(`<circle class="symbol" cx="%.1f" cy="%.1f" r="22"/>`, sh.x(tap), sh.y(tap))
	case "hob":
		for _, zone := range scene.Zones(plan.Model(cat, p.Module), plan.OnTop(cat, p)) {
			centre := p.Line.At(zone.S, zone.T)
			s.add(`<circle class="symbol" cx="%.1f" cy="%.1f" r="%.0f"/>`, sh.x(centre), sh.y(centre), zone.R*1000)
		}
	default:
		if p.Kind.Blind() {
			blind, _ := a.Corner(cat, p)
			for k := 0.1; k < 1; k += 0.2 {
				s.add(`<polyline class="blind" points="%s"/>`, sh.poly(p.Line.At(blind.Lo+k*blind.Len(), 0), p.Line.At(blind.Lo, k*p.Depth)))
			}
		}
		// A name only where it fits: along the wall across the unit, or on a wall drawn upright beside the
		// width, which is the one that stays.
		label := shortLabel(p)
		length := lettering * float64(len(label))
		fits := p.S1-p.S0 >= length
		if math.Abs(p.Line.Dir.Y) > math.Abs(p.Line.Dir.X) {
			fits = (p.Depth-p.Gap)/2-sizeIn >= (length+lettering*float64(len(width)))/2
		}
		if fits && p.Depth-p.Gap >= 0.4 {
			centre := at(0, (p.Gap+p.Depth)/2)
			s.add(`<text class="label" x="%.1f" y="%.1f">%s</text>`, sh.x(centre), sh.y(centre)+25, label)
		}
	}
	if p.S1-p.S0 >= minLabelled {
		front := at(0, p.Depth-sizeIn)
		s.add(`<text class="size" x="%.1f" y="%.1f">%s</text>`, sh.x(front), sh.y(front)+24, width)
	}
	s.add(`</g>`)
}

// minLabelled is the narrowest module whose width the plan writes in it: a narrower one's number would
// run into its neighbours'.
const minLabelled = 0.12

// The lettering, metres: about how wide and how high a letter is and how far apart two lines of it are, how far from
// a leg of the triangle (and how wide that is drawn) its length stands, and how far in from a unit's front its width.
const lettering, letterHeight, lineHeight, beside, legWidth, sizeIn = 0.045, 0.052, 0.1, 0.04, 0.009, 0.1

// shortLabel names a module on the plan where no symbol shows what it is.
func shortLabel(p plan.Placed) string {
	switch {
	case p.Holds() == "fridge":
		return "Fridge"
	case p.Holds() == "dishwasher":
		return "DW"
	case p.Holds() == "washer":
		return "WM"
	case p.Holds() == "oven":
		return "Oven"
	case p.Kind.ID == "pantry":
		return "Pantry"
	}
	return ""
}

// dimensions draws each wall's length outside it, as a chain through its doors and windows, and its letter. Past the
// letter, a running row of how far each edge along the wall (of its openings and its units) is from the corner the
// plan measures from; on the page, for each unit at the wall, its distances to the wall's ends first, each shown when
// its unit is selected (unit-dims, data-dims "run:index"), the running row farther out and shown at the page's asking
// (running), outside the sheet: the one that takes it in is the drawing's data-asked.
func dimensions(s *svg, sh sheet, cat *catalog.Catalog, spec *plan.Spec, a *plan.Analysis, page bool) {
	const tick, beyond, letterBeyond, ring, apart = 0.05, 0.17, 0.43, 0.085, 0.32
	thick := cat.WallThickness
	for i, wall := range a.Walls {
		stops := []float64{0, wall.Length}
		offset := 0.32
		for _, opening := range spec.Room.Openings {
			kind := cat.Openings[opening.Kind]
			if opening.Wall != i || !kind.Through() && kind.Clear != catalog.ClearRecess {
				continue
			}
			stops = append(stops, opening.Offset, opening.Offset+opening.Width)
			if opening.SwingsOut() {
				offset = math.Max(offset, opening.Width+beyond) // clear of the open leaf
			}
			if kind.Clear == catalog.ClearRecess {
				offset = math.Max(offset, plan.NicheDepth(cat, opening)+beyond) // clear of the wall round a niche
			}
		}
		sort.Float64s(stops)
		t := -thick - offset
		a_, b := wall.At(0, t), wall.At(wall.Length, t)
		s.add(`<polyline class="dim" points="%s"/>`, sh.poly(a_, b))
		s.grow(sh.x(a_), sh.y(a_))
		s.grow(sh.x(b), sh.y(b))
		angle := sheetAngle(wall.Dir)
		if angle > 90 || angle < -90 {
			angle += 180
		}
		for k, stop := range stops {
			s.add(`<polyline class="dim" points="%s"/>`, sh.poly(wall.At(stop, t-tick), wall.At(stop, t+tick)))
			if k == 0 || stop-stops[k-1] < 1e-6 {
				continue
			}
			mid := wall.At((stop+stops[k-1])/2, t-0.09)
			s.add(`<text class="dim-text" x="%.1f" y="%.1f" transform="rotate(%.1f %.1f %.1f)" dominant-baseline="central">%d</text>`,
				sh.x(mid), sh.y(mid), angle, sh.x(mid), sh.y(mid), int(math.Round((stop-stops[k-1])*1000)))
		}
		letter := wall.At(wall.Length/2, t-letterBeyond)
		s.grow(sh.x(letter)-90, sh.y(letter)-90)
		s.grow(sh.x(letter)+90, sh.y(letter)+90)
		s.add(`<circle class="letter-ring" cx="%.1f" cy="%.1f" r="85"/><text class="letter" x="%.1f" y="%.1f">%s</text>`,
			sh.x(letter), sh.y(letter), sh.x(letter), sh.y(letter), plan.WallName(i))
		// out of the wall from a line past the letter, in mm along the wall and out from that line
		outFrom := func(line float64) func(along, out float64) (float64, float64) {
			return func(along, out float64) (float64, float64) {
				p := wall.At(along/1000, line-out/1000)
				return sh.x(p), sh.y(p)
			}
		}
		line := t - letterBeyond - ring - 0.1
		// toEnds is how far what stands at the wall from one place to another is from its ends, for the page to show.
		toEnds := func(dims string, from, to float64) {
			if !page {
				return
			}
			ends := []float64{0, from * 1000, to * 1000, wall.Length * 1000}
			s.add(`<g class="unit-dims" data-dims="%s">`, dims)
			row(s, uniq(slices.Clone(ends)), spans(ends), outFrom(line), angle, &s.extent)
			s.add(`</g>`)
		}
		var edges []float64
		for _, opening := range spec.Room.Openings {
			if opening.Wall == i {
				edges = append(edges, opening.Offset*1000, (opening.Offset+opening.Width)*1000)
			}
		}
		for _, unit := range arms(a, slices.Concat(a.Placed, a.Uppers)) {
			if unit.Line.Wall != i {
				continue
			}
			edges = append(edges, unit.S0*1000, unit.S1*1000)
			toEnds(fmt.Sprintf("%d:%d", unit.Run, unit.Index), unit.S0, unit.S1)
		}
		for _, p := range a.Pieces {
			if at, from, ok := a.StandsAt(p); ok && at.Index == i {
				edges = append(edges, from*1000, (from+p.Box.Length)*1000)
				toEnds(fmt.Sprintf("item:%d", p.Item), from, from+p.Box.Length)
			}
		}
		into := &s.extent
		if page {
			line -= apart
			into = s.asked
		}
		s.add(`<g class="running">`)
		length := wall.Length
		running(s, append(edges, 0, length*1000), func(along float64) float64 { return spec.Along(length, along/1000) * 1000 }, outFrom(line), angle, into)
		s.add(`</g>`)
	}
}

// face is a face of the scene seen from the room on a wall's elevation: its corners across the wall and up,
// and how far it stands from the wall.
type face struct {
	points [][2]float64
	depth  float64
	fill   string // "" for the way through an arch
	object *scene.Object
}

// Elevation is a wall seen from inside the room: the faces of its openings, its runs and what hangs on it
// that face the room, nearest drawn last, with the module widths below, under them how far each edge is from the
// corner the plan measures from, and the heights at the side.
func Elevation(cat *catalog.Catalog, spec *plan.Spec, a *plan.Analysis, sc *scene.Scene, wall int) string {
	w := a.Walls[wall]
	height := spec.Room.Height
	onWall := map[int]bool{}
	for r, run := range spec.Runs {
		onWall[r] = run.Wall == wall
	}
	// A unit stands at this wall too when it is against it (plan.Analysis.Against): a corner unit of two walls when the
	// wall goes round its corner, its slant seen from both (bent: by its run and its place there); one standing free with
	// its back along it.
	bent, against := map[[2]int]bool{}, map[[2]int]bool{}
	for _, p := range slices.Concat(a.Placed, a.Uppers) {
		bent[[2]int{p.Run, p.Index}] = p.Bend() != nil
		against[[2]int{p.Run, p.Index}] = slices.ContainsFunc(a.Against(p), func(arm plan.Placed) bool { return arm.Line.Wall == wall })
	}
	// A bar counter at the wall (plan.AtWall) is seen at it, its top, legs and brackets, and measured: how high its top is
	// and where along the wall it runs. Its stools stand free in the room.
	bars, tops, barEnds := map[int]*plan.Bar{}, []float64{}, []float64{}
	for k, bar := range a.Bars {
		for _, stretch := range plan.AtWall(cat, w, &bar) {
			bars[bar.Item] = &a.Bars[k]
			tops = append(tops, bar.Height*1000)
			barEnds = append(barEnds, (w.Length-stretch.Lo)*1000, (w.Length-stretch.Hi)*1000)
		}
	}
	// So is a thing of furniture.yaml that stands or hangs at the wall (plan.StandsAt).
	pieces, pieceEnds := map[int]bool{}, map[bool][]float64{} // by whether it hangs
	for _, p := range a.Pieces {
		if at, from, ok := a.StandsAt(p); ok && at.Index == wall {
			pieces[p.Item] = true
			tops = append(tops, p.Z0*1000, p.Z1*1000)
			pieceEnds[p.Hangs()] = append(pieceEnds[p.Hangs()], (w.Length-from)*1000, (w.Length-from-p.Box.Length)*1000)
		}
	}
	// So is a small appliance on a unit, a counter or a thing of this wall.
	smalls := map[int]bool{}
	for _, small := range a.Smalls {
		if on := small.On; on != nil && (on.Item >= 0 && (bars[on.Item] != nil || pieces[on.Item]) || on.Run >= 0 && (onWall[on.Run] || against[[2]int{on.Run, on.Index}])) {
			smalls[small.Item] = true
		}
	}
	// on is a point of the wall, along it and up, on the drawing.
	on := func(s, z float64) [2]float64 { return [2]float64{(w.Length - s) * 1000, (height - z) * 1000} }
	var faces []face
	normal := scene.Vec3{X: w.Normal.X, Y: w.Normal.Y}
	for _, o := range sc.Objects {
		unit := [2]int{o.Run, o.Index}
		bar := bars[o.Item]
		if o.Class != "bar" {
			bar = nil
		}
		loose := bar != nil || pieces[o.Item] || smalls[o.Item] // of the furniture
		if !(o.Wall == wall && o.ID != fmt.Sprintf("wall:%d", wall) && o.ID != fmt.Sprintf("shell:%d", wall) || o.Run >= 0 && (onWall[o.Run] || against[unit]) || loose) {
			continue
		}
		facing := 0.98 // a face of the wall's units faces the room, one of a corner unit's slant at a slant
		if bent[unit] {
			facing = 0.5
		}
		if loose {
			facing = 0.01 // a counter's top at any angle to the wall, round its curve too, and its round legs; an appliance turned any way
		}
		if o.Opening >= 0 && cat.Openings[spec.Room.Openings[o.Opening].Kind].Clear == catalog.ClearRecess {
			// A niche is its mouth, of the wall's colour, behind all that stands in it.
			if n := spec.Room.Openings[o.Opening]; o.Sample && o.Class == "wall" {
				faces = append(faces, face{fill: sc.Materials["walls"].Colour, object: o, depth: -plan.NicheDepth(cat, n) - cat.WallThickness,
					points: [][2]float64{on(n.Offset, n.Sill), on(n.Offset+n.Width, n.Sill), on(n.Offset+n.Width, n.Sill+n.Height), on(n.Offset, n.Sill+n.Height)}})
			}
			continue
		}
		if o.Opening >= 0 && spec.Room.Openings[o.Opening].Kind == "riser" {
			// A pipe is seen as wide as it is, though only a strip of it faces the room.
			centre, r := plan.Riser(cat, w, spec.Room.Openings[o.Opening], plan.Recessed(cat, spec.Room, o.Opening))
			local := centre.Sub(w.A)
			s, t := local.Dot(w.Dir), local.Dot(w.Normal)
			faces = append(faces, face{fill: sc.Materials["pipe"].Colour, object: o, depth: t + r, points: [][2]float64{on(s-r, 0), on(s+r, 0), on(s+r, height), on(s-r, height)}})
			continue
		}
		for _, m := range o.Meshes {
			if !m.Quads || m.Unseen {
				continue
			}
			var seen []int // the first vertices of its quads that face the room
			for v := 0; v+3 < len(m.Positions)/3; v += 4 {
				if facet(m, v).Dot(normal) >= facing {
					seen = append(seen, v)
				}
			}
			for _, surface := range surfaces(m, seen) {
				q := face{fill: sc.Materials[m.Material].Colour, object: o, depth: math.Inf(-1)}
				var points []geom.Vec2
				for _, v := range surface {
					for k := range 4 {
						p := geom.Vec2{X: float64(m.Positions[3*(v+k)]), Y: float64(m.Positions[3*(v+k)+1])}
						local := p.Sub(w.A)
						at := on(local.Dot(w.Dir), float64(m.Positions[3*(v+k)+2]))
						points = append(points, geom.Vec2{X: at[0], Y: at[1]})
						q.depth = math.Max(q.depth, local.Dot(w.Normal))
					}
				}
				if len(surface) > 1 {
					points = geom.Hull(points) // seen whole, round its curve
				}
				for _, p := range points {
					q.points = append(q.points, [2]float64{p.X, p.Y})
				}
				faces = append(faces, q)
			}
		}
		if o.Opening >= 0 && spec.Room.Openings[o.Opening].Kind == "arch" {
			// The way through, a hole in the wall with no boards round it.
			way := face{object: o}
			for _, p := range scene.ArchEdge(spec.Room.Openings[o.Opening]) {
				way.points = append(way.points, on(p[0], p[1]))
			}
			faces = append(faces, way)
		}
	}
	sort.SliceStable(faces, func(i, j int) bool { return faces[i].depth < faces[j].depth })
	s := &svg{extent: extent{0, 0, w.Length * 1000, height * 1000}}
	s.add(`<rect class="thin" x="0" y="0" width="%.0f" height="%.0f"/>`, w.Length*1000, height*1000)
	open := ""
	for _, q := range faces {
		if q.object.ID != open {
			if open != "" {
				s.add(`</g>`)
			}
			open = q.object.ID
			s.add(`<g class="face-group" data-run="%d" data-index="%d" data-opening="%d" data-item="%d"><title>%s</title>`, q.object.Run, q.object.Index, q.object.Opening, q.object.Item, html.EscapeString(q.object.Label))
		}
		points := make([]string, len(q.points))
		for k, p := range q.points {
			points[k] = fmt.Sprintf("%.1f,%.1f", p[0], p[1])
		}
		class, fill := "face", fmt.Sprintf(` fill="%s" fill-opacity="0.45"`, q.fill)
		if q.fill == "" {
			class, fill = "way", ""
		}
		s.add(`<polygon class="%s"%s points="%s"/>`, class, fill, strings.Join(points, " "))
	}
	if open != "" {
		s.add(`</g>`)
	}
	s.add(`<line class="line ground" x1="0" y1="%.0f" x2="%.0f" y2="%.0f"/>`, height*1000, w.Length*1000, height*1000)
	// The units' widths along the floor, and at the side the heights they reach.
	var widths, upper []float64
	heights := append([]float64{0, height * 1000}, tops...)
	for _, p := range arms(a, a.Placed) {
		if p.Line.Wall != wall {
			continue
		}
		widths = append(widths, (w.Length-p.S0)*1000, (w.Length-p.S1)*1000)
		heights = append(heights, p.Z1*1000)
		if p.Kind.Row == catalog.RowBase {
			heights = append(heights, cat.Kitchen.Base.Plinth*1000, p.Slab().Z0*1000)
		}
	}
	for _, n := range plan.Niches(cat, spec.Room) {
		if n.Wall == wall {
			heights = append(heights, n.Z0*1000, math.Min(n.Z1, height)*1000) // what fits in it
		}
	}
	for _, unit := range arms(a, a.Uppers) {
		switch {
		case unit.Line.Wall != wall:
			continue
		case unit.Kind.Lowest > 0:
			heights = append(heights, unit.Top(cat)*1000) // the top of its board or its tube: so far from the ceiling
		default:
			heights = append(heights, unit.Z0*1000, unit.Z1*1000)
		}
		upper = append(upper, (w.Length-unit.S0)*1000, (w.Length-unit.S1)*1000)
	}
	widths, upper = append(widths, pieceEnds[false]...), append(upper, pieceEnds[true]...)
	below := height*1000 + 260 + chain(s, widths, height*1000+260, height*1000, true) + 140
	// Under the widths, how far each edge along the wall is from the corner the plan measures from.
	edges := slices.Concat(widths, upper, barEnds)
	for _, opening := range spec.Room.Openings {
		switch {
		case opening.Wall != wall:
		case cat.Openings[opening.Kind].Clear == catalog.ClearPlate:
			// A socket or a switch by its middle, as an electrician marks it: along the wall, and up at the side.
			along, up := opening.Middle()
			edges = append(edges, (w.Length-along)*1000)
			heights = append(heights, up*1000)
		default:
			edges = append(edges, (w.Length-opening.Offset)*1000, (w.Length-opening.Offset-opening.Width)*1000)
		}
	}
	// across the drawing from its left, x is the wall's length less how far along the wall from its start
	from := func(x float64) float64 { return spec.Along(w.Length, w.Length-x/1000) * 1000 }
	running(s, append(edges, 0, w.Length*1000), from, func(along, out float64) (float64, float64) { return along, below + out }, 0, &s.extent)
	chain(s, heights, w.Length*1000+260, height*1000, false)
	title := -180.0
	if reach := chain(s, upper, -110, height*1000, true); reach > 0 {
		title = -110 - reach - 60
	}
	s.add(`<text class="title" x="0" y="%.0f">Wall %s · %d mm</text>`, title, plan.WallName(wall), int(math.Round(w.Length*1000)))
	s.grow(0, title-140)
	return s.done(150)
}

// facet is the way the quad of a mesh from a vertex faces: the mean of its corners' normals, which differ along a
// round surface.
func facet(m *scene.Mesh, v int) scene.Vec3 {
	var n scene.Vec3
	for k := range 4 {
		n = n.Add(scene.Vec3{X: float64(m.Normals[3*(v+k)]), Y: float64(m.Normals[3*(v+k)+1]), Z: float64(m.Normals[3*(v+k)+2])})
	}
	return n.Unit()
}

// smooth is how little two quads that meet along an edge may turn from one another and be strips of one round surface
// (cos 30°): a round leg's, a rounded counter's end; flat faces side by side, and corners, stay faces of their own.
const smooth = 0.866

// wedge says whether a quad of a mesh is a piece of a disc or a ring: its sides are not square to one another.
func wedge(m *scene.Mesh, v int) bool {
	at := func(k int) scene.Vec3 {
		k = 3 * (v + k%4)
		return scene.Vec3{X: float64(m.Positions[k]), Y: float64(m.Positions[k+1]), Z: float64(m.Positions[k+2])}
	}
	for k := range 4 {
		one, next := at(k+1).Sub(at(k)), at(k+2).Sub(at(k+1))
		if math.Abs(one.Dot(next)) > 1e-3*one.Len()*next.Len() {
			return true
		}
	}
	return false
}

// surfaces are the quads of a mesh (by their first vertices) gathered into the surfaces they make: each quad its own,
// but strips of a round surface, that meet along an edge and turn a little from one another (smooth), and the pieces of
// a flat round (wedge), one.
func surfaces(m *scene.Mesh, quads []int) [][]int {
	corner := func(v, k int) scene.Vec3 {
		return scene.Vec3{X: float64(m.Positions[3*(v+k)]), Y: float64(m.Positions[3*(v+k)+1]), Z: float64(m.Positions[3*(v+k)+2])}
	}
	meet := func(a, b int) bool {
		shared := 0
		for i := range 4 {
			for j := range 4 {
				if corner(a, i).Sub(corner(b, j)).Len() < 1e-6 {
					shared++
				}
			}
		}
		turn := facet(m, a).Dot(facet(m, b))
		return shared >= 2 && turn >= smooth && (turn < 1-1e-9 || wedge(m, a) && wedge(m, b))
	}
	group := make([]int, len(quads)) // each quad's surface, by the first quad of it
	for i := range quads {
		group[i] = i
	}
	var root func(i int) int
	root = func(i int) int {
		for group[i] != i {
			i = group[i]
		}
		return i
	}
	for i := range quads {
		for j := range i {
			if meet(quads[i], quads[j]) {
				group[root(i)] = root(j)
			}
		}
	}
	var out [][]int
	at := map[int]int{}
	for i, v := range quads {
		r := root(i)
		if _, ok := at[r]; !ok {
			at[r] = len(out)
			out = append(out, nil)
		}
		out[at[r]] = append(out[at[r]], v)
	}
	return out
}

// arms are the units as they stand at each wall they stand at (plan.Analysis.Against): a corner unit of two walls at
// both, one standing free at the wall its back is along.
func arms(a *plan.Analysis, units []plan.Placed) []plan.Placed {
	var out []plan.Placed
	for _, p := range units {
		out = append(out, a.Against(p)...)
	}
	return out
}

// chain draws a dimension chain through stops: along the wall at y (across), or up the side at x, from the floor
// drawn at floor. A size with no room for its text beside the one before it goes a line further out. It returns
// how far out the texts reach.
func chain(s *svg, stops []float64, at, floor float64, across bool) float64 {
	stops = uniq(stops)
	if len(stops) < 2 {
		return 0
	}
	const tick, line, digit, column = 40, 90, 50, 230 // half a tick, a line of the text, a digit, a column of it
	// drawn is a place along the chain and out from it on the drawing; out grows away from the wall.
	drawn := func(along, out float64) (float64, float64) {
		switch {
		case !across:
			return at + out, floor - along
		case at < floor:
			return along, at - out
		}
		return along, at + out
	}
	stroke := func(from, outFrom, to, outTo float64) {
		x1, y1 := drawn(from, outFrom)
		x2, y2 := drawn(to, outTo)
		s.add(`<line class="dim" x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f"/>`, x1, y1, x2, y2)
	}
	stroke(stops[0], 0, stops[len(stops)-1], 0)
	var ends []float64 // where the last text of each line ends
	reach := 0.0
	for i, stop := range stops {
		stroke(stop, -tick, stop, tick)
		if i == 0 {
			continue
		}
		size := strconv.Itoa(int(math.Round(stop - stops[i-1])))
		mid, half := (stop+stops[i-1])/2, line/2.0
		if across {
			half = (float64(len(size)) + 0.5) * digit / 2 // and a space after it
		}
		level := lineFor(&ends, mid-half, mid+half)
		out, class := 70+column*float64(level), "dim-text side"
		switch {
		case across && at < floor:
			out, class = line*(float64(level)+1), "dim-text"
		case across && level == 0:
			out, class = -line, "dim-text" // between the wall and the chain
		case across:
			out, class = line*float64(level), "dim-text"
		}
		x, y := drawn(mid, out)
		s.add(`<text class="%s" x="%.1f" y="%.1f" dominant-baseline="central">%s</text>`, class, x, y, size)
		reach = math.Max(reach, out+line/2)
		if !across {
			reach = math.Max(reach, out+digit*float64(len(size)))
		}
	}
	for _, stop := range []float64{stops[0], stops[len(stops)-1]} {
		s.grow(drawn(stop, math.Max(reach, tick)))
	}
	return reach
}

// lineFor is the first of the lines out from a dimension where a text from lo to hi along it is clear of the last one
// written there (ends: where the last text of each ends), one more line when none is; it writes the text there.
func lineFor(ends *[]float64, lo, hi float64) int {
	level := 0
	for level < len(*ends) && lo < (*ends)[level] {
		level++
	}
	if level == len(*ends) {
		*ends = append(*ends, 0)
	}
	(*ends)[level] = hi
	return level
}

// mark is a size written on a dimension row: centred at a place along it.
type mark struct {
	at   float64
	text string
}

// row draws a dimension row: its line through stops, a tick at each, and marks written along it, each on the first
// line out from it where it clears those before it (lineFor). to maps a place along the row and out from it (mm, away
// from what it measures) to the drawing, angle turns the texts to run along it; into is the extent they are taken into.
// It returns how far out the texts reach.
func row(s *svg, stops []float64, marks []mark, to func(along, out float64) (float64, float64), angle float64, into *extent) float64 {
	const tick, first, line, digit = 40, 60, 90, 50 // half a tick, the first line of texts out from the row, a line, a digit
	if len(stops) < 2 {
		return 0
	}
	stroke := func(from, outFrom, to_, outTo float64) {
		x1, y1 := to(from, outFrom)
		x2, y2 := to(to_, outTo)
		s.add(`<line class="dim" x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f"/>`, x1, y1, x2, y2)
	}
	stroke(stops[0], 0, stops[len(stops)-1], 0)
	for _, stop := range stops {
		stroke(stop, -tick, stop, tick)
	}
	sort.SliceStable(marks, func(i, j int) bool { return marks[i].at < marks[j].at })
	var ends []float64
	reach := float64(tick)
	for _, m := range marks {
		half := (float64(len(m.text)) + 0.5) * digit / 2 // and a space after it
		out := first + line*float64(lineFor(&ends, m.at-half, m.at+half))
		x, y := to(m.at, out)
		s.add(`<text class="dim-text" x="%.1f" y="%.1f" transform="rotate(%.1f %.1f %.1f)" dominant-baseline="central">%s</text>`, x, y, angle, x, y, m.text)
		reach = math.Max(reach, out+line/2)
	}
	for _, stop := range []float64{stops[0], stops[len(stops)-1]} {
		into.grow(to(stop, reach))
		into.grow(to(stop, -tick))
	}
	return reach
}

// running draws a row of how far each stop is from the corner measured from (from: that distance of a stop, less than
// nothing past the corner), where a ring marks the corner: the stop that is nearest it.
func running(s *svg, stops []float64, from func(stop float64) float64, to func(along, out float64) (float64, float64), angle float64, into *extent) float64 {
	stops = uniq(stops)
	marks, corner := make([]mark, len(stops)), stops[0]
	for i, stop := range stops {
		marks[i] = mark{stop, strconv.Itoa(int(math.Round(from(stop))))}
		if math.Abs(from(stop)) < math.Abs(from(corner)) {
			corner = stop
		}
	}
	x, y := to(corner, 0)
	s.add(`<circle class="dim" cx="%.1f" cy="%.1f" r="22"/>`, x, y)
	return row(s, stops, marks, to, angle, into)
}

// spans are the marks of a chain through stops in their order: the size of each stretch from one to the next at its
// middle, less than nothing where the next is behind it (a unit that runs past its wall's end); none where they meet.
func spans(stops []float64) []mark {
	var out []mark
	for i := 1; i < len(stops); i++ {
		if size := stops[i] - stops[i-1]; math.Abs(size) > 0.5 {
			out = append(out, mark{(stops[i] + stops[i-1]) / 2, strconv.Itoa(int(math.Round(size)))})
		}
	}
	return out
}

func uniq(values []float64) []float64 {
	sort.Float64s(values)
	var out []float64
	for _, v := range values {
		if len(out) == 0 || v-out[len(out)-1] > 0.5 {
			out = append(out, v)
		}
	}
	return out
}
