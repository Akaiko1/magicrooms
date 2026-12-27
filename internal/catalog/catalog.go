// Package catalog loads the planner's settings: point classes, standard dimensions and planning rules,
// cabinet modules, appliances, materials, finishes, textures and room shapes. Every file is read strictly:
// an unknown key or a wrong value is an error that names the file and the key.
package catalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Catalog is everything the catalog folder says.
type Catalog struct {
	Dir           string                 `json:"-"`
	Classes       []Class                `json:"classes"`
	Kitchen       Kitchen                `json:"kitchen"`
	Modules       []Module               `json:"modules"`
	Zones         Ordered[string]        `json:"zones"` // the names of the appliances' work zones
	Appliances    Ordered[ApplianceKind] `json:"appliances"`
	Materials     map[string]Material    `json:"materials"`
	Finishes      Ordered[Surface]       `json:"finishes"`
	Colours       []NamedColour          `json:"colours"`
	Textures      []Texture              `json:"textures"`
	Shapes        []Shape                `json:"shapes"`
	Height        Param                  `json:"height"`
	WallThickness float64                `json:"wall_thickness"`
	PlanCut       float64                `json:"plan_cut"` // how high the plan is drawn at: a niche across it is cut, any other dashed
	Openings      map[string]OpeningKind `json:"openings"`
	Blocks        *Blocks                `json:"blocks"` // nil in a catalog of an earlier version: the planner offers none
	Spaces        []Space                `json:"spaces"`
	Groups        Ordered[string]        `json:"groups"` // the names of the tray's headings the furniture is under (furniture.yaml)
	Rules         FurnitureRules         `json:"rules"`  // furniture.yaml's
	// ItemSurfaces are the finished surfaces each kind of furniture shows (set on loading: ItemSurfaces).
	ItemSurfaces map[string][]string `json:"item_surfaces"`
	classByKey   map[string]Class
	moduleByID   map[string]Module
	textureByID  map[string]Texture
}

// Class is a point class.
type Class struct {
	ID     int    `yaml:"id" json:"id"`
	Key    string `yaml:"key" json:"key"`
	Name   string `yaml:"name" json:"name"`
	Colour string `yaml:"colour" json:"colour"`
}

// Kitchen holds the standard dimensions and the planning rules (kitchen.yaml).
type Kitchen struct {
	Base struct {
		Plinth        float64    `yaml:"plinth" json:"plinth"`
		PlinthSetback float64    `yaml:"plinth_setback" json:"plinth_setback"`
		Carcass       float64    `yaml:"carcass" json:"carcass"`
		Depth         float64    `yaml:"depth" json:"depth"`
		Front         float64    `yaml:"front" json:"front"`
		Gap           float64    `yaml:"gap" json:"gap"`
		MaxDoor       float64    `yaml:"max_door" json:"max_door"`
		Drawers       [2]float64 `yaml:"drawers" json:"drawers"`
	} `yaml:"base" json:"base"`
	Worktop struct {
		Thickness   float64 `yaml:"thickness" json:"thickness"`
		Depth       float64 `yaml:"depth" json:"depth"`
		IslandDepth float64 `yaml:"island_depth" json:"island_depth"`
		WallGap     float64 `yaml:"wall_gap" json:"wall_gap"`
	} `yaml:"worktop" json:"worktop"`
	WallCabinet struct {
		Height       float64 `yaml:"height" json:"height"`
		Depth        float64 `yaml:"depth" json:"depth"`
		AboveWorktop float64 `yaml:"above_worktop" json:"above_worktop"`
		Shelf        float64 `yaml:"shelf" json:"shelf"`
		ShelfAt      float64 `yaml:"shelf_at" json:"shelf_at"`
		ShelfRoom    float64 `yaml:"shelf_room" json:"shelf_room"`
		ShelfStep    float64 `yaml:"shelf_step" json:"shelf_step"`
	} `yaml:"wall_cabinet" json:"wall_cabinet"`
	Rail Rail `yaml:"rail" json:"rail"`
	Tall struct {
		Depth float64 `yaml:"depth" json:"depth"`
	} `yaml:"tall" json:"tall"`
	Handle struct {
		Length    float64 `yaml:"length" json:"length"`
		Thickness float64 `yaml:"thickness" json:"thickness"`
		Standoff  float64 `yaml:"standoff" json:"standoff"`
	} `yaml:"handle" json:"handle"`
	Sizes  Sizes `yaml:"sizes" json:"sizes"`
	Filler struct {
		Min float64 `yaml:"min" json:"min"`
		Max float64 `yaml:"max" json:"max"`
	} `yaml:"filler" json:"filler"`
	Hood struct {
		AboveElectric float64 `yaml:"above_electric" json:"above_electric"`
		AboveGas      float64 `yaml:"above_gas" json:"above_gas"`
		Height        float64 `yaml:"height" json:"height"`
		Depth         float64 `yaml:"depth" json:"depth"`
	} `yaml:"hood" json:"hood"`
	Arrange struct {
		PreferredWidth float64   `yaml:"preferred_width" json:"preferred_width"`
		CornerDoor     float64   `yaml:"corner_door" json:"corner_door"`
		Landing        float64   `yaml:"landing" json:"landing"`
		Prep           float64   `yaml:"prep" json:"prep"`
		IslandLengths  []float64 `yaml:"island_lengths" json:"island_lengths"`
		Grid           float64   `yaml:"grid" json:"grid"`
		Units          Units     `yaml:"units" json:"units"`
		Table          string    `yaml:"table" json:"table"`
	} `yaml:"arrange" json:"arrange"`
	Edit struct {
		Grid   float64 `yaml:"grid" json:"grid"`
		Fine   float64 `yaml:"fine" json:"fine"`
		Magnet float64 `yaml:"magnet" json:"magnet"`
		Island float64 `yaml:"island" json:"island"`
	} `yaml:"edit" json:"edit"`
	Chair struct {
		Width float64 `yaml:"width" json:"width"`
		Depth float64 `yaml:"depth" json:"depth"`
		Seat  float64 `yaml:"seat" json:"seat"`
		Back  float64 `yaml:"back" json:"back"`
		Tuck  float64 `yaml:"tuck" json:"tuck"`
	} `yaml:"chair" json:"chair"`
	Table struct {
		Top   float64 `yaml:"top" json:"top"`
		Under float64 `yaml:"under" json:"under"`
		Leg   float64 `yaml:"leg" json:"leg"`
	} `yaml:"table" json:"table"`
	Bench struct {
		Seat      float64 `yaml:"seat" json:"seat"`
		SeatDepth float64 `yaml:"seat_depth" json:"seat_depth"`
		TableOver float64 `yaml:"table_over" json:"table_over"`
		Table     string  `yaml:"table" json:"table"`
	} `yaml:"bench" json:"bench"`
	Bar       Bar       `yaml:"bar" json:"bar"`
	Rules     Rules     `yaml:"rules" json:"rules"`
	Documents Documents `yaml:"documents" json:"-"`
}

// Documents are the sheets of a plan's project documents, the PDF files of an export (export.Documents): mm of paper.
type Documents struct {
	DrawingSheet [2]float64 `yaml:"drawing_sheet"` // a drawing's sheet, wide by high
	ListSheet    [2]float64 `yaml:"list_sheet"`    // the specification's
	Margin       float64    `yaml:"margin"`        // from a sheet's edge to its frame
	TitleBlock   float64    `yaml:"title_block"`   // the title block's height, along the frame's foot
	Scales       []float64  `yaml:"scales"`        // 1:n a drawing may be drawn at, the larger first
}

// check says what of the documents' sheets cannot be: each leaves room inside its frame over its title block, and the
// scales go from the largest down.
func (d Documents) check() error {
	for _, value := range []struct {
		key    string
		number float64
	}{{"documents.margin", d.Margin}, {"documents.title_block", d.TitleBlock}} {
		if err := positive(KitchenFile, value.key, value.number); err != nil {
			return err
		}
	}
	for _, sheet := range []struct {
		key  string
		size [2]float64
	}{{"documents.drawing_sheet", d.DrawingSheet}, {"documents.list_sheet", d.ListSheet}} {
		if least := 2*d.Margin + d.TitleBlock; !(sheet.size[0] > least && sheet.size[1] > least) {
			return fileError(KitchenFile, sheet.key, "%v: wide and high, each more than the margins and the title block, %g", sheet.size, least)
		}
	}
	if len(d.Scales) == 0 || slices.ContainsFunc(d.Scales, func(n float64) bool { return !(n > 0) }) || !slices.IsSorted(d.Scales) {
		return fileError(KitchenFile, "documents.scales", "%v: one or more, each above 0, the larger scale (the smaller n) first", d.Scales)
	}
	return nil
}

// FinishName is what a finish is called: its texture's name, its colour's, either, or both (finishes.js, name).
func (cat *Catalog) FinishName(finish Finish) string {
	var parts []string
	if finish.Texture != "" {
		name := finish.Texture
		if texture, ok := cat.Texture(finish.Texture); ok {
			name = texture.Name
		}
		parts = append(parts, name)
	}
	if finish.Colour != "" {
		shade := strings.ToUpper(finish.Colour)
		for _, named := range cat.Colours {
			if strings.EqualFold(named.Colour, finish.Colour) {
				shade = named.Name
				break
			}
		}
		parts = append(parts, shade)
	}
	return strings.Join(parts, " · ")
}

// Sizes are the sizes a unit of a row, a table or a bench can be given by hand.
type Sizes struct {
	Base    Limits  `yaml:"base" json:"base"`
	Tall    Limits  `yaml:"tall" json:"tall"`
	Free    Limits  `yaml:"free" json:"free"`
	Wall    Limits  `yaml:"wall" json:"wall"`
	Table   Limits  `yaml:"table" json:"table"`
	Bench   Limits  `yaml:"bench" json:"bench"`
	Bar     Limits  `yaml:"bar" json:"bar"`           // an L-shaped counter's other arm (side) as long as its width may be
	Small   Limits  `yaml:"small" json:"small"`       // a small appliance's
	WallGap float64 `yaml:"wall_gap" json:"wall_gap"` // the farthest a unit's back stands off its wall
	// CornerFront is how much longer each arm of a corner unit of two walls (Module.TwoWalls) is than the unit is deep, at
	// least: the front its doors take along each wall.
	CornerFront float64 `yaml:"corner_front" json:"corner_front"`
}

// Limits are the least and the most each size can be.
type Limits struct {
	Width  Range  `yaml:"width" json:"width"`
	Depth  Range  `yaml:"depth" json:"depth"`
	Height *Range `yaml:"height" json:"height"` // optional in YAML, normalized by Load before use
}

// Range is the least and the most of a size, metres.
type Range [2]float64

// Holds says whether a size is in the range.
func (r Range) Holds(size float64) bool { return size >= r[0]-1e-6 && size <= r[1]+1e-6 }

// Of are the limits of a row of units.
func (s Sizes) Of(row string) Limits {
	switch row {
	case RowTall:
		return s.Tall
	case RowFree:
		return s.Free
	case RowWall:
		return s.Wall
	}
	return s.Base
}

// Units are the units the arrangement places, for each job the module that does it, or None.
type Units struct {
	Sink       string `yaml:"sink" json:"sink"`
	Hob        string `yaml:"hob" json:"hob"`
	Dishwasher string `yaml:"dishwasher" json:"dishwasher"`
	Washer     string `yaml:"washer" json:"washer"`
	Fridge     string `yaml:"fridge" json:"fridge"`
	OvenColumn string `yaml:"oven_column" json:"oven_column"`
	Hood       string `yaml:"hood" json:"hood"`
}

// WorktopTop is the height of the worktop's upper face.
func (k Kitchen) WorktopTop() float64 {
	return k.Base.Plinth + k.Base.Carcass + k.Worktop.Thickness
}

// WallBottom is the height of the wall cabinets' lower face.
func (k Kitchen) WallBottom() float64 { return k.WorktopTop() + k.WallCabinet.AboveWorktop }

// TopLine is the height of the wall cabinets' and the tall units' tops.
func (k Kitchen) TopLine() float64 { return k.WallBottom() + k.WallCabinet.Height }

// ShelfBottom is how high an open shelf's board hangs as it comes; BoardTop is the top of a board hung from a height,
// what its distance from the ceiling is measured to.
func (k Kitchen) ShelfBottom() float64 {
	return k.WallBottom() + k.WallCabinet.ShelfAt*k.WallCabinet.Height
}
func (k Kitchen) BoardTop(bottom float64) float64 { return bottom + k.WallCabinet.Shelf }

// shelfHeight is the room an open shelf takes up from its board's underside: the board and the room kept over it for
// what stands on it (wall_cabinet.shelf_room); in a catalog that does not say how much, up to the wall cabinets' tops.
func (k Kitchen) shelfHeight() float64 {
	if k.WallCabinet.ShelfRoom > 0 {
		return k.WallCabinet.Shelf + k.WallCabinet.ShelfRoom
	}
	return k.TopLine() - k.ShelfBottom()
}

// Rail is a utensil rail on the wall over the worktop (kitchen.yaml, rail): a tube so thick, its middle so far off the
// wall, with hooks so far down and one at least every HookEvery. At is how high its top hangs over the worktop as it
// comes, Lowest how near the worktop its hooks may come.
type Rail struct {
	Tube      float64 `yaml:"tube" json:"tube"`
	OffWall   float64 `yaml:"off_wall" json:"off_wall"`
	Hook      float64 `yaml:"hook" json:"hook"`
	HookEvery float64 `yaml:"hook_every" json:"hook_every"`
	At        float64 `yaml:"at" json:"at"`
	Lowest    float64 `yaml:"lowest" json:"lowest"`
}

