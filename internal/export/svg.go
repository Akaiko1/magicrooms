package export

import (
	"fmt"
	"html"
	"math"
	"sort"
	"strings"

	"github.com/Akaiko1/magicrooms/internal/catalog"
	"github.com/Akaiko1/magicrooms/internal/geom"
	"github.com/Akaiko1/magicrooms/internal/plan"
	"github.com/Akaiko1/magicrooms/internal/scene"
)

// drawingStyle makes a saved drawing readable on its own; its rules hold under the drawing's root class only,
// so a drawing inlined into the page styles nothing else, and the page restyles them under the same class.
const drawingStyle = `<style>
.drawing .paper{fill:#fbfaf6}
.drawing .floor{fill:#f1ede4}
.drawing .wall{fill:#3a3734;fill-rule:evenodd}
.drawing .gap{fill:#fbfaf6}
.drawing .line{fill:none;stroke:#3a3734;stroke-width:8}
.drawing .thin{fill:none;stroke:#3a3734;stroke-width:4}
.drawing .module{fill:#fbfaf6;stroke:#3a3734;stroke-width:8}
.drawing .module.tall{fill:#e6e0d4}
.drawing .module.free{fill:#ece8e0}
.drawing .upper{fill:none;stroke:#7a746c;stroke-width:6;stroke-dasharray:40 28}
.drawing .overhang{fill:none;stroke:#7a746c;stroke-width:6;stroke-dasharray:18 18}
.drawing .symbol{fill:none;stroke:#3a3734;stroke-width:6}
.drawing .blind{stroke:#9a948a;stroke-width:4}
.drawing .table{fill:#f3ece0;stroke:#3a3734;stroke-width:8}
.drawing .chair{fill:#fbfaf6;stroke:#3a3734;stroke-width:6}
.drawing .chair-back{fill:none;stroke:#3a3734;stroke-width:28;stroke-linecap:butt}
.drawing .dim{stroke:#6b665f;stroke-width:4;fill:none}
.drawing .dim-text{font:500 78px 'IBM Plex Mono',ui-monospace,monospace;fill:#4a4640;text-anchor:middle}
.drawing .label{font:500 74px 'IBM Plex Sans',system-ui,sans-serif;fill:#3a3734;text-anchor:middle}
.drawing .size{font:500 70px 'IBM Plex Mono',ui-monospace,monospace;fill:#6b665f;text-anchor:middle}
.drawing .letter{font:600 120px 'IBM Plex Sans',system-ui,sans-serif;fill:#3a3734;text-anchor:middle;dominant-baseline:central}
.drawing .letter-ring{fill:#fbfaf6;stroke:#3a3734;stroke-width:6}
.drawing .triangle{fill:rgba(181,98,54,.07);stroke:#b56236;stroke-width:9;stroke-dasharray:36 22}
.drawing .triangle-text{font:600 74px 'IBM Plex Mono',ui-monospace,monospace;fill:#9a4f29;text-anchor:middle}
.drawing .issue-warning{fill:#d8a237;stroke:#fbfaf6;stroke-width:10}
.drawing .issue-error{fill:#c8473a;stroke:#fbfaf6;stroke-width:10}
.drawing .face{stroke:#3a3734;stroke-width:5;stroke-linejoin:round}
.drawing .title{font:600 110px 'IBM Plex Sans',system-ui,sans-serif;fill:#3a3734}
</style>`

// svg collects a drawing: its elements in mm, y down the sheet.
type svg struct {
	b                      strings.Builder
	minX, minY, maxX, maxY float64
}

func (s *svg) grow(x, y float64) {
	s.minX, s.minY = math.Min(s.minX, x), math.Min(s.minY, y)
	s.maxX, s.maxY = math.Max(s.maxX, x), math.Max(s.maxY, y)
}

func (s *svg) add(format string, args ...any) { fmt.Fprintf(&s.b, format, args...) }

