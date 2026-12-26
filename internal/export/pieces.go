package export

import (
	"cmp"
	"html"
	"math"
	"slices"

	"github.com/Akaiko1/magicrooms/internal/catalog"
	"github.com/Akaiko1/magicrooms/internal/geom"
	"github.com/Akaiko1/magicrooms/internal/plan"
)

// pieces draws the things of furniture.yaml on the plan: what lies on the floor first, then the chairs, which go under a
// table, the rest from the lowest up. One that hangs over the height the plan is cut at (rooms.yaml, plan_cut) is
// dashed, as all that is overhead.
func pieces(s *svg, sh sheet, cat *catalog.Catalog, a *plan.Analysis) {
	level := func(p plan.Stood) int {
		switch {
		case p.Lies():
			return 0
		case p.Made.Seat > 0:
			return 1
		}
		return 2
	}
	order := slices.Clone(a.Pieces)
	slices.SortStableFunc(order, func(p, q plan.Stood) int {
		return cmp.Or(cmp.Compare(level(p), level(q)), cmp.Compare(p.Z0, q.Z0))
	})
	for _, p := range order {
		d := symbol{s: s, sh: sh, Stood: p, w: p.Box.Length, d: p.Box.Depth}
		group := "item piece-item"
		if p.Made.Stand == catalog.StandWall {
			group += " hung" // the page takes the pointer to it over what stands under it
		}
		s.add(`<g class="%s" data-item="%d"><title>%s, %.0f × %.0f mm</title>`, group, p.Item, html.EscapeString(p.Made.Name), d.w*1000, d.d*1000)
		class := "small"
		switch over := p.Z0 >= cat.PlanCut-1e-6; {
		case over:
			class = "upper piece-over"
		case p.Lies():
			class = "rug"
		case p.Made.Form == "tv":
			class = "piece-dark"
		case p.Made.Form == "cabinet" && p.Z1 > cat.PlanCut || p.Made.Form == "shelves" && p.Z1 > cat.PlanCut:
			class = "module tall"
		case p.Made.Form == "table" || p.Made.Form == "bed" || p.Made.Form == "cot":
			class = "table"
		}
		s.add(`<polygon class="%s" points="%s"/>`, class, sh.poly(p.Outline...))
		if p.Z0 < cat.PlanCut {
			d.draw()
		}
		s.add(`</g>`)
	}
}

// symbol is a thing being drawn on the plan: w wide and d deep, from its back on the left.
type symbol struct {
	plan.Stood
	s    *svg
	sh   sheet
	w, d float64
}

// at is a point of it, from its left and from its back; at its other side where it is mirrored.
func (d symbol) at(s, t float64) geom.Vec2 {
	if d.Mirrored {
		s = d.w - s
	}
	return d.Box.Origin.Add(d.Box.Dir.Scale(s)).Add(d.Box.Dir.Left().Scale(t))
}

func (d symbol) line(points ...[2]float64) {
	at := make([]geom.Vec2, len(points))
	for i, p := range points {
		at[i] = d.at(p[0], p[1])
	}
	d.s.add(`<polyline class="thin" points="%s"/>`, d.sh.poly(at...))
}

func (d symbol) rect(s0, s1, t0, t1 float64) {
	if s1 > s0 && t1 > t0 {
		d.line([2]float64{s0, t0}, [2]float64{s1, t0}, [2]float64{s1, t1}, [2]float64{s0, t1}, [2]float64{s0, t0})
	}
}

func (d symbol) oval(s, t, across, deep float64) {
	c := d.at(s, t)
	d.s.add(`<ellipse class="thin" cx="%.1f" cy="%.1f" rx="%.1f" ry="%.1f" transform="rotate(%.2f %.1f %.1f)"/>`,
		d.sh.x(c), d.sh.y(c), across*1000, deep*1000, sheetAngle(d.Box.Dir), d.sh.x(c), d.sh.y(c))
}