// Depth is how far from the wall a rail reaches, its hooks before its tube, Height how high it is with them.
func (r Rail) Depth() float64  { return r.OffWall + 1.5*r.Tube }
func (r Rail) Height() float64 { return r.Tube + r.Hook }

// check says whether a kitchen's rail is one that can be hung.
func (r Rail) check() error {
	for _, value := range []struct {
		key    string
		number float64
	}{{"rail.tube", r.Tube}, {"rail.off_wall", r.OffWall}, {"rail.hook", r.Hook}, {"rail.hook_every", r.HookEvery}, {"rail.at", r.At}} {
		if err := positive(KitchenFile, value.key, value.number); err != nil {
			return err
		}
	}
	if !(r.Lowest >= 0) || r.Lowest+r.Height() > r.At {
		return fileError(KitchenFile, "rail.lowest", "%g: 0 or more, and with the rail's height of %g no more than rail.at, %g", r.Lowest, r.Height(), r.At)
	}
	return nil
}

// Rules are the planning rules (kitchen.yaml, rules).
type Rules struct {
	Aisle                 float64    `yaml:"aisle" json:"aisle"`
	AisleTwoCooks         float64    `yaml:"aisle_two_cooks" json:"aisle_two_cooks"`
	Walkway               float64    `yaml:"walkway" json:"walkway"`
	TriangleLeg           [2]float64 `yaml:"triangle_leg" json:"triangle_leg"`
	TriangleTotal         float64    `yaml:"triangle_total" json:"triangle_total"`
	LandingSink           [2]float64 `yaml:"landing_sink" json:"landing_sink"`
	LandingHob            [2]float64 `yaml:"landing_hob" json:"landing_hob"`
	LandingFridge         float64    `yaml:"landing_fridge" json:"landing_fridge"`
	Prep                  float64    `yaml:"prep" json:"prep"`
	DishwasherToSink      float64    `yaml:"dishwasher_to_sink" json:"dishwasher_to_sink"`
	SinkToRiser           float64    `yaml:"sink_to_riser" json:"sink_to_riser"`
	DoorClearance         float64    `yaml:"door_clearance" json:"door_clearance"`
	Seating               float64    `yaml:"seating" json:"seating"`
	WindowSillOverWorktop float64    `yaml:"window_sill_over_worktop" json:"window_sill_over_worktop"`
	BoilerToHob           float64    `yaml:"boiler_to_hob" json:"boiler_to_hob"`
	BoilerFront           float64    `yaml:"boiler_front" json:"boiler_front"`
	ArchWay               float64    `yaml:"arch_way" json:"arch_way"` // none in a catalog of an earlier version: not checked
	BarOverhang           float64    `yaml:"bar_overhang" json:"bar_overhang"`
	BarSpan               float64    `yaml:"bar_span" json:"bar_span"`
	OverRadiator          float64    `yaml:"over_radiator" json:"over_radiator"`
	BarKnees              []KneeRoom `yaml:"bar_knees" json:"bar_knees"`
	// A socket's or a switch's side from a sink's or a hob's cut-out along their wall, the plate over the worktop.
	SocketToSink float64 `yaml:"socket_to_sink" json:"socket_to_sink"`
	SocketToHob  float64 `yaml:"socket_to_hob" json:"socket_to_hob"`
	SwitchToDoor float64 `yaml:"switch_to_door" json:"switch_to_door"` // where the page puts a new one: from the door's opening
}

// KneeRoom is how deep the room for the knees under a counter as high as Height wants to be, before each seat.
type KneeRoom struct {
	Height float64 `yaml:"height" json:"height"`
	Depth  float64 `yaml:"depth" json:"depth"`
}

// KneesWanted is the knee room wanted under a counter of a height: that of the nearest height rules.bar_knees gives.
func (r Rules) KneesWanted(height float64) float64 {
	best := r.BarKnees[0]
	for _, knees := range r.BarKnees[1:] {
		if math.Abs(knees.Height-height) < math.Abs(best.Height-height) {
			best = knees
		}
	}
	return best.Depth
}

// Bar is how a bar counter (appliances.yaml, bar) is made: its top, the legs it can stand on, the brackets that hold it
// at a wall, and its bar stools.
type Bar struct {
	Top      float64 `yaml:"top" json:"top"` // how thick its top is
	MostLegs int     `yaml:"most_legs" json:"most_legs"`
	Legs     []Leg   `yaml:"legs" json:"legs"`
	Bracket  struct {
		Every  float64 `yaml:"every" json:"every"`   // the most from one to the next along a wall
		In     float64 `yaml:"in" json:"in"`         // the end ones in from the ends of the stretch at the wall
		Depth  float64 `yaml:"depth" json:"depth"`   // from the wall, under the top
		Height float64 `yaml:"height" json:"height"` // down from the top's underside
		Thick  float64 `yaml:"thick" json:"thick"`
		Reach  float64 `yaml:"reach" json:"reach"` // the farthest the counter's edge may stand off the wall and be held
	} `yaml:"bracket" json:"bracket"`
	Stool struct {
		Width float64 `yaml:"width" json:"width"` // its round seat across, as wide as the floor it takes
		Below float64 `yaml:"below" json:"below"` // its seat under the counter's top
		Tuck  float64 `yaml:"tuck" json:"tuck"`   // share of its width under the top when pushed in, as the planner puts them
		Space float64 `yaml:"space" json:"space"` // of the counter's front each stool takes
	} `yaml:"stool" json:"stool"`
}

// Leg is a kind of leg a bar counter stands on: a round pipe (Size across), a square post (Size a side) or an end panel
// (Size thick, as deep as the counter), In from the counter's end to the middle of the leg at that end; Ceiling: it goes
// up through the top to the ceiling.
type Leg struct {
	ID      string  `yaml:"id" json:"id"`
	Name    string  `yaml:"name" json:"name"`
	Shape   string  `yaml:"shape" json:"shape"`
	Size    float64 `yaml:"size" json:"size"`
	In      float64 `yaml:"in" json:"in"`
	Ceiling bool    `yaml:"ceiling" json:"ceiling,omitempty"`
}

// The shapes of a leg.
const (
	LegRound  = "round"
	LegSquare = "square"
	LegPanel  = "panel"
)

// LegShapes are the shapes of a leg.
var LegShapes = []string{LegRound, LegSquare, LegPanel}

// Leg is the kind of leg of an id, and whether there is one.
func (b Bar) Leg(id string) (Leg, bool) {
	for _, leg := range b.Legs {
		if leg.ID == id {
			return leg, true
		}
	}
	return Leg{}, false
}

// Module is a cabinet module (modules.yaml).
type Module struct {
	ID     string            `yaml:"id" json:"id"`
	Name   string            `yaml:"name" json:"name"`
	Class  string            `yaml:"class" json:"class"`
	Row    string            `yaml:"row" json:"row"`
	Front  string            `yaml:"front" json:"front"`
	Holds  string            `yaml:"holds" json:"holds,omitempty"`
	Models []string          `yaml:"models" json:"models,omitempty"` // of what it holds; the first it comes with
	Also   map[string]string `yaml:"also" json:"also,omitempty"`     // kind: model of what else it holds
	Widths []float64         `yaml:"widths" json:"widths,omitempty"`
	Corner CornerShape       `yaml:"corner" json:"corner,omitempty"`
	Filler bool              `yaml:"filler" json:"filler,omitempty"`
	Upper  string            `yaml:"upper" json:"upper"` // the wall module the arrangement hangs above it, or None
	// Heights are the heights a unit of it may be given, where not its row's (kitchen.yaml sizes).
	Heights *Range `yaml:"heights" json:"-"`
	// The room it takes under its body and over it, for its pipes and its flue: they go to the wall behind it.
	Below float64 `yaml:"below" json:"below,omitempty"`
	Above float64 `yaml:"above" json:"above,omitempty"`
	// Worked out on loading: the sizes a unit of it may be given (Limits: its row's, a filler's widths and its own
	// heights), the size the unit comes in with each of its models ("" for one that holds no appliance), what sets
	// its height when it cannot be given by hand, and how low it may hang when it may be hung at a height of its
	// own (an open shelf: as low as the wall cabinets; a rail: rail.lowest over the worktop), else 0.
	Limits   Limits   `yaml:"-" json:"limits"`
	Surfaces []string `yaml:"-" json:"surfaces"` // the finished surfaces a unit of it shows (Module.surfaces)
	// DoorFrom is a wall cabinet's that holds a microwave: the least height it has a door over each model at (set on
	// loading: MicrowaveAir, LeastDoor); Shows.
	DoorFrom map[string]float64 `yaml:"-" json:"door_from,omitempty"`
	Sizes    map[string]Size    `yaml:"-" json:"sizes"`
	HeightBy string             `yaml:"-" json:"height_by,omitempty"`
	Lowest   float64            `yaml:"-" json:"lowest,omitempty"`
}

// Size is how big a unit comes: across its wall, from its back to its front (a worktop included), from its
// bottom to its top, and how high over the floor its bottom is. Least is how wide it must be for what it holds.
type Size struct {
	Width  float64 `json:"width"`
	Depth  float64 `json:"depth"`
	Height float64 `json:"height"`
	Bottom float64 `json:"bottom"`
	Least  float64 `json:"least"`
}

// MarshalJSON gives the page, with the module itself, what it is (see AsModel, Chimney and OnFloor) and the model it
// comes with.
func (m Module) MarshalJSON() ([]byte, error) {
	type module Module
	return json.Marshal(struct {
		module
		Own      bool   `json:"own"`
		Chimney  bool   `json:"chimney"`
		Shelf    bool   `json:"shelf"`
		Rail     bool   `json:"rail"`
		Floor    bool   `json:"floor"`
		Model    string `json:"model"`
		TwoWalls bool   `json:"two_walls"`
	}{module(m), m.AsModel(), m.Chimney(), m.Shelf(), m.Rail(), OnFloor(m.Row), m.ModelID(""), m.TwoWalls()})
}

// CornerShape is how a corner unit goes round its corner (modules.yaml corner): a blind one stands at one wall, the
// run round the corner starting in front of its end; an L-shaped or a diagonal one takes the corner itself, an arm
// along each wall, its doors on the inside of the L or on the slant between the arms.
type CornerShape string

// The shapes of a corner unit.
const (
	CornerBlind    CornerShape = "blind"
	CornerL        CornerShape = "l"
	CornerDiagonal CornerShape = "diagonal"
)

// CornerShapes are the shapes of a corner unit, in the order of the form; CornerNames what each is called there.
var (
	CornerShapes = []CornerShape{CornerBlind, CornerL, CornerDiagonal}
	CornerNames  = map[CornerShape]string{CornerBlind: "Blind", CornerL: "L-shaped", CornerDiagonal: "Diagonal"}
)

// UnmarshalYAML reads a corner's shape, or true for a blind one: modules.yaml said so before there were others.
func (c *CornerShape) UnmarshalYAML(node *yaml.Node) error {
	var blind bool
	if node.Tag == "!!bool" && node.Decode(&blind) == nil {
		*c = ""
		if blind {
			*c = CornerBlind
		}
		return nil
	}
	var shape string
	if err := node.Decode(&shape); err != nil {
		return err
	}
	*c = CornerShape(shape)
	return nil
}

// Blind says whether the unit is a blind corner unit; TwoWalls whether it takes a corner itself, an arm along each
// wall round it as long as the unit is wide (an L-shaped or a diagonal corner unit).
func (m Module) Blind() bool    { return m.Corner == CornerBlind }
func (m Module) TwoWalls() bool { return m.Corner == CornerL || m.Corner == CornerDiagonal }

// ModelID is the model of what the unit holds: the one named, for "" the one it comes with.
func (m Module) ModelID(named string) string {
	if named == "" && len(m.Models) > 0 {
		return m.Models[0]
	}
	return named
}

// Size is the size the unit comes in with a model, "" for the one it comes with.
func (m Module) Size(model string) Size { return m.Sizes[m.ModelID(model)] }

// AsModel says whether the unit is an appliance standing or hanging on its own, as big as its model.
func (m Module) AsModel() bool { return m.Holds != "" && len(m.Widths) == 0 && !m.Filler }

// Chimney says whether the unit is a chimney hood, Shelf whether it is an open shelf, Rail whether it is a utensil rail.
func (m Module) Chimney() bool { return m.Holds == "hood" && m.Front == None }
func (m Module) Shelf() bool   { return m.Row == RowWall && m.Holds == "" && m.Front == None }
func (m Module) Rail() bool    { return m.Front == FrontHooks }

// Rows of modules.
const (
	RowBase = "base"
	RowTall = "tall"
	RowFree = "free"
	RowWall = "wall"
)

// OnFloor says whether a module of the row stands on the floor.
func OnFloor(row string) bool { return row != RowWall }

// ApplianceKind is one kind of appliance, the kitchen zone it belongs to and its models (appliances.yaml).
type ApplianceKind struct {
	Zone    string      `yaml:"zone" json:"zone,omitempty"`
	Options []Appliance `yaml:"options" json:"options"`
}