func (s *svg) done(margin float64) string {
	x, y, w, h := s.minX-margin, s.minY-margin, s.maxX-s.minX+2*margin, s.maxY-s.minY+2*margin
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" class="drawing" viewBox="%.0f %.0f %.0f %.0f" width="%.0fmm" height="%.0fmm">%s<rect class="paper" x="%.0f" y="%.0f" width="%.0f" height="%.0f"/>%s</svg>`,
		x, y, w, h, w/10, h/10, drawingStyle, x, y, w, h, s.b.String())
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

// outer is the room's outline grown outwards by the walls' thickness.
func outer(outline geom.Polygon, walls []plan.Wall, thick float64) geom.Polygon {
	out := make(geom.Polygon, len(outline))
	for i := range outline {
		prev, next := walls[(i+len(walls)-1)%len(walls)], walls[i]
		p1, p2 := prev.A.Sub(prev.Normal.Scale(thick)), next.A.Sub(next.Normal.Scale(thick))
		denominator := prev.Dir.Cross(next.Dir)
		if math.Abs(denominator) < 1e-9 {
			out[i] = p2
			continue
		}
		t := p2.Sub(p1).Cross(next.Dir) / denominator
		out[i] = p1.Add(prev.Dir.Scale(t))
	}
	return out
}