// draw is what tells it from the others, by its form, inside its outline.
func (d symbol) draw() {
	mid, deep := d.w/2, d.d
	switch made := d.Made; made.Form {
	case "bath":
		if made.Shape == catalog.ShapeRectangle {
			d.rect(0.06, d.w-0.06, 0.06, deep-0.06)
		} else {
			d.oval(mid, deep/2, mid-0.06, deep/2-0.06)
		}
		d.oval(math.Min(0.22, d.w/4), deep/2, 0.025, 0.025)
	case "shower":
		r := math.Min(d.w, deep) / 2
		for _, to := range [][2]float64{{0, 0}, {d.w, 0}, {0, deep}} {
			d.line([2]float64{r, r}, to)
		}
		if made.Shape == catalog.ShapeRectangle {
			d.line([2]float64{r, r}, [2]float64{d.w, deep})
		}
		d.oval(r, r, 0.05, 0.05)
	case "basin", "vanity":
		across := math.Min(d.w-0.08, 0.52) / 2
		d.oval(mid, deep*0.56, across, deep*0.32)
		d.oval(mid, deep*0.12, 0.022, 0.022)
	case "toilet", "bidet":
		back := 0.0
		if made.Form == "toilet" && !d.Hangs() {
			back = math.Min(0.18, deep*0.3)
			d.line([2]float64{0, back}, [2]float64{d.w, back})
		}
		d.oval(mid, (back+deep)/2, d.w*0.36, (deep-back)*0.42)
	case "washer", "dryer":
		d.oval(mid, deep*0.46, math.Min(d.w, deep)*0.32, math.Min(d.w, deep)*0.32)
		d.line([2]float64{0, deep - 0.05}, [2]float64{d.w, deep - 0.05})
	case "bed":
		d.line([2]float64{0, 0.07}, [2]float64{d.w, 0.07})
		pillows := 1
		if d.w >= 1.35 {
			pillows = 2
		}
		wide := d.w / float64(pillows)
		for i := range pillows {
			d.rect(wide*float64(i)+0.08, wide*float64(i+1)-0.08, 0.14, 0.52)
		}
		d.line([2]float64{0, 0.66}, [2]float64{d.w, 0.66})
		d.line([2]float64{0, 0.86}, [2]float64{d.w, 0.66})
	case "cot":
		d.rect(0.05, d.w-0.05, 0.05, deep-0.05)
		d.rect(0.12, d.w-0.12, 0.12, 0.36)
	case "sofa":
		d.sofa()
	case "chair":
		d.line([2]float64{0, deep * 0.16}, [2]float64{d.w, deep * 0.16})
	case "cabinet":
		d.line([2]float64{0, deep - 0.03}, [2]float64{d.w, deep - 0.03})
		if d.Z1 > hanging {
			d.line([2]float64{0.04, deep / 2}, [2]float64{d.w - 0.04, deep / 2}) // its rail
		}
	case "shelves":
		d.line([2]float64{0, 0}, [2]float64{d.w, deep})
	case "lamp":
		d.oval(mid, deep/2, d.w*0.15, deep*0.15)
		d.line([2]float64{0, deep / 2}, [2]float64{d.w, deep / 2})
		d.line([2]float64{mid, 0}, [2]float64{mid, deep})
	case "plant":
		for k := range 8 {
			v := geom.FromAngle(45 * float64(k))
			d.line([2]float64{mid + v.X*d.w*0.1, deep/2 + v.Y*deep*0.1}, [2]float64{mid + v.X*d.w*0.42, deep/2 + v.Y*deep*0.42})
		}
	case "rug":
		if made.Shape == catalog.ShapeRectangle {
			d.rect(0.08, d.w-0.08, 0.08, deep-0.08)
		} else {
			d.oval(mid, deep/2, mid-0.08, deep/2-0.08)
		}
	case "basket":
		d.oval(mid, deep/2, d.w*0.3, deep*0.3)
	}
}

// hanging is how high a cabinet is that clothes hang in.
const hanging = 1.60

// sofa: its back, its arm rests, its cushions side by side.
func (d symbol) sofa() {
	deep := d.Made.Depth
	back, rest := math.Min(0.22, deep*0.25), math.Min(0.18, d.w*0.18)
	end := d.w - rest
	if corner := d.d > deep+1e-6; corner {
		end = d.w - deep
		d.line([2]float64{rest, back}, [2]float64{d.w - back, back}, [2]float64{d.w - back, d.d})
		d.line([2]float64{end, back}, [2]float64{end, deep})
	} else {
		d.line([2]float64{rest, back}, [2]float64{end, back})
		d.line([2]float64{end, 0}, [2]float64{end, deep})
	}
	d.line([2]float64{rest, 0}, [2]float64{rest, deep})
	n := max(1, int(math.Round((end-rest)/0.75)))
	for i := 1; i < n; i++ {
		s := rest + (end-rest)*float64(i)/float64(n)
		d.line([2]float64{s, back}, [2]float64{s, deep})
	}
}