// Appliance is one option of a kind.
type Appliance struct {
	ID           string  `yaml:"id" json:"id"`
	Name         string  `yaml:"name" json:"name"`
	Width        float64 `yaml:"width" json:"width,omitempty"`
	Depth        float64 `yaml:"depth" json:"depth,omitempty"`
	Height       float64 `yaml:"height" json:"height,omitempty"`
	Module       float64 `yaml:"module" json:"module,omitempty"`
	Fuel         string  `yaml:"fuel" json:"fuel,omitempty"`
	Zones        int     `yaml:"zones" json:"zones,omitempty"`
	Freestanding bool    `yaml:"freestanding" json:"freestanding,omitempty"`
	Place        string  `yaml:"place" json:"place,omitempty"`
	BuiltIn      bool    `yaml:"built_in" json:"built_in,omitempty"`
	Doors        int     `yaml:"doors" json:"doors,omitempty"`
	// A built-in fridge's: a freezer under it, behind a front of its own. FreezerSaid is what appliances.yaml says;
	// a catalog of an earlier version said nothing, and its only built-in fridge had one (set on loading).
	FreezerSaid *bool  `yaml:"freezer" json:"-"`
	Freezer     bool   `yaml:"-" json:"freezer,omitempty"`
	Bowls       int    `yaml:"bowls" json:"bowls,omitempty"`
	Seats       int    `yaml:"seats" json:"seats,omitempty"`
	Shape       string `yaml:"shape" json:"shape,omitempty"` // a table's (TableShapes), a bar counter's (BarShapes), a small appliance's (SmallShapes) or a piece's (PieceShapes)
	// A bar counter's: an L-shaped one's other arm, from its back to the end; the legs it stands on and their kind
	// (kitchen.yaml, bar.legs).
	Side float64 `yaml:"side" json:"side,omitempty"`
	Legs int     `yaml:"legs" json:"legs,omitempty"`
	Leg  string  `yaml:"leg" json:"leg,omitempty"`
	// A small appliance's: the material its body is drawn with (materials.yaml), and the air its maker wants round it.
	Body string `yaml:"body" json:"body,omitempty"`
	Air  Air    `yaml:"air" json:"air"`
	// The spaces something that stands on another, or a thing of furniture.yaml, is offered in (none: the kitchen), and its
	// point class (none: its kind's, ItemClass).
	Spaces []string `yaml:"spaces" json:"spaces,omitempty"`
	Class  string   `yaml:"class" json:"class,omitempty"`
	Piece  `yaml:",inline"`
}

// Air is how much room a small appliance's maker wants left free over it, behind it and at each side of it while it
// works, metres; 0 where the maker gives none.
type Air struct {
	Above  float64 `yaml:"above" json:"above"`
	Behind float64 `yaml:"behind" json:"behind"`
	Beside float64 `yaml:"beside" json:"beside"`
}

// The kinds of appliances.yaml that are items of a plan (Item): what stands free, a table, a bench and a bar counter, and
// the small appliances that stand on a worktop. A catalog may leave the bar counter and the small appliances out (one made
// before there were any): the planner then offers none (Catalog.Bars, Catalog.Smalls).
const (
	KindDining = "dining"
	KindBench  = "bench"
	KindBar    = "bar"
	KindSmall  = "small"
)

// None is the option id that leaves an appliance out.
const None = "none"

// FrontHooks is the front of a utensil rail (Module.Rail).
const FrontHooks = "hooks"

// The shapes of a table. A round one has one size, its width across.
const (
	ShapeRectangle = "rectangle"
	ShapeOval      = "oval"
	ShapeRound     = "round"
)

// TableShapes are the shapes of a table, in the order of the form; TableNames what a table of each is called, on the
// page's tray and in the specification.
var (
	TableShapes = []string{ShapeRound, ShapeOval, ShapeRectangle}
	TableNames  = map[string]string{ShapeRound: "Round table", ShapeOval: "Oval table", ShapeRectangle: "Dining table"}
)

// The shapes of a bar counter: straight; straight with its right end rounded; L-shaped, its other arm coming forward at
// its right end; a half ring, its straight side at its back.
const (
	BarStraight = "straight"
	BarRounded  = "rounded"
	BarL        = "l"
	BarArc      = "arc"
)

// BarShapes are the shapes of a bar counter, in the order of the form; BarNames what a counter of each is called, on the
// page's tray and in the specification.
var (
	BarShapes = []string{BarStraight, BarRounded, BarL, BarArc}
	BarNames  = map[string]string{BarStraight: "Bar counter", BarRounded: "Bar counter, rounded end", BarL: "L-shaped bar counter", BarArc: "Half-moon bar counter"}
)

// Material is a material no finish picker chooses (materials.yaml, materials).
type Material struct {
	Name      string   `yaml:"name" json:"name"`
	Colour    string   `yaml:"colour" json:"colour"`
	Metallic  float64  `yaml:"metallic" json:"metallic"`
	Roughness float64  `yaml:"roughness" json:"roughness"`
	Opacity   *float64 `yaml:"opacity" json:"opacity,omitempty"`
}

// Alpha is the material's opacity, 1 when the file leaves it out.
func (m Material) Alpha() float64 {
	if m.Opacity == nil {
		return 1
	}
	return *m.Opacity
}

// Surface is a surface the form finishes (materials.yaml, finishes).
type Surface struct {
	Name    string   `yaml:"name" json:"name"`
	Use     string   `yaml:"use" json:"use"`
	Also    []string `yaml:"also" json:"also,omitempty"` // other uses whose textures suit it
	Default Finish   `yaml:"default" json:"default"`
}

// Takes says whether a texture for a use suits the surface.
func (s Surface) Takes(use string) bool { return use == s.Use || slices.Contains(s.Also, use) }

// Finish is a texture of textures.yaml, a plain colour, or both: the texture recoloured.
type Finish struct {
	Texture string `yaml:"texture" json:"texture,omitempty"`
	Colour  string `yaml:"colour" json:"colour,omitempty"`
}

// NamedColour is a plain colour the pickers offer.
type NamedColour struct {
	Name   string `yaml:"name" json:"name"`
	Colour string `yaml:"colour" json:"colour"`
}

// Texture is a tileable base-colour image (textures.yaml).
type Texture struct {
	ID            string     `yaml:"id" json:"id"`
	Name          string     `yaml:"name" json:"name"`
	Use           string     `yaml:"use" json:"use"`
	File          string     `yaml:"file" json:"file"`
	Thumb         string     `yaml:"thumb" json:"thumb"`
	SizeM         [2]float64 `yaml:"size_m" json:"size_m"`
	SizeEstimated bool       `yaml:"size_estimated" json:"size_estimated"`
	Colour        string     `yaml:"colour" json:"colour"`
	Source        string     `yaml:"source" json:"source"`
	Author        string     `yaml:"author" json:"author"`
	Licence       string     `yaml:"licence" json:"licence"`
}

// Shape is a room shape (rooms.yaml).
type Shape struct {
	ID       string           `yaml:"id" json:"id"`
	Name     string           `yaml:"name" json:"name"`
	Params   Ordered[Param]   `yaml:"params" json:"params"`
	Openings []DefaultOpening `yaml:"openings" json:"openings"`
	// Free is a shape of its own's (ShapeCustom), which has corners in place of sizes.
	Free *Free `yaml:"free" json:"free,omitempty"`
}

// ShapeCustom is the shape of a room whose corners are put where they are by hand.
const ShapeCustom = "custom"

// MostWalls is how many walls a room may have at most: as many as the 3D view can cut away one by one.
const MostWalls = 24

// Free is what the corners of a room of a shape of its own may be: how many ([fewest, most]), how short a wall, how sharp a
// corner (degrees), and how far across the room, along its width and its depth. Grid is the step of the grid the corners go
// by when a person has it shown, and what it may be set to; a catalog of an earlier version, which had none, gets gridStep.
type Free struct {
	Corners [2]int  `yaml:"corners" json:"corners"`
	Wall    float64 `yaml:"wall" json:"wall"`
	Angle   float64 `yaml:"angle" json:"angle"`
	Across  float64 `yaml:"across" json:"across"`
	Grid    *Param  `yaml:"grid" json:"grid"`
}

var gridStep = Param{Label: "Grid step", Default: 0.10, Min: 0.01, Max: 1}

// Param is a size a shape takes, with the form's label, default and range.
type Param struct {
	Label   string  `yaml:"label" json:"label"`
	Default float64 `yaml:"default" json:"default"`
	Min     float64 `yaml:"min" json:"min"`
	Max     float64 `yaml:"max" json:"max"`
}

// DefaultOpening is what a new plan of a shape has in a wall.
type DefaultOpening struct {
	Kind   string  `yaml:"kind" json:"kind"`
	Wall   int     `yaml:"wall" json:"wall"`
	Offset float64 `yaml:"offset" json:"offset"`
	Swing  string  `yaml:"swing" json:"swing,omitempty"` // a door's that opens out of the room: out
}

// OpeningKind is what can stand in a wall: a door, an arch, a window, a radiator, a water riser, a niche, a socket or a
// switch.
type OpeningKind struct {
	Name     string  `yaml:"name" json:"name"`
	Width    float64 `yaml:"width" json:"width"`
	Height   float64 `yaml:"height" json:"height"` // none for a riser: it runs from the floor to the ceiling
	Sill     float64 `yaml:"sill" json:"sill"`
	Rise     float64 `yaml:"rise" json:"rise"`
	Depth    float64 `yaml:"depth" json:"depth"`       // a radiator's, a niche's (a new one's), a plate's off the wall: none for anything else, a riser as deep as it is wide
	Deepest  float64 `yaml:"deepest" json:"deepest"`   // a niche's: the deepest one may go
	Standoff float64 `yaml:"standoff" json:"standoff"` // how far from the wall it stands
	Clear    string  `yaml:"-" json:"clear"`           // set on loading (openings)
	// Aside is how far the units along the walls keep from its sides, and their fronts from what it keeps clear, where
	// the catalog says (rooms.yaml); Clearance is that, else none round a window's glass or a niche's mouth, which ask
	// none but their own, nor round the riser, a socket or a switch, which keep nothing clear, and kitchen.yaml's
	// rules.door_clearance round a door's passage and a radiator (set on loading).
	Aside     *float64 `yaml:"aside" json:"-"`
	Clearance float64  `yaml:"-" json:"clearance"`
}

// openings are what can stand in a wall, in the order of the form, each with what of the room before it stays
// clear. They are the code's: they go with how an opening is drawn and cut in the wall. An optional one a catalog
// of an earlier version has not got is not offered.
var openings = []struct {
	kind, clear string
	optional    bool
}{{"door", ClearPassage, false}, {"arch", ClearOpen, false}, {"window", ClearLight, false}, {"radiator", ClearBody, false}, {"riser", ClearNone, false}, {"niche", ClearRecess, true},
	{"socket", ClearPlate, true}, {"switch", ClearPlate, true}}

// OpeningKinds are the kinds of openings the catalog has, in the order of the form: all but an optional one it lacks.
func (cat *Catalog) OpeningKinds() []string {
	return slices.DeleteFunc(slices.Clone(OpeningKeys), func(kind string) bool { _, ok := cat.Openings[kind]; return !ok })
}

// Plates are the kinds of plates on the wall (ClearPlate) the catalog has: a socket, a switch.
func (cat *Catalog) Plates() []string {
	var out []string
	for _, known := range openings {
		if _, ok := cat.Openings[known.kind]; ok && known.clear == ClearPlate {
			out = append(out, known.kind)
		}
	}
	return out
}

// Blocks are sockets and switches in one frame (rooms.yaml): how far apart their middles are, how many one frame has at
// most, and the sets the tray offers.
type Blocks struct {
	Pitch float64 `yaml:"pitch" json:"pitch"`
	Most  int     `yaml:"most" json:"most"`
	Sets  []Block `yaml:"sets" json:"sets"`
}

// Block is a set of sockets and switches in one frame, from the left as seen from the room.
type Block struct {
	Name  string   `yaml:"name" json:"name"`
	Gangs []string `yaml:"gangs" json:"gangs"`
}

// Frame is how long a frame with so many (n) plates of a kind in it is.
func (cat *Catalog) Frame(kind string, n int) float64 {
	single := cat.Openings[kind].Width
	if cat.Blocks == nil {
		return single * float64(n)
	}
	return single + float64(n-1)*cat.Blocks.Pitch
}

// Frames are the lengths of the frames of each kind of plate, from a single one's up: of more than the planner puts in one
// (Blocks.Most) too, as a plan of an earlier version may have them.
func (cat *Catalog) Frames() map[string][]float64 {
	out := map[string][]float64{}
	if cat.Blocks != nil {
		for _, kind := range cat.Plates() {
			for n := range MostGangs {
				out[kind] = append(out[kind], cat.Frame(kind, n+1))
			}
		}
	}
	return out
}

// checkBlocks: the frames are longer the more is in them, and each set holds what the catalog has, more than one and no
// more than a frame takes.
func (cat *Catalog) checkBlocks() error {
	blocks := cat.Blocks
	if blocks == nil {
		return nil
	}
	if err := positive(RoomsFile, "blocks.pitch", blocks.Pitch); err != nil {
		return err
	}
	if blocks.Most < 2 || blocks.Most > MostGangs {
		return fileError(RoomsFile, "blocks.most", "%d: from 2 to %d", blocks.Most, MostGangs)
	}
	for i, set := range blocks.Sets {
		key := fmt.Sprintf("blocks.sets[%d]", i)
		if set.Name == "" {
			return fileError(RoomsFile, key+".name", "it is required")
		}
		if n := len(set.Gangs); n < 2 || n > blocks.Most {
			return fileError(RoomsFile, key+".gangs", "%d in a frame: from 2 to blocks.most, %d", n, blocks.Most)
		}
		for j, kind := range set.Gangs {
			if err := oneOf(RoomsFile, fmt.Sprintf("%s.gangs[%d]", key, j), kind, cat.Plates()); err != nil {
				return err
			}
		}
	}
	return nil
}