// Plan is the plan drawing: walls with their openings, the runs, the wall cabinets dashed, the table, the
// work triangle, the walls' dimensions and the checks. Modules, items and openings are groups with data
// attributes the planner's page picks them by.
func Plan(cat *catalog.Catalog, spec *plan.Spec, a *plan.Analysis) string {
	thick := cat.WallThickness
	walls := a.Walls
	shell := outer(a.Outline, walls, thick)
	sh := sheet{top: PlanTop(cat, a)}
	s := &svg{minX: math.Inf(1), minY: math.Inf(1), maxX: math.Inf(-1), maxY: math.Inf(-1)}
	for _, p := range shell {
		s.grow(sh.x(p), sh.y(p))
	}
	s.add(`<polygon class="floor" points="%s"/>`, sh.poly(a.Outline...))
	s.add(`<path class="wall" d="M%sZ M%sZ"/>`, strings.ReplaceAll(sh.poly(shell...), " ", " L"), strings.ReplaceAll(sh.poly(a.Outline...), " ", " L"))
	for i, opening := range spec.Room.Openings {
		wall := walls[opening.Wall]
		s0, s1 := opening.Offset, opening.Offset+opening.Width
		s.add(`<g class="opening %s" data-opening="%d"><title>%s, wall %s</title>`, opening.Kind, i, cat.Openings[opening.Kind].Name, plan.WallName(opening.Wall))
		switch opening.Kind {
		case "door", "window":
			s.add(`<polygon class="gap" points="%s"/>`, sh.poly(wall.At(s0, 0.002), wall.At(s1, 0.002), wall.At(s1, -thick-0.002), wall.At(s0, -thick-0.002)))
			if opening.Kind == "window" {
				for _, t := range []float64{-thick * 0.35, -thick * 0.65} {
					s.add(`<polyline class="thin" points="%s"/>`, sh.poly(wall.At(s0, t), wall.At(s1, t)))
				}
				s.add(`<polyline class="thin" points="%s"/><polyline class="thin" points="%s"/>`,
					sh.poly(wall.At(s0, 0), wall.At(s1, 0)), sh.poly(wall.At(s0, -thick), wall.At(s1, -thick)))
				break
			}
			hinge, open := wall.At(s0, 0), wall.At(s0, opening.Width)
			end := wall.At(s1, 0)
			s.add(`<polyline class="line" points="%s"/>`, sh.poly(hinge, open))
			r := opening.Width * 1000
			sweep := 1 // the arc from the open leaf to the far jamb turns clockwise on the sheet for a counter-clockwise room
			s.add(`<path class="thin" d="M%s A%.0f %.0f 0 0 %d %s"/>`, sh.pt(open), r, r, sweep, sh.pt(end))
		case "radiator":
			depth := cat.Openings["radiator"].Depth
			s.add(`<polygon class="symbol" points="%s"/>`, sh.poly(wall.At(s0, 0.04), wall.At(s1, 0.04), wall.At(s1, 0.04+depth), wall.At(s0, 0.04+depth)))
		case "riser":
			c := wall.At(s0+opening.Width/2, opening.Width/2+0.02)
			s.add(`<circle class="symbol" cx="%.1f" cy="%.1f" r="%.0f"/>`, sh.x(c), sh.y(c), opening.Width*500)
		}
		s.add(`</g>`)
	}
	for _, d := range a.Dining {
		s.add(`<g class="item" data-item="%d"><title>Table</title>`, d.Item)
		for k, chair := range d.Chairs {
			c := chair.Corners()
			// Its back is the edge at Depth 0: the line drawn bold shows the way it faces.
			s.add(`<g class="chair-group" data-chair="%d"><title>Chair</title><polygon class="chair" points="%s"/><polyline class="chair-back" points="%s"/></g>`,
				k, sh.poly(c[:]...), sh.poly(c[0], c[1]))
		}
		if d.Round {
			c := d.Table.Centre()
			s.add(`<circle class="table" cx="%.1f" cy="%.1f" r="%.0f"/>`, sh.x(c), sh.y(c), d.Table.Length*500)
		} else {
			c := d.Table.Corners()
			s.add(`<polygon class="table" points="%s"/>`, sh.poly(c[:]...))
		}
		s.add(`</g>`)
	}
	for _, p := range a.Placed {
		module(s, sh, cat, spec, a, p)
	}
	for _, unit := range a.Uppers {
		c := unit.Footprint().Corners()
		s.add(`<g class="module-group upper-group" data-run="%d" data-index="%d" data-kind="%s" data-level="wall"><title>%s, %d mm</title>`,
			unit.Run, unit.Index, unit.Module.Kind, html.EscapeString(unit.Name), int(math.Round((unit.S1-unit.S0)*1000)))
		s.add(`<polygon class="upper" points="%s"/>`, sh.poly(c[:]...))
		if unit.Holds() == "hood" && unit.Kind.Front == "none" {
			s.add(`<polyline class="upper" points="%s"/><polyline class="upper" points="%s"/>`, sh.poly(c[0], c[2]), sh.poly(c[1], c[3]))
		}
		s.add(`</g>`)
	}
	if t := a.Triangle; t != nil {
		s.add(`<polygon class="triangle" points="%s"/>`, sh.poly(t.Sink, t.Hob, t.Fridge))
		// A leg's length goes inside the triangle: a leg along a run would put it on the units' widths.
		centroid := t.Sink.Add(t.Hob).Add(t.Fridge).Scale(1.0 / 3)
		for i, pair := range [][2]geom.Vec2{{t.Sink, t.Hob}, {t.Hob, t.Fridge}, {t.Fridge, t.Sink}} {
			mid := pair[0].Lerp(pair[1], 0.5)
			if inward := centroid.Sub(mid); inward.Len() > 1e-9 {
				mid = mid.Add(inward.Scale(math.Min(0.2, inward.Len()/2) / inward.Len()))
			}
			s.add(`<text class="triangle-text" x="%.1f" y="%.1f">%d</text>`, sh.x(mid), sh.y(mid)+25, int(math.Round(t.Legs[i]*1000)))
		}
	}
	dimensions(s, sh, spec, walls, thick)
	for i, check := range a.Checks {
		if check.At == nil {
			continue
		}
		s.add(`<circle class="issue issue-%s" data-check="%d" cx="%.1f" cy="%.1f" r="55"><title>%s</title></circle>`,
			check.Severity, i, sh.x(*check.At), sh.y(*check.At), html.EscapeString(check.Message))
	}
	return s.done(150)
}

// PlanTop is the plan's y at the top of the plan drawing: the drawing's y runs down from it, in mm.
func PlanTop(cat *catalog.Catalog, a *plan.Analysis) float64 {
	top := math.Inf(-1)
	for _, p := range outer(a.Outline, a.Walls, cat.WallThickness) {
		top = math.Max(top, p.Y)
	}
	return top
}

// module draws a module on the plan: its footprint, a symbol of what it holds, its width.
func module(s *svg, sh sheet, cat *catalog.Catalog, spec *plan.Spec, a *plan.Analysis, p plan.Placed) {
	foot := p.Footprint()
	c := foot.Corners()
	row := p.Kind.Row
	s.add(`<g class="module-group" data-run="%d" data-index="%d" data-kind="%s" data-level="floor"><title>%s, %d mm</title>`, p.Run, p.Index, p.Module.Kind, html.EscapeString(p.Name), int(math.Round((p.S1-p.S0)*1000)))
	if p.Line.Wall == plan.Island {
		back := plan.IslandBack(cat)
		o := []geom.Vec2{p.Line.At(p.S0, 0), p.Line.At(p.S1, 0), p.Line.At(p.S1, -back), p.Line.At(p.S0, -back)}
		s.add(`<polygon class="overhang" points="%s"/>`, sh.poly(o...))
	}
	s.add(`<polygon class="module %s" points="%s"/>`, row, sh.poly(c[:]...))
	mid := (p.S0 + p.S1) / 2
	at := func(ds, t float64) geom.Vec2 { return p.Line.At(mid+ds, t) }
	switch p.Holds() {
	case "sink":
		sink := plan.Model(cat, p.Module)
		width := math.Min(sink.Width, p.S1-p.S0-0.04)
		t0, t1 := cat.Kitchen.Worktop.Depth/2+0.02-sink.Depth/2, cat.Kitchen.Worktop.Depth/2+0.02+sink.Depth/2
		bowls := [][2]float64{{-width / 2, width / 2}}
		if sink.Bowls == 2 {
			bowls = [][2]float64{{-width / 2, -0.02}, {0.02, width / 2}}
		}
		for _, bowl := range bowls {
			s.add(`<polygon class="symbol" points="%s"/>`, sh.poly(at(bowl[0], t0+0.03), at(bowl[1], t0+0.03), at(bowl[1], t1-0.03), at(bowl[0], t1-0.03)))
		}
		tap := at(0, t0-0.035)
		s.add(`<circle class="symbol" cx="%.1f" cy="%.1f" r="22"/>`, sh.x(tap), sh.y(tap))
	case "hob":
		hob := plan.Model(cat, p.Module)
		width := math.Min(hob.Width, p.S1-p.S0-0.01)
		depth := math.Min(hob.Depth, p.Depth)
		t0 := p.Depth/2 - depth/2
		for i, zone := range scene.ZonePositions(hob.Zones) {
			centre := at(-width/2+zone[0]*width, t0+zone[1]*depth)
			r := 0.085
			if hob.Zones == 5 && i == 4 || hob.Zones == 2 && i == 0 {
				r = 0.11
			}
			s.add(`<circle class="symbol" cx="%.1f" cy="%.1f" r="%.0f"/>`, sh.x(centre), sh.y(centre), math.Min(r, width/4.4)*1000)
		}
	default:
		if p.Kind.Corner {
			blind := geom.Interval{Lo: p.S1 - cat.Kitchen.Worktop.Depth, Hi: p.S1}
			if a.BlindAtStart(p) {
				blind = geom.Interval{Lo: p.S0, Hi: p.S0 + cat.Kitchen.Worktop.Depth}
			}
			for k := 0.1; k < 1; k += 0.2 {
				s.add(`<line class="blind" x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f"/>`, sh.x(p.Line.At(blind.Lo+k*blind.Len(), 0)), sh.y(p.Line.At(blind.Lo+k*blind.Len(), 0)),
					sh.x(p.Line.At(blind.Lo, k*p.Depth)), sh.y(p.Line.At(blind.Lo, k*p.Depth)))
			}
		}
		if label := shortLabel(p); label != "" {
			centre := at(0, p.Depth*0.5)
			s.add(`<text class="label" x="%.1f" y="%.1f">%s</text>`, sh.x(centre), sh.y(centre)+25, label)
		}
	}
	if p.S1-p.S0 >= minLabelled {
		front := at(0, p.Depth-0.1)
		s.add(`<text class="size" x="%.1f" y="%.1f">%d</text>`, sh.x(front), sh.y(front)+24, int(math.Round((p.S1-p.S0)*1000)))
	}
	s.add(`</g>`)
}