// MostGangs bounds the work of drawing and listing a plate, not a rule: no frame made has so many.
const MostGangs = 100

// OpeningKeys are the kinds of openings.
var OpeningKeys = func() []string {
	keys := make([]string, len(openings))
	for i, opening := range openings {
		keys[i] = opening.kind
	}
	return keys
}()

// What of the room before an opening stays clear.
const (
	ClearPassage = "passage" // the floor one walks through it on, and its leaf opens over
	ClearOpen    = "open"    // an arch, with no leaf: only the wall it opens in, which nothing hangs on
	ClearLight   = "light"   // the wall before its glass
	ClearBody    = "body"    // what it takes itself
	ClearNone    = "none"
	ClearRecess  = "recess" // a niche: the wall it opens in, which nothing hangs on (what stands in it keeps its own)
	ClearPlate   = "plate"  // a socket or a switch: a plate on the wall, which takes no room; units stand before it
)

// KeepsClear says whether the opening keeps any room clear: all but the riser, a socket and a switch.
func (k OpeningKind) KeepsClear() bool { return k.Clear != ClearNone && k.Clear != ClearPlate }

// Through says whether the opening is a hole in the wall.
func (k OpeningKind) Through() bool { return k.Walked() || k.Clear == ClearLight }

// Walked says whether one walks through the opening: a door, an arch. It stands on the floor, and in no niche.
func (k OpeningKind) Walked() bool { return k.Clear == ClearPassage || k.Clear == ClearOpen }

// MarshalJSON gives the page, with the opening itself, whether it is Through and Walked.
func (k OpeningKind) MarshalJSON() ([]byte, error) {
	type kind OpeningKind
	return json.Marshal(struct {
		kind
		Through bool `json:"through"`
		Walked  bool `json:"walked"`
	}{kind(k), k.Through(), k.Walked()})
}

// The names the code builds with: classes it gives the parts it draws, modules the arrangement places,
// appliance kinds, materials, finished surfaces, shapes and their sizes, and what stands in walls. The
// catalog must have each; their numbers and names stay settings.
var (
	codeClasses = []string{"floor", "wall", "ceiling", "door", "window", "radiator", "riser", "base_cabinet",
		"wall_cabinet", "tall_cabinet", "worktop", "backsplash", "sink", "hob", "oven", "microwave", "hood",
		"fridge", "dishwasher", "washer", "table", "chair", "arch", "boiler", "bench"}
	// barClasses are the classes of a bar counter and its stools, wanted where the catalog has bar counters.
	barClasses = []string{"bar", "stool"}
	// SmallShapes are what a small appliance may look like, each drawn its own way (scene: smalls).
	SmallShapes = []string{"basket", "oven", "lid", "pot", "jug", "blender", "toaster", "coffee", "mixer", "lamp", "vase"}
	codeModules = []string{"drawers", "doors", "sink", "cooking", "dishwasher", "washer", "corner", "filler",
		"pantry", "oven_column", "fridge_column", "fridge", "cooker", "wall_cabinet", "wall_shelf", "hood_cabinet",
		"chimney_hood", "cooking_oven", "oven_microwave_column", "microwave_cabinet", "boiler"}
	// ApplianceKinds are the kinds of appliance, in the order of the form.
	ApplianceKinds = []string{"fridge", "hob", "oven", "microwave", "hood", "sink", "dishwasher", "washer", "boiler", KindDining, KindBench}
	codeMaterials  = []string{"carcass", "plinth", "steel", "black_glass", "window_glass", "enamel", "frame",
		"door_leaf", "radiator", "pipe", "ceiling", "chair"}
	// smallMaterials are those the parts of the small appliances are drawn with, wanted where the catalog has them.
	smallMaterials = []string{"dark_plastic"}
	// shapeMaterials are those one shape of them alone is drawn with, wanted where the catalog has one of it.
	shapeMaterials = map[string]string{"lamp": "lampshade", "vase": "leaves"}
	// SurfaceKeys are the finished surfaces, kitchenSurfaces those of a kitchen: a catalog has these whatever rooms it has.
	kitchenSurfaces = []string{"walls", "floor", "fronts", "wall_fronts", "worktop", "backsplash", "table", "panels"}
	SurfaceKeys     = append(slices.Clone(kitchenSurfaces), "wood", "upholstery", "bedding", "rug")
	// ItemSurfaces are the finished surfaces each kind of furniture shows, as the 3D view draws it: a table's and a
	// bench's wood, a bar counter's top in the worktop's finish and its end panels; a small appliance is as it is made, a
	// thing of furniture.yaml shows what its model says (Piece.Shows).
	ItemSurfaces = map[string][]string{KindDining: {"table"}, KindBench: {"table"}, KindBar: {"worktop", "panels"}, KindSmall: {}, KindPiece: {}}
	// TextureUses are what a texture can be for.
	TextureUses = []string{"wallpaper", "front", "worktop", "floor", "backsplash", "fabric"}
	// ShapeParams are the sizes each shape takes.
	ShapeParams = map[string][]string{
		"rectangle": {"width", "depth"},
		"l_shape":   {"width", "depth", "cut_width", "cut_depth"},
		"niche":     {"width", "depth", "cut_width", "cut_depth", "cut_offset"},
		"chamfer":   {"width", "depth", "cut_width"},
		ShapeCustom: {},
	}
	// ShapeWalls is how many walls each shape has.
	ShapeWalls = map[string]int{"rectangle": 4, "l_shape": 6, "niche": 8, "chamfer": 5}
	rows       = []string{RowBase, RowTall, RowFree, RowWall}
	fronts     = []string{"doors", "drawers", "panel", FrontHooks, "none"}
	hexColour  = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

// Files of the catalog folder.
const (
	ClassesFile    = "classes.yaml"
	KitchenFile    = "kitchen.yaml"
	ModulesFile    = "modules.yaml"
	AppliancesFile = "appliances.yaml"
	MaterialsFile  = "materials.yaml"
	TexturesFile   = "textures.yaml"
	RoomsFile      = "rooms.yaml"
	SpacesFile     = "spaces.yaml"
	FurnitureFile  = "furniture.yaml"
)

// Load reads and checks the catalog folder. textures.yaml may be missing: the finishes are then colours; furniture.yaml
// too, as before there were rooms but the kitchen.
func Load(dir string) (*Catalog, error) {
	cat := &Catalog{Dir: dir}
	var classes struct {
		Classes []Class `yaml:"classes"`
	}
	var modules struct {
		Modules []Module `yaml:"modules"`
	}
	var appliances struct {
		Zones      Ordered[string]        `yaml:"zones"`
		Appliances Ordered[ApplianceKind] `yaml:"appliances"`
	}
	var materials struct {
		Materials map[string]Material `yaml:"materials"`
		Finishes  Ordered[Surface]    `yaml:"finishes"`
		Colours   []NamedColour       `yaml:"colours"`
	}
	var textures struct {
		Textures []Texture `yaml:"textures"`
	}
	var rooms struct {
		Shapes        []Shape                `yaml:"shapes"`
		Height        Param                  `yaml:"height"`
		WallThickness float64                `yaml:"wall_thickness"`
		PlanCut       float64                `yaml:"plan_cut"`
		Openings      map[string]OpeningKind `yaml:"openings"`
		Blocks        *Blocks                `yaml:"blocks"`
	}
	var spaces struct {
		Spaces []Space `yaml:"spaces"`
	}
	var furniture furnitureFile
	for _, file := range []struct {
		name     string
		into     any
		optional bool
	}{
		{ClassesFile, &classes, false}, {KitchenFile, &cat.Kitchen, false}, {ModulesFile, &modules, false},
		{AppliancesFile, &appliances, false}, {MaterialsFile, &materials, false}, {TexturesFile, &textures, true},
		{RoomsFile, &rooms, false}, {SpacesFile, &spaces, false}, {FurnitureFile, &furniture, true},
	} {
		if err := readStrict(filepath.Join(dir, file.name), file.into); err != nil {
			if file.optional && errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, err
		}
	}
	cat.Classes, cat.Modules, cat.Zones, cat.Appliances = classes.Classes, modules.Modules, appliances.Zones, appliances.Appliances
	cat.Materials, cat.Finishes, cat.Colours = materials.Materials, materials.Finishes, materials.Colours
	cat.Textures = textures.Textures
	cat.Shapes, cat.Height, cat.WallThickness, cat.PlanCut, cat.Openings, cat.Blocks = rooms.Shapes, rooms.Height, rooms.WallThickness, rooms.PlanCut, rooms.Openings, rooms.Blocks
	cat.Spaces = spaces.Spaces
	// Lists that may be left out are lists still: the page reads them as such.
	cat.Colours, cat.Textures = append([]NamedColour{}, cat.Colours...), append([]Texture{}, cat.Textures...)
	for i := range cat.Shapes {
		cat.Shapes[i].Openings = append([]DefaultOpening{}, cat.Shapes[i].Openings...)
	}
	for _, check := range []func() error{cat.checkClasses, cat.checkKitchen, cat.checkModules, cat.checkAppliances,
		cat.checkModels, cat.checkArrangeUnits, cat.checkMaterials, cat.checkTextures, cat.checkFinishes, cat.checkRooms,
		func() error { return cat.checkFurnitureFile(furniture) }, cat.checkSpaces} {
		if err := check(); err != nil {
			return nil, err
		}
	}
	cat.ItemSurfaces = ItemSurfaces
	return cat, nil
}

// readStrict decodes one YAML file, refusing keys the structure does not have.
func readStrict(path string, into any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(into); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// Ordered is a YAML mapping that keeps its keys' order, each value read as strictly as a file.
type Ordered[T any] struct {
	Keys   []string
	Values map[string]T
}

// UnmarshalYAML reads the mapping in order.
func (o *Ordered[T]) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: a mapping is expected", node.Line)
	}
	o.Keys, o.Values = nil, map[string]T{}
	for i := 0; i+1 < len(node.Content); i += 2 {
		key := node.Content[i].Value
		if _, twice := o.Values[key]; twice {
			return fmt.Errorf("line %d: %s is there twice", node.Content[i].Line, key)
		}
		text, err := yaml.Marshal(node.Content[i+1])
		if err != nil {
			return err
		}
		decoder := yaml.NewDecoder(bytes.NewReader(text))
		decoder.KnownFields(true)
		var value T
		if err := decoder.Decode(&value); err != nil {
			return fmt.Errorf("line %d, %s: %w", node.Content[i].Line, key, err)
		}
		o.Keys = append(o.Keys, key)
		o.Values[key] = value
	}
	return nil
}

// MarshalJSON writes the mapping as a list of {key, value} in order, so a browser keeps the order.
func (o Ordered[T]) MarshalJSON() ([]byte, error) {
	type entry struct {
		Key   string `json:"key"`
		Value T      `json:"value"`
	}
	entries := make([]entry, 0, len(o.Keys))
	for _, key := range o.Keys {
		entries = append(entries, entry{key, o.Values[key]})
	}
	return json.Marshal(entries)
}

func fileError(file, key, format string, args ...any) error {
	return fmt.Errorf("%s: %s: %s", file, key, fmt.Sprintf(format, args...))
}

func positive(file, key string, value float64) error {
	if !(value > 0) {
		return fileError(file, key, "is %g: a number above 0", value)
	}
	return nil
}

func oneOf(file, key, value string, allowed []string) error {
	if !slices.Contains(allowed, value) {
		return fileError(file, key, "%q is not one of %s", value, strings.Join(allowed, ", "))
	}
	return nil
}

func colour(file, key, value string) error {
	if err := checkColour(value); err != nil {
		return fileError(file, key, "%v", err)
	}
	return nil
}

func checkColour(value string) error {
	if !IsColour(value) {
		return fmt.Errorf("%q is not a colour #rrggbb", value)
	}
	return nil
}

func (cat *Catalog) checkClasses() error {
	cat.classByKey = map[string]Class{}
	ids := map[int]bool{}
	for i, class := range cat.Classes {
		key := fmt.Sprintf("classes[%d]", i)
		if class.ID < 0 || class.ID > 255 || ids[class.ID] {
			return fileError(ClassesFile, key+".id", "%d: a number from 0 to 255 no other class has", class.ID)
		}
		if class.Key == "" || class.Name == "" {
			return fileError(ClassesFile, key, "key and name are required")
		}
		if _, twice := cat.classByKey[class.Key]; twice {
			return fileError(ClassesFile, key+".key", "%q is there twice", class.Key)
		}
		if err := colour(ClassesFile, key+".colour", class.Colour); err != nil {
			return err
		}
		ids[class.ID] = true
		cat.classByKey[class.Key] = class
	}
	need := codeClasses
	if cat.Bars() {
		need = append(slices.Clip(need), barClasses...)
	}
	if cat.Smalls() {
		need = append(slices.Clip(need), KindSmall)
	}
	need = append(slices.Clip(need), cat.Plates()...) // a socket and a switch are drawn as of their own classes
	for _, key := range need {
		if _, ok := cat.classByKey[key]; !ok {
			return fileError(ClassesFile, "classes", "the class %q is missing: the planner draws parts of it", key)
		}
	}
	return nil
}