// minLabelled is the narrowest module whose width the plan writes in it: a narrower one's number would
// run into its neighbours'.
const minLabelled = 0.12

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

// dimensions draws each wall's length outside it, as a chain through its doors and windows.
func dimensions(s *svg, sh sheet, spec *plan.Spec, walls []plan.Wall, thick float64) {
	const offset, tick, letterOffset = 0.32, 0.05, 0.75
	for i, wall := range walls {
		stops := []float64{0, wall.Length}
		for _, opening := range spec.Room.Openings {
			if opening.Wall == i && (opening.Kind == "door" || opening.Kind == "window") {
				stops = append(stops, opening.Offset, opening.Offset+opening.Width)
			}
		}
		sort.Float64s(stops)
		t := -thick - offset
		a, b := wall.At(0, t), wall.At(wall.Length, t)
		s.add(`<polyline class="dim" points="%s"/>`, sh.poly(a, b))
		s.grow(sh.x(a), sh.y(a))
		s.grow(sh.x(b), sh.y(b))
		for k, stop := range stops {
			s.add(`<polyline class="dim" points="%s"/>`, sh.poly(wall.At(stop, t-tick), wall.At(stop, t+tick)))
			if k == 0 || stop-stops[k-1] < 1e-6 {
				continue
			}
			mid := wall.At((stop+stops[k-1])/2, t-0.09)
			angle := math.Atan2(-wall.Dir.Y, wall.Dir.X) * 180 / math.Pi
			if angle > 90 || angle < -90 {
				angle += 180
			}
			s.add(`<text class="dim-text" x="%.1f" y="%.1f" transform="rotate(%.1f %.1f %.1f)" dominant-baseline="central">%d</text>`,
				sh.x(mid), sh.y(mid), angle, sh.x(mid), sh.y(mid), int(math.Round((stop-stops[k-1])*1000)))
		}
		letter := wall.At(wall.Length/2, -thick-letterOffset)
		s.grow(sh.x(letter)-90, sh.y(letter)-90)
		s.grow(sh.x(letter)+90, sh.y(letter)+90)
		s.add(`<circle class="letter-ring" cx="%.1f" cy="%.1f" r="85"/><text class="letter" x="%.1f" y="%.1f">%s</text>`,
			sh.x(letter), sh.y(letter), sh.x(letter), sh.y(letter), plan.WallName(i))
	}
}

// quad is a face of the scene seen from the room on a wall's elevation: its corners across the wall and up,
// and how far it stands from the wall.
type quad struct {
	points [4][2]float64
	depth  float64
	fill   string
	object *scene.Object
}