func (cat *Catalog) checkKitchen() error {
	k := &cat.Kitchen
	for _, value := range []struct {
		key    string
		number float64
	}{
		{"base.plinth", k.Base.Plinth}, {"base.carcass", k.Base.Carcass}, {"base.depth", k.Base.Depth},
		{"base.front", k.Base.Front}, {"base.gap", k.Base.Gap}, {"base.max_door", k.Base.MaxDoor}, {"worktop.thickness", k.Worktop.Thickness},
		{"worktop.depth", k.Worktop.Depth}, {"worktop.island_depth", k.Worktop.IslandDepth},
		{"wall_cabinet.height", k.WallCabinet.Height}, {"wall_cabinet.depth", k.WallCabinet.Depth},
		{"wall_cabinet.above_worktop", k.WallCabinet.AboveWorktop}, {"wall_cabinet.shelf", k.WallCabinet.Shelf}, {"wall_cabinet.shelf_at", k.WallCabinet.ShelfAt},
		{"tall.depth", k.Tall.Depth}, {"handle.length", k.Handle.Length}, {"handle.thickness", k.Handle.Thickness},
		{"handle.standoff", k.Handle.Standoff}, {"filler.min", k.Filler.Min}, {"filler.max", k.Filler.Max},
		{"hood.above_electric", k.Hood.AboveElectric}, {"hood.above_gas", k.Hood.AboveGas},
		{"hood.height", k.Hood.Height}, {"hood.depth", k.Hood.Depth}, {"chair.width", k.Chair.Width},
		{"chair.depth", k.Chair.Depth}, {"chair.seat", k.Chair.Seat}, {"chair.back", k.Chair.Back}, {"chair.tuck", k.Chair.Tuck},
		{"arrange.preferred_width", k.Arrange.PreferredWidth}, {"arrange.corner_door", k.Arrange.CornerDoor},
		{"arrange.landing", k.Arrange.Landing}, {"arrange.prep", k.Arrange.Prep}, {"arrange.grid", k.Arrange.Grid},
		{"edit.grid", k.Edit.Grid}, {"edit.fine", k.Edit.Fine}, {"edit.magnet", k.Edit.Magnet}, {"edit.island", k.Edit.Island},
		{"rules.aisle", k.Rules.Aisle}, {"rules.aisle_two_cooks", k.Rules.AisleTwoCooks},
		{"rules.walkway", k.Rules.Walkway}, {"rules.triangle_total", k.Rules.TriangleTotal},
		{"rules.landing_fridge", k.Rules.LandingFridge}, {"rules.prep", k.Rules.Prep},
		{"rules.dishwasher_to_sink", k.Rules.DishwasherToSink}, {"rules.sink_to_riser", k.Rules.SinkToRiser},
		{"rules.door_clearance", k.Rules.DoorClearance}, {"rules.seating", k.Rules.Seating},
		{"rules.boiler_to_hob", k.Rules.BoilerToHob}, {"rules.boiler_front", k.Rules.BoilerFront},
		{"table.top", k.Table.Top}, {"table.under", k.Table.Under}, {"table.leg", k.Table.Leg}, {"bench.seat", k.Bench.Seat}, {"bench.seat_depth", k.Bench.SeatDepth}, {"bench.table_over", k.Bench.TableOver},
	} {
		if err := positive(KitchenFile, value.key, value.number); err != nil {
			return err
		}
	}
	if k.WallCabinet.ShelfAt >= 1 || k.WallCabinet.Shelf >= (1-k.WallCabinet.ShelfAt)*k.WallCabinet.Height {
		return fileError(KitchenFile, "wall_cabinet.shelf_at", "%g: a share of the wall cabinets' height under 1, leaving room over the shelf's board", k.WallCabinet.ShelfAt)
	}
	if !(k.WallCabinet.ShelfRoom >= 0) || !(k.WallCabinet.ShelfStep >= 0) {
		return fileError(KitchenFile, "wall_cabinet.shelf_room, .shelf_step", "%g and %g: 0 or more", k.WallCabinet.ShelfRoom, k.WallCabinet.ShelfStep)
	}
	if !(k.Rules.SwitchToDoor >= 0) {
		return fileError(KitchenFile, "rules.switch_to_door", "%g: 0 or more", k.Rules.SwitchToDoor)
	}
	if !(k.Rules.ArchWay >= 0) {
		return fileError(KitchenFile, "rules.arch_way", "%g: 0 or more", k.Rules.ArchWay)
	}
	if k.Chair.Tuck > 0.5 {
		return fileError(KitchenFile, "chair.tuck", "%g: a share of the chair's depth, up to half: its middle stays before the table", k.Chair.Tuck)
	}
	for _, pair := range []struct {
		key    string
		values [2]float64
	}{{"rules.triangle_leg", k.Rules.TriangleLeg}, {"rules.landing_sink", k.Rules.LandingSink}, {"rules.landing_hob", k.Rules.LandingHob}} {
		if !(pair.values[0] > 0 && pair.values[1] > 0) {
			return fileError(KitchenFile, pair.key, "%v: two numbers above 0", pair.values)
		}
	}
	if len(k.Arrange.IslandLengths) == 0 || slices.ContainsFunc(k.Arrange.IslandLengths, func(length float64) bool { return !(length > 0) }) {
		return fileError(KitchenFile, "arrange.island_lengths", "%v: one length or more, above 0", k.Arrange.IslandLengths)
	}
	if d := k.Base.Drawers; !(d[0] > 0 && d[0] < d[1] && d[1] < 1) {
		return fileError(KitchenFile, "base.drawers", "%v: two shares of the height, 0 < first < second < 1", d)
	}
	if k.Rules.TriangleLeg[0] > k.Rules.TriangleLeg[1] {
		return fileError(KitchenFile, "rules.triangle_leg", "%v: the shortest leg first", k.Rules.TriangleLeg)
	}
	if k.Filler.Min > k.Filler.Max {
		return fileError(KitchenFile, "filler", "min %g is above max %g", k.Filler.Min, k.Filler.Max)
	}
	if k.Worktop.Depth < k.Base.Depth+k.Base.Front {
		return fileError(KitchenFile, "worktop.depth", "%g is less than the base cabinets with their fronts, %g", k.Worktop.Depth, k.Base.Depth+k.Base.Front)
	}
	for _, value := range []struct {
		key    string
		number float64
	}{
		{"worktop.wall_gap", k.Worktop.WallGap}, {"base.plinth_setback", k.Base.PlinthSetback}, {"sizes.wall_gap", k.Sizes.WallGap},
		{"rules.window_sill_over_worktop", k.Rules.WindowSillOverWorktop},
	} {
		if !(value.number >= 0) {
			return fileError(KitchenFile, value.key, "is %g: 0 or more", value.number)
		}
	}
	if err := k.Documents.check(); err != nil {
		return err
	}
	if k.Bench.TableOver >= k.Bench.SeatDepth {
		return fileError(KitchenFile, "bench.table_over", "%g: less than the seat's depth, %g", k.Bench.TableOver, k.Bench.SeatDepth)
	}
	if under, least := k.Table.Under, math.Min(k.Sizes.Table.Width[0], k.Sizes.Table.Depth[0]); under < k.Bench.TableOver || 2*(under+k.Table.Leg) >= least {
		return fileError(KitchenFile, "table.under", "%g: from bench.table_over, %g, and with the legs inside the smallest table, %g", under, k.Bench.TableOver, least)
	}
	if seat := k.Bench.SeatDepth; k.Sizes.Bench.Width[0] <= seat || k.Sizes.Bench.Depth[0] <= seat {
		return fileError(KitchenFile, "sizes.bench", "from %g x %g: longer than the seat is deep, %g", k.Sizes.Bench.Width[0], k.Sizes.Bench.Depth[0], seat)
	}
	// Older catalogs had no base height range. Inherit the freestanding range
	// and include the catalog's own worktop. An explicit range is always checked.
	s := &k.Sizes
	if s.Base.Height == nil && s.Free.Height != nil {
		h := *s.Free.Height
		s.Base.Height = &Range{min(h[0], k.WorktopTop()), max(h[1], k.WorktopTop())}
	}
	type limited struct {
		key    string
		of     *Limits
		height bool // its height can be given by hand
	}
	all := []limited{{RowBase, &s.Base, true}, {RowTall, &s.Tall, true}, {RowFree, &s.Free, true}, {RowWall, &s.Wall, true},
		{"table", &s.Table, false}, {"bench", &s.Bench, false}}
	if cat.Bars() {
		if err := cat.checkBar(); err != nil {
			return err
		}
		all = append(all, limited{KindBar, &s.Bar, true})
	}
	if cat.Smalls() {
		all = append(all, limited{KindSmall, &s.Small, true})
	}
	if len(cat.Plates()) > 0 { // what a socket or a switch keeps from, wanted where the catalog has them
		for _, value := range []struct {
			key    string
			number float64
		}{{"rules.socket_to_sink", k.Rules.SocketToSink}, {"rules.socket_to_hob", k.Rules.SocketToHob}} {
			if err := positive(KitchenFile, value.key, value.number); err != nil {
				return err
			}
		}
	}
	for _, limits := range all {
		if limits.of.Height == nil {
			limits.of.Height = &Range{} // fixed sizes keep the zero range on the wire
		}
		for _, size := range []struct {
			name string
			of   Range
			set  bool
		}{{"width", limits.of.Width, true}, {"depth", limits.of.Depth, true}, {"height", *limits.of.Height, limits.height}} {
			key := "sizes." + limits.key + "." + size.name
			switch {
			case !size.set && size.of != (Range{}):
				return fileError(KitchenFile, key, "%v: the height is not one to set by hand", size.of)
			case size.set && !(size.of[0] > 0 && size.of[0] < size.of[1]):
				return fileError(KitchenFile, key, "%v: the least and the most, above 0", size.of)
			}
		}
	}
	return nil
}

// checkBar: what makes a bar counter, where the catalog has them.
func (cat *Catalog) checkBar() error {
	k := cat.Kitchen
	bar := k.Bar
	for _, value := range []struct {
		key    string
		number float64
	}{
		{"bar.top", bar.Top}, {"bar.bracket.every", bar.Bracket.Every}, {"bar.bracket.depth", bar.Bracket.Depth},
		{"bar.bracket.height", bar.Bracket.Height}, {"bar.bracket.thick", bar.Bracket.Thick}, {"bar.stool.width", bar.Stool.Width}, {"bar.stool.below", bar.Stool.Below},
		{"bar.stool.space", bar.Stool.Space}, {"rules.bar_overhang", k.Rules.BarOverhang}, {"rules.bar_span", k.Rules.BarSpan},
		{"rules.over_radiator", k.Rules.OverRadiator},
	} {
		if err := positive(KitchenFile, value.key, value.number); err != nil {
			return err
		}
	}
	for _, value := range []struct {
		key    string
		number float64
	}{{"bar.bracket.in", bar.Bracket.In}, {"bar.bracket.reach", bar.Bracket.Reach}, {"bar.stool.tuck", bar.Stool.Tuck}} {
		if !(value.number >= 0) {
			return fileError(KitchenFile, value.key, "is %g: 0 or more", value.number)
		}
	}
	if len(k.Rules.BarKnees) == 0 {
		return fileError(KitchenFile, "rules.bar_knees", "at least one height and the knee room it wants are required")
	}
	for i, knees := range k.Rules.BarKnees {
		key := fmt.Sprintf("rules.bar_knees[%d]", i)
		if !(knees.Height > 0 && knees.Depth > 0) || i > 0 && knees.Height <= k.Rules.BarKnees[i-1].Height {
			return fileError(KitchenFile, key, "height %g, depth %g: both above 0, the heights going up", knees.Height, knees.Depth)
		}
	}
	if bar.Stool.Below <= bar.Top {
		return fileError(KitchenFile, "bar.stool.below", "%g: more than bar.top, %g: a stool's seat goes in under the counter's top", bar.Stool.Below, bar.Top)
	}
	if bar.Stool.Tuck > 0.5 {
		return fileError(KitchenFile, "bar.stool.tuck", "%g: a share of the stool's width, up to half: its middle stays before the counter", bar.Stool.Tuck)
	}
	if bar.MostLegs < 1 || bar.MostLegs > 12 {
		return fileError(KitchenFile, "bar.most_legs", "%d: from 1 to 12", bar.MostLegs)
	}
	if len(bar.Legs) == 0 {
		return fileError(KitchenFile, "bar.legs", "at least one kind of leg is required")
	}
	ids := map[string]bool{}
	for i, leg := range bar.Legs {
		key := fmt.Sprintf("bar.legs[%d]", i)
		if leg.ID == "" || leg.Name == "" || ids[leg.ID] {
			return fileError(KitchenFile, key, "an id no other leg has and a name are required")
		}
		ids[leg.ID] = true
		if err := oneOf(KitchenFile, key+".shape", leg.Shape, LegShapes); err != nil {
			return err
		}
		if err := positive(KitchenFile, key+".size", leg.Size); err != nil {
			return err
		}
		if leg.In < leg.Size/2 {
			return fileError(KitchenFile, key+".in", "%g: at least half its size, %g, for the leg at an end to stand under the top", leg.In, leg.Size/2)
		}
	}
	return nil
}

// checkCorner says whether a module that is a corner unit (modules.yaml corner) may be one: it stands on the floor under
// the worktop or hangs on the wall, holds no appliance and has doors.
func checkCorner(key string, module Module) error {
	if module.Corner == "" {
		return nil
	}
	shapes := make([]string, len(CornerShapes))
	for i, shape := range CornerShapes {
		shapes[i] = string(shape)
	}
	if err := oneOf(ModulesFile, key+".corner", string(module.Corner), shapes); err != nil {
		return err
	}
	if module.Row != RowBase && module.Row != RowWall {
		return fileError(ModulesFile, key+".corner", "%s: a corner unit is of row %s or %s", module.Corner, RowBase, RowWall)
	}
	if module.Holds != "" || module.Front != "doors" {
		return fileError(ModulesFile, key+".corner", "a corner unit holds no appliance and has doors")
	}
	return nil
}

// surfaces are the finished surfaces a unit of a module shows, as the 3D view draws it: a base unit's fronts and
// worktop, a wall unit's fronts (an open one's shelves), any other's fronts; none where it has none.
func (m Module) surfaces() []string {
	fronts := m.Front != None
	switch m.Row {
	case RowBase:
		if fronts {
			return []string{"fronts", "worktop"}
		}
		return []string{"worktop"}
	case RowWall:
		if !m.Rail() && (fronts || m.Holds == "") {
			return []string{"wall_fronts"}
		}
		return []string{}
	}
	if fronts {
		return []string{"fronts"}
	}
	return []string{}
}

// A wall cabinet's microwave fills the cabinet's bottom, MicrowaveAir over it; a door hangs over that where LeastDoor
// is left, the microwave fills the cabinet where less is. Fronts lower than LeastDoor are a panel, or none.
const (
	MicrowaveAir = 0.04
	LeastDoor    = 0.1
)

// Shows are the finished surfaces a unit of a module shows with a model ("" for the one it comes with) at a height:
// its Surfaces, but no fronts on a wall cabinet too low for a door over its microwave (DoorFrom).
func (m Module) Shows(model string, height float64) []string {
	if from, ok := m.DoorFrom[m.ModelID(model)]; ok && height < from-1e-9 {
		return slices.DeleteFunc(slices.Clone(m.Surfaces), func(surface string) bool { return surface == "wall_fronts" })
	}
	return m.Surfaces
}

// limits are the sizes a unit of a module (at key in modules.yaml) may be given: its row's (kitchen.yaml sizes), a
// filler's widths (filler), its own heights where it has them.
func (cat *Catalog) limits(key string, module Module) (Limits, error) {
	limits := cat.Kitchen.Sizes.Of(module.Row)
	height := *limits.Height
	limits.Height = &height
	if module.Filler {
		limits.Width = Range{cat.Kitchen.Filler.Min, cat.Kitchen.Filler.Max}
	}
	if module.Rail() { // as long as asked, its tube and hooks as they come
		if err := cat.Kitchen.Rail.check(); err != nil {
			return limits, fmt.Errorf("%w, for %s of %s", err, module.ID, ModulesFile) // a catalog with none needs none
		}
		if module.Row != RowWall || module.Holds != "" {
			return limits, fileError(ModulesFile, key+".front", "%s: a unit of row %s that holds nothing", FrontHooks, RowWall)
		}
		limits.Depth, height = Range{cat.Kitchen.Rail.Depth(), cat.Kitchen.Rail.Depth()}, Range{cat.Kitchen.Rail.Height(), cat.Kitchen.Rail.Height()}
	}
	if own := module.Heights; own != nil {
		if !(own[0] > 0 && own[0] < own[1]) {
			return Limits{}, fileError(ModulesFile, key+".heights", "%v: the least above 0, under the most", *own)
		}
		*limits.Height = *own
	}
	return limits, nil
}

func (cat *Catalog) checkModules() error {
	cat.moduleByID = map[string]Module{}
	for i, module := range cat.Modules {
		key := fmt.Sprintf("modules[%d]", i)
		if module.ID == "" || module.Name == "" {
			return fileError(ModulesFile, key, "id and name are required")
		}
		if _, twice := cat.moduleByID[module.ID]; twice {
			return fileError(ModulesFile, key+".id", "%q is there twice", module.ID)
		}
		if _, ok := cat.classByKey[module.Class]; !ok {
			return fileError(ModulesFile, key+".class", "%q is not a class of %s", module.Class, ClassesFile)
		}
		if err := oneOf(ModulesFile, key+".row", module.Row, rows); err != nil {
			return err
		}
		if err := oneOf(ModulesFile, key+".front", module.Front, fronts); err != nil {
			return err
		}
		if module.Holds != "" {
			if err := oneOf(ModulesFile, key+".holds", module.Holds, ApplianceKinds); err != nil {
				return err
			}
		}
		switch {
		case module.Filler && len(module.Widths) > 0:
			return fileError(ModulesFile, key+".widths", "a filler takes any width from filler.min to filler.max of %s", KitchenFile)
		case !module.Filler && module.Holds == "" && len(module.Widths) == 0:
			return fileError(ModulesFile, key+".widths", "the widths the module comes in are required")
		}
		limits, err := cat.limits(key, module)
		if err != nil {
			return err
		}
		module.Limits, cat.Modules[i].Limits = limits, limits
		module.Surfaces = module.surfaces()
		cat.Modules[i].Surfaces = module.Surfaces
		for j, width := range module.Widths {
			if err := positive(ModulesFile, fmt.Sprintf("%s.widths[%d]", key, j), width); err != nil {
				return err
			}
			if j > 0 && width <= module.Widths[j-1] {
				return fileError(ModulesFile, key+".widths", "%v: from the narrowest up", module.Widths)
			}
			if limit := module.Limits.Width; !limit.Holds(width) {
				return fileError(ModulesFile, fmt.Sprintf("%s.widths[%d]", key, j), "%g: from %g to %g, sizes.%s.width of %s", width, limit[0], limit[1], module.Row, KitchenFile)
			}
		}
		if err := checkCorner(key, module); err != nil {
			return err
		}
		if least := math.Min(module.Below, module.Above); least < 0 || module.Below+module.Above > 0 && module.Row != RowWall {
			return fileError(ModulesFile, key+".below, .above", "%g and %g: 0 or more, for a unit of row %s", module.Below, module.Above, RowWall)
		}
		cat.moduleByID[module.ID] = module
	}
	for i, module := range cat.Modules {
		if module.Upper == None {
			continue
		}
		if upper, ok := cat.moduleByID[module.Upper]; !ok || upper.Row != RowWall {
			return fileError(ModulesFile, fmt.Sprintf("modules[%d].upper", i), "%q: none, or a module of row %s", module.Upper, RowWall)
		}
	}
	for _, id := range codeModules {
		if _, ok := cat.moduleByID[id]; !ok {
			return fileError(ModulesFile, "modules", "the module %q is missing: the arrangement places it", id)
		}
	}
	return nil
}