// Elevation is a wall seen from inside the room: the faces of its openings, its runs and what hangs on it
// that face the room, nearest drawn last, with the module widths below and the heights at the side.
func Elevation(cat *catalog.Catalog, spec *plan.Spec, a *plan.Analysis, sc *scene.Scene, wall int) string {
	w := a.Walls[wall]
	height := spec.Room.Height
	onWall := map[int]bool{}
	for r, run := range spec.Runs {
		onWall[r] = run.Wall == wall
	}
	var quads []quad
	normal := scene.Vec3{X: w.Normal.X, Y: w.Normal.Y}
	for _, o := range sc.Objects {
		if !(o.Wall == wall && o.ID != fmt.Sprintf("wall:%d", wall) && o.ID != fmt.Sprintf("shell:%d", wall) || o.Run >= 0 && onWall[o.Run]) {
			continue
		}
		for _, m := range o.Meshes {
			if !m.Quads || m.Unseen {
				continue
			}
			for v := 0; v+3 < len(m.Positions)/3; v += 4 {
				n := scene.Vec3{X: float64(m.Normals[3*v]), Y: float64(m.Normals[3*v+1]), Z: float64(m.Normals[3*v+2])}
				if n.Dot(normal) < 0.98 {
					continue
				}
				var q quad
				for k := range 4 {
					p := geom.Vec2{X: float64(m.Positions[3*(v+k)]), Y: float64(m.Positions[3*(v+k)+1])}
					local := p.Sub(w.A)
					q.points[k] = [2]float64{(w.Length - local.Dot(w.Dir)) * 1000, (height - float64(m.Positions[3*(v+k)+2])) * 1000}
					q.depth = local.Dot(w.Normal)
				}
				q.fill, q.object = sc.Materials[m.Material].Colour, o
				quads = append(quads, q)
			}
		}
	}
	sort.SliceStable(quads, func(i, j int) bool { return quads[i].depth < quads[j].depth })
	s := &svg{minX: 0, minY: 0, maxX: w.Length * 1000, maxY: height * 1000}
	s.add(`<rect class="thin" x="0" y="0" width="%.0f" height="%.0f"/>`, w.Length*1000, height*1000)
	group := ""
	for _, q := range quads {
		key := q.object.ID
		if key != group {
			if group != "" {
				s.add(`</g>`)
			}
			s.add(`<g class="face-group" data-id="%s" data-run="%d" data-index="%d"><title>%s</title>`, html.EscapeString(q.object.ID), q.object.Run, q.object.Index, html.EscapeString(q.object.Label))
			group = key
		}
		s.add(`<polygon class="face" fill="%s" fill-opacity="0.45" points="%.1f,%.1f %.1f,%.1f %.1f,%.1f %.1f,%.1f"/>`, q.fill,
			q.points[0][0], q.points[0][1], q.points[1][0], q.points[1][1], q.points[2][0], q.points[2][1], q.points[3][0], q.points[3][1])
	}
	if group != "" {
		s.add(`</g>`)
	}
	s.add(`<line class="line" x1="0" y1="%.0f" x2="%.0f" y2="%.0f" stroke-width="16"/>`, height*1000, w.Length*1000, height*1000)
	// Module widths along the floor.
	var stops []float64
	for _, p := range a.Placed {
		if onWall[p.Run] {
			stops = append(stops, (w.Length-p.S0)*1000, (w.Length-p.S1)*1000)
		}
	}
	chain(s, stops, height*1000+260, true)
	k := cat.Kitchen
	chain(s, []float64{0, k.Base.Plinth * 1000, (k.Base.Plinth + k.Base.Carcass) * 1000, k.WorktopTop() * 1000, k.WallBottom() * 1000, k.TopLine() * 1000, height * 1000},
		w.Length*1000+260, false)
	s.add(`<text class="title" x="0" y="-180">Wall %s · %d mm</text>`, plan.WallName(wall), int(math.Round(w.Length*1000)))
	s.grow(0, -320)
	return s.done(150)
}

// chain draws a dimension chain through stops: along the floor at y (across), or up the side at x.
func chain(s *svg, stops []float64, at float64, across bool) {
	stops = uniq(stops)
	if len(stops) < 2 {
		return
	}
	const tick = 40
	if across {
		s.add(`<line class="dim" x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f"/>`, stops[0], at, stops[len(stops)-1], at)
	}
	for i, stop := range stops {
		if across {
			s.add(`<line class="dim" x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f"/>`, stop, at-tick, stop, at+tick)
		}
		if i == 0 {
			continue
		}
		size := int(math.Round(stop - stops[i-1]))
		mid := (stop + stops[i-1]) / 2
		if across {
			s.add(`<text class="dim-text" x="%.1f" y="%.1f">%d</text>`, mid, at-60, size)
		}
	}
	if !across {
		height := stops[len(stops)-1]
		s.add(`<line class="dim" x1="%.1f" y1="0" x2="%.1f" y2="%.1f"/>`, at, at, height)
		for i, stop := range stops {
			y := height - stop
			s.add(`<line class="dim" x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f"/>`, at-tick, y, at+tick, y)
			if i > 0 {
				s.add(`<text class="dim-text" x="%.1f" y="%.1f" text-anchor="start" dominant-baseline="central">%d</text>`, at+70, height-(stop+stops[i-1])/2, int(math.Round(stop-stops[i-1])))
			}
		}
		s.grow(at+420, 0)
		return
	}
	s.grow(stops[0], at+60)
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