func (cat *Catalog) checkAppliances() error {
	for _, zone := range cat.Zones.Keys {
		if cat.Zones.Values[zone] == "" {
			return fileError(AppliancesFile, "zones."+zone, "it needs the name the tray shows")
		}
	}
	for _, kind := range cat.Appliances.Keys {
		if err := oneOf(AppliancesFile, "appliances."+kind, kind, append(slices.Clip(ApplianceKinds), KindBar, KindSmall)); err != nil {
			return err
		}
	}
	for _, kind := range ApplianceKinds {
		if _, ok := cat.Appliances.Values[kind]; !ok {
			return fileError(AppliancesFile, "appliances", "the kind %q is missing", kind)
		}
	}
	for _, kind := range cat.Appliances.Keys {
		appliance := cat.Appliances.Values[kind]
		if !Furniture(kind) {
			if err := oneOf(AppliancesFile, "appliances."+kind+".zone", appliance.Zone, cat.Zones.Keys); err != nil {
				return err
			}
		}
		if len(appliance.Options) == 0 {
			return fileError(AppliancesFile, "appliances."+kind+".options", "at least one is required")
		}
		ids := map[string]bool{}
		for i := range appliance.Options {
			option, key := &appliance.Options[i], fmt.Sprintf("appliances.%s.options[%d]", kind, i)
			option.Freezer = option.BuiltIn && kind == "fridge"
			if option.FreezerSaid != nil {
				option.Freezer = *option.FreezerSaid
			}
			if option.ID == "" || option.Name == "" || ids[option.ID] {
				return fileError(AppliancesFile, key, "an id no other option has and a name are required")
			}
			ids[option.ID] = true
			if !reflect.DeepEqual(option.Piece, Piece{}) || kind != KindSmall && (option.Class != "" || option.Spaces != nil) {
				return fileError(AppliancesFile, key, "%s says what a thing of %s does", option.ID, FurnitureFile)
			}
			if kind == "hood" {
				continue
			}
			for _, size := range []struct {
				name  string
				value float64
			}{{"width", option.Width}, {"depth", option.Depth}, {"height", option.Height}} {
				if err := positive(AppliancesFile, key+"."+size.name, size.value); err != nil {
					return err
				}
			}
			if err := cat.checkOption(kind, key, *option); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkOption checks what an option of a kind must say for the planner to place and draw it.
func (cat *Catalog) checkOption(kind, key string, option Appliance) error {
	switch kind {
	case "hob":
		if err := oneOf(AppliancesFile, key+".fuel", option.Fuel, []string{"electric", "gas"}); err != nil {
			return err
		}
		if option.Zones < 2 || option.Zones > 5 {
			return fileError(AppliancesFile, key+".zones", "%d: from 2 to 5", option.Zones)
		}
	case "oven":
		if err := oneOf(AppliancesFile, key+".place", option.Place, []string{"under_hob", "column"}); err != nil {
			return err
		}
	case "microwave":
		if err := oneOf(AppliancesFile, key+".place", option.Place, []string{"column", "wall"}); err != nil {
			return err
		}
	case "fridge":
		if option.Doors != 1 && option.Doors != 2 {
			return fileError(AppliancesFile, key+".doors", "%d: 1 or 2", option.Doors)
		}
		if option.Freezer && !option.BuiltIn {
			return fileError(AppliancesFile, key+".freezer", "a built-in fridge's: one standing on its own shows its own doors")
		}
	case "sink":
		if option.Bowls != 1 && option.Bowls != 2 {
			return fileError(AppliancesFile, key+".bowls", "%d: 1 or 2", option.Bowls)
		}
	case KindDining:
		if err := oneOf(AppliancesFile, key+".shape", option.Shape, TableShapes); err != nil {
			return err
		}
		if err := checkSeats(key, option); err != nil {
			return err
		}
		return checkFurniture(key, option, cat.Kitchen.Sizes.Table, cat.Kitchen.Table.Top)
	case KindBench:
		return checkFurniture(key, option, cat.Kitchen.Sizes.Bench, cat.Kitchen.Bench.Seat)
	case KindBar:
		bar := cat.Kitchen.Bar
		if err := oneOf(AppliancesFile, key+".shape", option.Shape, BarShapes); err != nil {
			return err
		}
		if err := checkSeats(key, option); err != nil {
			return err
		}
		if option.Legs < 0 || option.Legs > bar.MostLegs {
			return fileError(AppliancesFile, key+".legs", "%d: from 0 to bar.most_legs of %s, %d", option.Legs, KitchenFile, bar.MostLegs)
		}
		if _, ok := bar.Leg(option.Leg); !ok {
			return fileError(AppliancesFile, key+".leg", "%q is not one of bar.legs of %s", option.Leg, KitchenFile)
		}
		if (option.Shape == BarL) != (option.Side != 0) || option.Side != 0 && !cat.Kitchen.Sizes.Bar.Width.Holds(option.Side) {
			return fileError(AppliancesFile, key+".side", "%g: an L-shaped counter's other arm, in the widths of sizes.bar of %s; none for another", option.Side, KitchenFile)
		}
		return checkFurniture(key, option, cat.Kitchen.Sizes.Bar, bar.Top)
	case KindSmall:
		if err := oneOf(AppliancesFile, key+".shape", option.Shape, SmallShapes); err != nil {
			return err
		}
		if _, ok := cat.Materials[option.Body]; !ok {
			return fileError(AppliancesFile, key+".body", "%q is not a material of %s", option.Body, MaterialsFile)
		}
		if _, ok := cat.classByKey[option.Class]; option.Class != "" && !ok {
			return fileError(AppliancesFile, key+".class", "%q is not a class of %s", option.Class, ClassesFile)
		}
		if option.Spaces != nil {
			if err := cat.checkSpacesOf(AppliancesFile, key+".spaces", option.Spaces); err != nil {
				return err
			}
		}
		if option.Shape == "basket" && option.Doors != 1 && option.Doors != 2 {
			return fileError(AppliancesFile, key+".doors", "%d: 1 or 2 baskets", option.Doors)
		}
		for _, side := range []struct {
			name string
			air  float64
		}{{"above", option.Air.Above}, {"behind", option.Air.Behind}, {"beside", option.Air.Beside}} {
			if !(side.air >= 0) {
				return fileError(AppliancesFile, key+".air."+side.name, "%g: 0 or more", side.air)
			}
		}
		if limits := cat.Kitchen.Sizes.Small; !limits.Height.Holds(option.Height) {
			return fileError(AppliancesFile, key+".height", "%g: from %g to %g, sizes.small of %s", option.Height, limits.Height[0], limits.Height[1], KitchenFile)
		}
		return checkFurniture(key, option, cat.Kitchen.Sizes.Small, 0)
	}
	return nil
}

// Furniture says whether a kind of appliance is an item of a plan: a table, a bench, a bar counter, a small appliance or
// a thing of furniture.yaml.
func Furniture(kind string) bool {
	_, ok := ItemSurfaces[kind]
	return ok
}

// Smalls says whether the catalog has small appliances.
func (cat *Catalog) Smalls() bool {
	_, ok := cat.Appliances.Values[KindSmall]
	return ok
}

// Bars says whether the catalog has bar counters.
func (cat *Catalog) Bars() bool {
	_, ok := cat.Appliances.Values[KindBar]
	return ok
}

// checkFurniture: a table, a bench or a bar counter comes in a size it can be given by hand, higher than its top is
// thick or its seat is high.
// checkSeats: the chairs a table comes with, the stools a counter does.
func checkSeats(key string, option Appliance) error {
	if option.Seats < 0 || option.Seats > 8 {
		return fileError(AppliancesFile, key+".seats", "%d: from 0 to 8", option.Seats)
	}
	return nil
}

func checkFurniture(key string, option Appliance, limits Limits, least float64) error {
	if option.Height <= least {
		return fileError(AppliancesFile, key+".height", "%g: more than the top or the seat of %s, %g", option.Height, KitchenFile, least)
	}
	if !limits.Width.Holds(option.Width) || !limits.Depth.Holds(option.Depth) || *limits.Height != (Range{}) && !limits.Height.Holds(option.Height) {
		return fileError(AppliancesFile, key, "%g x %g x %g is outside sizes of %s", option.Width, option.Depth, option.Height, KitchenFile)
	}
	if option.Shape == ShapeRound && option.Width != option.Depth {
		return fileError(AppliancesFile, key, "a round table is as deep as it is wide: %g x %g", option.Width, option.Depth)
	}
	return nil
}

// checkModels: a unit that holds an appliance names models of it, each of a width the unit comes in, and
// what else it holds by kind and model.
func (cat *Catalog) checkModels() error {
	for i, module := range cat.Modules {
		key := fmt.Sprintf("modules[%d]", i)
		if module.Holds == "" {
			if len(module.Models) > 0 || len(module.Also) > 0 {
				return fileError(ModulesFile, key+".models", "only a unit that holds an appliance has models")
			}
			continue
		}
		if len(module.Models) == 0 {
			return fileError(ModulesFile, key+".models", "the models of %s it takes are required", module.Holds)
		}
		for j, id := range module.Models {
			model, ok := cat.Appliance(module.Holds, id)
			if !ok {
				return fileError(ModulesFile, fmt.Sprintf("%s.models[%d]", key, j), "%q is not a model of %s in %s", id, module.Holds, AppliancesFile)
			}
			if module.AsModel() && model.Module != 0 {
				return fileError(ModulesFile, fmt.Sprintf("%s.models[%d]", key, j), "%s stands or hangs on its own, as wide as it is: it has no module in %s", id, AppliancesFile)
			}
			if err := housed(module.Holds, model); err != nil && !module.AsModel() {
				return fileError(ModulesFile, fmt.Sprintf("%s.models[%d]", key, j), "%v", err)
			}
			if widest := cat.Widest(module, model); !module.AsModel() && !slices.ContainsFunc(module.Widths, func(width float64) bool { return width >= widest.Module-1e-6 }) {
				return fileError(ModulesFile, fmt.Sprintf("%s.models[%d]", key, j), "%s takes a %g m unit: wider than every width of %s", widest.ID, widest.Module, module.ID)
			}
		}
		for kind, id := range module.Also {
			also, ok := cat.Appliance(kind, id)
			if !ok {
				return fileError(ModulesFile, key+".also."+kind, "%q is not a model of %s in %s", id, kind, AppliancesFile)
			}
			if err := housed(kind, also); err != nil {
				return fileError(ModulesFile, key+".also."+kind, "%v", err)
			}
		}
	}
	for i := range cat.Modules {
		module := &cat.Modules[i]
		models := module.Models
		if module.Holds == "" {
			models = []string{""}
		}
		module.Sizes, module.HeightBy = map[string]Size{}, heightBy(*module)
		switch {
		case module.Shelf():
			module.Lowest = cat.Kitchen.WallBottom()
		case module.Rail():
			module.Lowest = cat.Kitchen.WorktopTop() + cat.Kitchen.Rail.Lowest
		}
		if err := positive(KitchenFile, "sizes.corner_front", cat.Kitchen.Sizes.CornerFront); module.TwoWalls() && err != nil {
			return fmt.Errorf("%w, for %s of %s", err, module.ID, ModulesFile) // a catalog with none needs none
		}
		for _, id := range models {
			model, _ := cat.Appliance(module.Holds, id)
			size := cat.size(*module, model)
			limits := module.Limits
			if !module.Filler && (!limits.Width.Holds(size.Width) || !limits.Depth.Holds(size.Depth) || module.HeightBy == "" && !limits.Height.Holds(size.Height)) {
				return fileError(ModulesFile, fmt.Sprintf("modules[%d]", i), "%g x %g x %g is outside sizes.%s of %s, or its own heights", size.Width, size.Depth, size.Height, module.Row, KitchenFile)
			}
			if least := size.Depth + cat.Kitchen.Sizes.CornerFront; module.TwoWalls() && module.Widths[0] < least-1e-9 {
				return fileError(ModulesFile, fmt.Sprintf("modules[%d].widths", i), "%v: a corner unit of two walls %g deep is %g wide or more, sizes.corner_front of %s past its depth", module.Widths, size.Depth, least, KitchenFile)
			}
			module.Sizes[id] = size
			if module.Row == RowWall && module.Holds == "microwave" {
				if module.DoorFrom == nil {
					module.DoorFrom = map[string]float64{}
				}
				module.DoorFrom[id] = model.Height + MicrowaveAir + LeastDoor
			}
		}
		cat.moduleByID[module.ID] = *module
	}
	return nil
}

// housed says whether an appliance says how wide a unit it takes, as one built into a unit must. A hood fits any.
func housed(kind string, model Appliance) error {
	if kind != "hood" && !(model.Module > 0) {
		return fmt.Errorf("%s goes into a unit: it needs its module, above 0, in %s", model.ID, AppliancesFile)
	}
	return nil
}

// heightBy is what sets a unit's height, "" when it is the unit's own.
func heightBy(module Module) string {
	switch {
	case module.Row == RowBase && module.TwoWalls():
		return "the worktop"
	case module.Chimney():
		return "the ceiling"
	case module.Shelf(), module.Rail():
		return "the catalog"
	}
	return ""
}

// size is the size a unit comes in with a model. A chimney hood hangs by its hob: this
// is where one hangs until its hob is known.
func (cat *Catalog) size(module Module, model Appliance) Size {
	k := cat.Kitchen
	size := Size{Width: cat.unitWidth(module, model), Least: cat.Widest(module, model).Module}
	switch {
	case module.AsModel():
		size.Depth, size.Height = model.Depth, model.Height
	case module.Row == RowTall:
		size.Depth, size.Height = k.Tall.Depth, k.TopLine()
	case module.Chimney():
		size.Depth, size.Height = k.Hood.Depth, k.Hood.Height
	case module.Rail():
		size.Depth, size.Height = k.Rail.Depth(), k.Rail.Height()
	case module.Row == RowWall:
		size.Depth, size.Height = k.WallCabinet.Depth, k.WallCabinet.Height
	default:
		size.Depth, size.Height = k.Worktop.Depth, k.WorktopTop()
	}
	switch {
	case module.Chimney():
		size.Bottom = k.WorktopTop() + math.Min(k.Hood.AboveElectric, k.Hood.AboveGas)
	case module.Shelf():
		size.Bottom, size.Height = k.ShelfBottom(), k.shelfHeight()
	case module.Rail():
		size.Bottom = k.WorktopTop() + k.Rail.At - size.Height
	case module.Row == RowWall:
		size.Bottom = k.WallBottom()
	}
	return size
}

// Widest is what of a unit asks for the widest one: the model it holds, or an appliance built in beside it.
func (cat *Catalog) Widest(module Module, model Appliance) Appliance {
	for _, kind := range slices.Sorted(maps.Keys(module.Also)) {
		if also, _ := cat.Appliance(kind, module.Also[kind]); also.Module > model.Module {
			model = also
		}
	}
	return model
}

// unitWidth is how wide a unit comes with a model: as wide as that asks for where the unit comes so, else the
// preferred width, else its narrowest, of those with room for it; an appliance on its own is as wide as its model.
func (cat *Catalog) unitWidth(module Module, model Appliance) float64 {
	if module.AsModel() {
		return model.Width
	}
	least := cat.Widest(module, model).Module
	fits := func(width float64) bool { return width >= least-1e-6 }
	for _, wanted := range []float64{least, cat.Kitchen.Arrange.PreferredWidth} {
		if fits(wanted) && slices.ContainsFunc(module.Widths, func(w float64) bool { return near(w, wanted) }) {
			return wanted
		}
	}
	if i := slices.IndexFunc(module.Widths, fits); i >= 0 {
		return module.Widths[i]
	}
	return cat.Kitchen.Filler.Max
}

// checkArrangeUnits: each unit the arrangement places holds what its job needs; the sink, the hob and the
// fridge are always placed.
func (cat *Catalog) checkArrangeUnits() error {
	u := cat.Kitchen.Arrange.Units
	for _, job := range []struct {
		key, id, holds string
		required       bool
	}{{"sink", u.Sink, "sink", true}, {"hob", u.Hob, "hob", true}, {"dishwasher", u.Dishwasher, "dishwasher", false},
		{"washer", u.Washer, "washer", false}, {"fridge", u.Fridge, "fridge", true}, {"oven_column", u.OvenColumn, "oven", false},
		{"hood", u.Hood, "hood", false}} {
		if job.id == None && !job.required {
			continue
		}
		module, ok := cat.moduleByID[job.id]
		if !ok || module.Holds != job.holds || job.key == "oven_column" && module.Row != RowTall || job.key == "hood" && module.Row != RowWall {
			return fileError(KitchenFile, "arrange.units."+job.key, "%q: a unit of %s that holds the %s", job.id, ModulesFile, job.holds)
		}
	}
	if _, ok := cat.Appliance(KindDining, cat.Kitchen.Bench.Table); !ok {
		return fileError(KitchenFile, "bench.table", "%q is not a model of dining in %s", cat.Kitchen.Bench.Table, AppliancesFile)
	}
	for _, shape := range TableShapes { // the tray offers one of each
		if !slices.ContainsFunc(cat.Appliances.Values[KindDining].Options, func(table Appliance) bool { return table.Shape == shape }) {
			return fileError(AppliancesFile, "appliances.dining.options", "a table of shape %s is missing", shape)
		}
	}
	for _, shape := range BarShapes {
		if cat.Bars() && !slices.ContainsFunc(cat.Appliances.Values[KindBar].Options, func(bar Appliance) bool { return bar.Shape == shape }) {
			return fileError(AppliancesFile, "appliances.bar.options", "a bar counter of shape %s is missing", shape)
		}
	}
	if table := cat.Kitchen.Arrange.Table; table != None {
		if _, ok := cat.Appliance(KindDining, table); !ok {
			return fileError(KitchenFile, "arrange.table", "%q: none, or a model of dining in %s", table, AppliancesFile)
		}
	}
	return nil
}

func (cat *Catalog) checkMaterials() error {
	need := codeMaterials
	if cat.Smalls() {
		need = append(slices.Clip(need), smallMaterials...)
		for _, small := range cat.Appliances.Values[KindSmall].Options {
			if name, ok := shapeMaterials[small.Shape]; ok {
				need = append(need, name)
			}
		}
	}
	if slices.ContainsFunc(cat.Spaces, func(space Space) bool { return space.Ready && space.Planner == PlannerFurniture }) {
		need = append(slices.Clip(need), pieceMaterials...)
	}
	for _, name := range need {
		if _, ok := cat.Materials[name]; !ok {
			return fileError(MaterialsFile, "materials", "the material %q is missing: the planner draws with it", name)
		}
	}
	for name, material := range cat.Materials {
		key := "materials." + name
		if err := colour(MaterialsFile, key+".colour", material.Colour); err != nil {
			return err
		}
		if material.Metallic < 0 || material.Metallic > 1 || material.Roughness < 0 || material.Roughness > 1 {
			return fileError(MaterialsFile, key, "metallic and roughness are from 0 to 1")
		}
		if alpha := material.Alpha(); alpha <= 0 || alpha > 1 {
			return fileError(MaterialsFile, key+".opacity", "%g: above 0, at most 1", alpha)
		}
	}
	for i, named := range cat.Colours {
		if err := colour(MaterialsFile, fmt.Sprintf("colours[%d].colour", i), named.Colour); err != nil {
			return err
		}
	}
	return nil
}

func (cat *Catalog) checkTextures() error {
	cat.textureByID = map[string]Texture{}
	for i, texture := range cat.Textures {
		key := fmt.Sprintf("textures[%d]", i)
		if texture.ID == "" || texture.Name == "" {
			return fileError(TexturesFile, key, "id and name are required")
		}
		if _, twice := cat.textureByID[texture.ID]; twice {
			return fileError(TexturesFile, key+".id", "%q is there twice", texture.ID)
		}
		if err := oneOf(TexturesFile, key+".use", texture.Use, TextureUses); err != nil {
			return err
		}
		for _, file := range []struct{ name, path string }{{"file", texture.File}, {"thumb", texture.Thumb}} {
			if _, err := os.Stat(filepath.Join(cat.Dir, file.path)); err != nil {
				return fileError(TexturesFile, key+"."+file.name, "%q: %v", file.path, err)
			}
		}
		if !(texture.SizeM[0] > 0 && texture.SizeM[1] > 0) {
			return fileError(TexturesFile, key+".size_m", "%v: two sizes above 0, metres", texture.SizeM)
		}
		if err := colour(TexturesFile, key+".colour", texture.Colour); err != nil {
			return err
		}
		if source, err := url.Parse(texture.Source); err != nil || source.Host == "" || source.Scheme == "" || texture.Licence == "" {
			return fileError(TexturesFile, key, "source, the whole address it is from, and licence are required")
		}
		cat.textureByID[texture.ID] = texture
	}
	return nil
}

func (cat *Catalog) checkFinishes() error {
	// The catalog of an earlier version has no bar end panels: they come in the worktop's finish, as they did then.
	if top, ok := cat.Finishes.Values["worktop"]; ok {
		if _, ok := cat.Finishes.Values["panels"]; !ok {
			top.Name = "Bar end panels"
			cat.Finishes.Values["panels"], cat.Finishes.Keys = top, append(cat.Finishes.Keys, "panels")
		}
	}
	for _, key := range SurfaceKeys {
		surface, ok := cat.Finishes.Values[key]
		if !ok {
			if !slices.Contains(kitchenSurfaces, key) { // wanted where a room shows it (checkSpace)
				continue
			}
			return fileError(MaterialsFile, "finishes", "the surface %q is missing", key)
		}
		for _, use := range append([]string{surface.Use}, surface.Also...) {
			if err := oneOf(MaterialsFile, "finishes."+key+".use", use, TextureUses); err != nil {
				return err
			}
		}
		if err := cat.CheckFinish(key, surface.Default); err != nil {
			return fileError(MaterialsFile, "finishes."+key+".default", "%v", err)
		}
	}
	for _, key := range cat.Finishes.Keys {
		if err := oneOf(MaterialsFile, "finishes."+key, key, SurfaceKeys); err != nil {
			return err
		}
	}
	return nil
}

// CheckFinish says whether a finish suits a surface: a texture of the surface's use, a colour, or the two.
func (cat *Catalog) CheckFinish(surface string, finish Finish) error {
	if finish.Texture != "" {
		texture, ok := cat.textureByID[finish.Texture]
		if !ok {
			return fmt.Errorf("%q is not a texture of %s", finish.Texture, TexturesFile)
		}
		if takes := cat.Finishes.Values[surface]; !takes.Takes(texture.Use) {
			return fmt.Errorf("the texture %q is for %s, the surface takes %s", finish.Texture, texture.Use, takes.Use)
		}
		if finish.Colour == "" {
			return nil
		}
	}
	return checkColour(finish.Colour)
}

// IsColour says whether a text is a colour #rrggbb.
func IsColour(text string) bool { return hexColour.MatchString(text) }

// checkFree: a shape of its own, and no other, says what its corners may be; one that says nothing of a grid gets one.
func checkFree(key string, shape Shape) error {
	free := shape.Free
	if (free != nil) != (shape.ID == ShapeCustom) {
		return fileError(RoomsFile, key+".free", "a shape %s has it, and no other", ShapeCustom)
	}
	if free == nil {
		return nil
	}
	if free.Grid == nil {
		step := gridStep
		free.Grid = &step
	}
	switch {
	case free.Corners[0] < 3 || free.Corners[1] < free.Corners[0] || free.Corners[1] > MostWalls:
		return fileError(RoomsFile, key+".free.corners", "%d to %d: the fewest and the most, from 3 to %d", free.Corners[0], free.Corners[1], MostWalls)
	case !(free.Angle > 0 && free.Angle < 60):
		return fileError(RoomsFile, key+".free.angle", "%g: above 0 and under 60 degrees", free.Angle)
	case !(free.Wall > 0 && free.Wall < free.Across):
		return fileError(RoomsFile, key+".free.wall", "%g: above 0 and under how far across the room may be, %g", free.Wall, free.Across)
	case len(shape.Openings) > 0:
		return fileError(RoomsFile, key+".openings", "a new one starts as the first shape with sizes, with that one's")
	case free.Grid.Min < 0.001 || slices.ContainsFunc([]float64{free.Grid.Min, free.Grid.Default, free.Grid.Max}, func(v float64) bool { return math.Abs(v*1000-math.Round(v*1000)) > 1e-6 }):
		return fileError(RoomsFile, key+".free.grid", "min %g, default %g, max %g: whole millimetres, 0.001 or more, as the step is typed", free.Grid.Min, free.Grid.Default, free.Grid.Max)
	}
	return checkParam(key+".free.grid", *free.Grid)
}

func (cat *Catalog) checkRooms() error {
	ids := map[string]bool{}
	for i, shape := range cat.Shapes {
		key := fmt.Sprintf("shapes[%d]", i)
		params, known := ShapeParams[shape.ID]
		if !known || ids[shape.ID] {
			return fileError(RoomsFile, key+".id", "%q is not one of %s, or is there twice", shape.ID, strings.Join(slices.Sorted(maps.Keys(ShapeParams)), ", "))
		}
		ids[shape.ID] = true
		if !slices.Equal(slices.Sorted(slices.Values(shape.Params.Keys)), slices.Sorted(slices.Values(params))) {
			return fileError(RoomsFile, key+".params", "the shape takes %s", strings.Join(params, ", "))
		}
		for _, name := range params {
			if err := checkParam(key+".params."+name, shape.Params.Values[name]); err != nil {
				return err
			}
		}
		if err := checkFree(key, shape); err != nil {
			return err
		}
		if err := cat.checkDefaults(RoomsFile, key, shape.ID, shape.Openings); err != nil {
			return err
		}
	}
	if !slices.ContainsFunc(cat.Shapes, func(shape Shape) bool { return shape.Free == nil }) {
		return fileError(RoomsFile, "shapes", "at least one shape with sizes is required")
	}
	if err := checkParam("height", cat.Height); err != nil {
		return err
	}
	if err := positive(RoomsFile, "wall_thickness", cat.WallThickness); err != nil {
		return err
	}
	if _, niches := cat.Openings["niche"]; (niches || cat.PlanCut != 0) && !(cat.PlanCut > 0 && cat.PlanCut < cat.Height.Min) {
		return fileError(RoomsFile, "plan_cut", "%g: above 0 and under the lowest ceiling, height.min %g, with niches (it says how the plan draws them)", cat.PlanCut, cat.Height.Min)
	}
	for _, kind := range slices.Sorted(maps.Keys(cat.Openings)) {
		if err := oneOf(RoomsFile, "openings."+kind, kind, OpeningKeys); err != nil {
			return err
		}
	}
	for _, known := range openings {
		kind := known.kind
		opening, ok := cat.Openings[kind]
		if !ok && known.optional {
			continue
		}
		if !ok || opening.Name == "" {
			return fileError(RoomsFile, "openings."+kind, "it is required, with a name")
		}
		opening.Clear = known.clear
		switch {
		case opening.Aside != nil:
			if *opening.Aside < 0 || !opening.KeepsClear() {
				return fileError(RoomsFile, "openings."+kind+".aside", "%g: 0 or more, and only of what keeps room clear", *opening.Aside)
			}
			opening.Clearance = *opening.Aside
		case opening.Clear == ClearLight || opening.Clear == ClearRecess || opening.Clear == ClearOpen || !opening.KeepsClear():
			opening.Clearance = 0
		default:
			opening.Clearance = cat.Kitchen.Rules.DoorClearance
		}
		cat.Openings[kind] = opening
		if err := positive(RoomsFile, "openings."+kind+".width", opening.Width); err != nil {
			return err
		}
		if wrong := opening.Wrong(opening.Sill, opening.Height); wrong != "" {
			return fileError(RoomsFile, "openings."+kind, "it %s", wrong)
		}
		if err := CheckRise(kind, opening.Rise, opening.Height); err != nil {
			return fileError(RoomsFile, "openings."+kind, "%v", err)
		}
		if low := opening.Under(cat.Height.Min); low < 0 || opening.Wrong(opening.Sill, low) != "" || CheckRise(kind, opening.Rise, low) != nil {
			return fileError(RoomsFile, "openings."+kind, "sill %g, rise %g: there is no room for it under the lowest ceiling, height.min %g", opening.Sill, opening.Rise, cat.Height.Min)
		}
		if opening.Clear == ClearNone && (opening.Height != 0 || opening.Sill != 0) {
			return fileError(RoomsFile, "openings."+kind, "height %g, sill %g: a riser runs from the floor to the ceiling, with neither", opening.Height, opening.Sill)
		}
		if deep := opening.Clear == ClearBody || opening.Clear == ClearRecess || opening.Clear == ClearPlate; opening.Standoff < 0 || opening.Depth < 0 || deep != (opening.Depth > 0) {
			return fileError(RoomsFile, "openings."+kind, "standoff %g, depth %g: a standoff of 0 or more; a depth above 0 for a radiator, a niche, a socket and a switch, none for anything else (a riser is as deep as it is wide)", opening.Standoff, opening.Depth)
		}
		if recess := opening.Clear == ClearRecess; recess != (opening.Deepest > 0) || recess && opening.Deepest < opening.Depth {
			return fileError(RoomsFile, "openings."+kind, "deepest %g: a niche's, no shallower than its depth %g; none for anything else", opening.Deepest, opening.Depth)
		}
	}
	return cat.checkBlocks()
}

// Under is how high an opening of a kind is under a ceiling: no higher than it.
func (k OpeningKind) Under(ceiling float64) float64 { return math.Min(k.Height, ceiling-k.Sill) }

// Wrong is what is wrong with an opening so high and so far from the floor, "" when nothing is.
func (k OpeningKind) Wrong(sill, height float64) string {
	switch {
	case k.Clear != ClearNone && !(height > 0):
		return "has no height"
	case k.Walked() && sill > 0:
		return "is off the floor: one walks through it"
	}
	return ""
}

// CheckRise says whether an opening of a kind and a height may have its curve rise so high.
func CheckRise(kind string, rise, height float64) error {
	if !(rise >= 0 && rise <= height+1e-6) || rise > 0 && kind != "arch" {
		return fmt.Errorf("rise is %g: an arch's, from 0 to its height %g", rise, height)
	}
	return nil
}

func checkParam(key string, param Param) error {
	if param.Label == "" || !(param.Min <= param.Default && param.Default <= param.Max) || param.Min < 0 {
		return fileError(RoomsFile, key, "a label and min ≤ default ≤ max are required")
	}
	return nil
}

// Class is the class of a key.
func (cat *Catalog) Class(key string) Class { return cat.classByKey[key] }

// Module is the module of an id, and whether there is one.
func (cat *Catalog) Module(id string) (Module, bool) {
	module, ok := cat.moduleByID[id]
	return module, ok
}

// Texture is the texture of an id, and whether there is one.
func (cat *Catalog) Texture(id string) (Texture, bool) {
	texture, ok := cat.textureByID[id]
	return texture, ok
}

// Appliance is the option of a kind, and whether there is one.
func (cat *Catalog) Appliance(kind, id string) (Appliance, bool) {
	for _, option := range cat.Appliances.Values[kind].Options {
		if option.ID == id {
			return option, true
		}
	}
	return Appliance{}, false
}

// Table is the table to place of a shape: the one Arrange places when it has that shape, else the first that has.
// Of no shape ("") it is the one Arrange places, else the first with sides.
func (cat *Catalog) Table(shape string) Appliance {
	own, placed := cat.Appliance(KindDining, cat.Kitchen.Arrange.Table)
	if placed && (shape == "" || own.Shape == shape) {
		return own
	}
	if shape == "" {
		shape = ShapeRectangle
	}
	for _, table := range cat.Appliances.Values[KindDining].Options {
		if table.Shape == shape {
			return table
		}
	}
	return own
}

// Bar is the bar counter to place of a shape: the first that has it.
func (cat *Catalog) Bar(shape string) Appliance {
	options := cat.Appliances.Values[KindBar].Options
	for _, bar := range options {
		if bar.Shape == shape {
			return bar
		}
	}
	return options[0]
}

// Shape is the shape of an id, and whether there is one.
func (cat *Catalog) Shape(id string) (Shape, bool) {
	for _, shape := range cat.Shapes {
		if shape.ID == id {
			return shape, true
		}
	}
	return Shape{}, false
}

// RGB is a colour #rrggbb as three numbers from 0 to 1 (sRGB), black for anything else.
func RGB(hex string) [3]float64 {
	var rgb [3]float64
	if !IsColour(hex) {
		return rgb
	}
	for i := range rgb {
		value, _ := strconv.ParseUint(hex[1+2*i:3+2*i], 16, 8)
		rgb[i] = float64(value) / 255
	}
	return rgb
}

func near(a, b float64) bool { return a-b < 1e-6 && b-a < 1e-6 }

// checkDefaults: what a new room of a shape has in its walls.
func (cat *Catalog) checkDefaults(file, key, shape string, openings []DefaultOpening) error {
	for j, opening := range openings {
		okey := fmt.Sprintf("%s.openings[%d]", key, j)
		if err := oneOf(file, okey+".kind", opening.Kind, OpeningKeys); err != nil {
			return err
		}
		if opening.Wall < 0 || opening.Wall >= ShapeWalls[shape] {
			return fileError(file, okey+".wall", "%d: the shape has walls 0 to %d", opening.Wall, ShapeWalls[shape]-1)
		}
		if opening.Offset < 0 {
			return fileError(file, okey+".offset", "%g: 0 or more", opening.Offset)
		}
		if opening.Swing != "" && (opening.Swing != SwingOut || opening.Kind != "door") {
			return fileError(file, okey+".swing", "%q: %s for a door that opens out of the room, or left out", opening.Swing, SwingOut)
		}
	}
	return nil
}

// Space is a space of the catalog that is ready to plan.
func (cat *Catalog) Space(id string) (Space, bool) {
	for _, space := range cat.Spaces {
		if space.ID == id && space.Ready {
			return space, true
		}
	}
	return Space{}, false
}
