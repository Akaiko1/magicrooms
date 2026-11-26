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
	"os"
	"path/filepath"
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
	Appliances    Ordered[ApplianceKind] `json:"appliances"`
	Materials     map[string]Material    `json:"materials"`
	Finishes      Ordered[Surface]       `json:"finishes"`
	Colours       []NamedColour          `json:"colours"`
	Textures      []Texture              `json:"textures"`
	Shapes        []Shape                `json:"shapes"`
	Height        Param                  `json:"height"`
	WallThickness float64                `json:"wall_thickness"`
	Openings      map[string]OpeningKind `json:"openings"`
	Spaces        []Space                `json:"spaces"`
	classByKey    map[string]Class
	moduleByID    map[string]Module
	textureByID   map[string]Texture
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
	} `yaml:"wall_cabinet" json:"wall_cabinet"`
	Tall struct {
		Depth float64 `yaml:"depth" json:"depth"`
	} `yaml:"tall" json:"tall"`
	Handle struct {
		Length    float64 `yaml:"length" json:"length"`
		Thickness float64 `yaml:"thickness" json:"thickness"`
		Standoff  float64 `yaml:"standoff" json:"standoff"`
	} `yaml:"handle" json:"handle"`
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
	Rules Rules `yaml:"rules" json:"rules"`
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
	// UnitWidth is how wide a unit comes, with its first model: worked out on loading.
	UnitWidth float64 `yaml:"-" json:"unit_width"`
	Corner    bool    `yaml:"corner" json:"corner,omitempty"`
	Filler    bool    `yaml:"filler" json:"filler,omitempty"`
	Upper     string  `yaml:"upper" json:"upper"` // the wall module the arrangement hangs above it, or None
}

// Rows of modules.
const (
	RowBase = "base"
	RowTall = "tall"
	RowFree = "free"
	RowWall = "wall"
)

// OnFloor says whether a module of the row stands on the floor; AboveWorktop whether it takes the wall
// above the worktop. A tall unit does both.
func OnFloor(row string) bool      { return row != RowWall }
func AboveWorktop(row string) bool { return row == RowWall || row == RowTall }

// Space is a kind of room the planner plans (spaces.yaml).
type Space struct {
	ID    string `yaml:"id" json:"id"`
	Name  string `yaml:"name" json:"name"`
	Ready bool   `yaml:"ready" json:"ready"`
}

// ApplianceKind is one kind of appliance, the kitchen zone it belongs to and its models (appliances.yaml).
type ApplianceKind struct {
	Zone    string      `yaml:"zone" json:"zone,omitempty"`
	Options []Appliance `yaml:"options" json:"options"`
}

// Zones are the kitchen's work zones an appliance kind belongs to.
var Zones = []string{"cooking", "washing", "cooling"}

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
	Bowls        int     `yaml:"bowls" json:"bowls,omitempty"`
	Seats        int     `yaml:"seats" json:"seats,omitempty"`
	Round        bool    `yaml:"round" json:"round,omitempty"`
}

// None is the option id that leaves an appliance out.
const None = "none"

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
	Name    string `yaml:"name" json:"name"`
	Use     string `yaml:"use" json:"use"`
	Default Finish `yaml:"default" json:"default"`
}

// Finish is a texture of textures.yaml or a plain colour.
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
}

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
}

// OpeningKind is what can stand in a wall: a door, a window, a radiator, a water riser.
type OpeningKind struct {
	Name   string  `yaml:"name" json:"name"`
	Width  float64 `yaml:"width" json:"width"`
	Height float64 `yaml:"height" json:"height"`
	Sill   float64 `yaml:"sill" json:"sill"`
	Depth  float64 `yaml:"depth" json:"depth"`
	Blocks string  `yaml:"blocks" json:"blocks"`
}

// What an opening keeps clear in front of it.
const (
	BlocksAll  = "all"
	BlocksBase = "base"
	BlocksTall = "tall"
	BlocksWall = "wall"
	BlocksNone = "none"
)

// The names the code builds with: classes it gives the parts it draws, modules the arrangement places,
// appliance kinds, materials, finished surfaces, shapes and their sizes, and what stands in walls. The
// catalog must have each; their numbers and names stay settings.
var (
	codeClasses = []string{"floor", "wall", "ceiling", "door", "window", "radiator", "riser", "base_cabinet",
		"wall_cabinet", "tall_cabinet", "worktop", "backsplash", "sink", "hob", "oven", "microwave", "hood",
		"fridge", "dishwasher", "washer", "table", "chair"}
	codeModules = []string{"drawers", "doors", "sink", "cooking", "dishwasher", "washer", "corner", "filler",
		"pantry", "oven_column", "fridge_column", "fridge", "cooker", "wall_cabinet", "wall_shelf", "hood_cabinet",
		"chimney_hood", "cooking_oven", "oven_microwave_column", "microwave_cabinet"}
	// codeSpaces are the spaces the planner can plan.
	codeSpaces = []string{"kitchen"}
	// ApplianceKinds are the kinds of appliance, in the order of the form.
	ApplianceKinds = []string{"fridge", "hob", "oven", "microwave", "hood", "sink", "dishwasher", "washer", "dining"}
	codeMaterials  = []string{"carcass", "plinth", "steel", "black_glass", "window_glass", "enamel", "frame",
		"door_leaf", "radiator", "pipe", "ceiling", "chair"}
	// SurfaceKeys are the finished surfaces.
	SurfaceKeys = []string{"walls", "floor", "fronts", "wall_fronts", "worktop", "backsplash", "table"}
	// TextureUses are what a texture can be for.
	TextureUses = []string{"wallpaper", "front", "worktop", "floor", "backsplash"}
	// ShapeParams are the sizes each shape takes.
	ShapeParams = map[string][]string{
		"rectangle": {"width", "depth"},
		"l_shape":   {"width", "depth", "cut_width", "cut_depth"},
		"niche":     {"width", "depth", "cut_width", "cut_depth", "cut_offset"},
		"chamfer":   {"width", "depth", "cut_width"},
	}
	// ShapeWalls is how many walls each shape has.
	ShapeWalls  = map[string]int{"rectangle": 4, "l_shape": 6, "niche": 8, "chamfer": 5}
	OpeningKeys = []string{"door", "window", "radiator", "riser"}
	rows        = []string{RowBase, RowTall, RowFree, RowWall}
	fronts      = []string{"doors", "drawers", "panel", "none"}
	blocks      = []string{BlocksAll, BlocksBase, BlocksTall, BlocksWall, BlocksNone}
	hexColour   = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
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
)

// Load reads and checks the catalog folder. textures.yaml may be missing: the finishes are then colours.
func Load(dir string) (*Catalog, error) {
	cat := &Catalog{Dir: dir}
	var classes struct {
		Classes []Class `yaml:"classes"`
	}
	var modules struct {
		Modules []Module `yaml:"modules"`
	}
	var appliances struct {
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
		Openings      map[string]OpeningKind `yaml:"openings"`
	}
	var spaces struct {
		Spaces []Space `yaml:"spaces"`
	}
	for _, file := range []struct {
		name     string
		into     any
		optional bool
	}{
		{ClassesFile, &classes, false}, {KitchenFile, &cat.Kitchen, false}, {ModulesFile, &modules, false},
		{AppliancesFile, &appliances, false}, {MaterialsFile, &materials, false}, {TexturesFile, &textures, true},
		{RoomsFile, &rooms, false}, {SpacesFile, &spaces, false},
	} {
		if err := readStrict(filepath.Join(dir, file.name), file.into); err != nil {
			if file.optional && errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, err
		}
	}
	cat.Classes, cat.Modules, cat.Appliances = classes.Classes, modules.Modules, appliances.Appliances
	cat.Materials, cat.Finishes, cat.Colours = materials.Materials, materials.Finishes, materials.Colours
	cat.Textures = textures.Textures
	cat.Shapes, cat.Height, cat.WallThickness, cat.Openings = rooms.Shapes, rooms.Height, rooms.WallThickness, rooms.Openings
	cat.Spaces = spaces.Spaces
	for _, check := range []func() error{cat.checkClasses, cat.checkKitchen, cat.checkModules, cat.checkAppliances,
		cat.checkModels, cat.checkArrangeUnits, cat.checkMaterials, cat.checkTextures, cat.checkFinishes, cat.checkRooms, cat.checkSpaces} {
		if err := check(); err != nil {
			return nil, err
		}
	}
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
	if !hexColour.MatchString(value) {
		return fileError(file, key, "%q is not a colour #rrggbb", value)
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
	for _, key := range codeClasses {
		if _, ok := cat.classByKey[key]; !ok {
			return fileError(ClassesFile, "classes", "the class %q is missing: the planner draws parts of it", key)
		}
	}
	return nil
}

func (cat *Catalog) checkKitchen() error {
	k := cat.Kitchen
	for _, value := range []struct {
		key    string
		number float64
	}{
		{"base.plinth", k.Base.Plinth}, {"base.carcass", k.Base.Carcass}, {"base.depth", k.Base.Depth},
		{"base.front", k.Base.Front}, {"base.gap", k.Base.Gap}, {"base.max_door", k.Base.MaxDoor}, {"worktop.thickness", k.Worktop.Thickness},
		{"worktop.depth", k.Worktop.Depth}, {"worktop.island_depth", k.Worktop.IslandDepth},
		{"wall_cabinet.height", k.WallCabinet.Height}, {"wall_cabinet.depth", k.WallCabinet.Depth},
		{"wall_cabinet.above_worktop", k.WallCabinet.AboveWorktop}, {"wall_cabinet.shelf", k.WallCabinet.Shelf},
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
		{"rules.window_sill_over_worktop", k.Rules.WindowSillOverWorktop},
	} {
		if err := positive(KitchenFile, value.key, value.number); err != nil {
			return err
		}
	}
	if k.Chair.Tuck >= 1 {
		return fileError(KitchenFile, "chair.tuck", "%g: a share of the chair's depth, below 1", k.Chair.Tuck)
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
	if k.Worktop.WallGap < 0 || k.Base.PlinthSetback < 0 {
		return fileError(KitchenFile, "worktop.wall_gap, base.plinth_setback", "0 or more")
	}
	return nil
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
		takesAppliance := module.Row == RowFree
		switch {
		case module.Filler && len(module.Widths) > 0:
			return fileError(ModulesFile, key+".widths", "a filler takes any width from filler.min to filler.max of %s", KitchenFile)
		case !module.Filler && !takesAppliance && len(module.Widths) == 0:
			return fileError(ModulesFile, key+".widths", "the widths the module comes in are required")
		}
		for j, width := range module.Widths {
			if err := positive(ModulesFile, fmt.Sprintf("%s.widths[%d]", key, j), width); err != nil {
				return err
			}
			if j > 0 && width <= module.Widths[j-1] {
				return fileError(ModulesFile, key+".widths", "%v: from the narrowest up", module.Widths)
			}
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
	for _, kind := range cat.Appliances.Keys {
		if err := oneOf(AppliancesFile, "appliances."+kind, kind, ApplianceKinds); err != nil {
			return err
		}
	}
	for _, kind := range ApplianceKinds {
		appliance, ok := cat.Appliances.Values[kind]
		if !ok {
			return fileError(AppliancesFile, "appliances", "the kind %q is missing", kind)
		}
		if kind != "dining" {
			if err := oneOf(AppliancesFile, "appliances."+kind+".zone", appliance.Zone, Zones); err != nil {
				return err
			}
		}
		ids := map[string]bool{}
		for i, option := range appliance.Options {
			key := fmt.Sprintf("appliances.%s.options[%d]", kind, i)
			if option.ID == "" || option.Name == "" || ids[option.ID] {
				return fileError(AppliancesFile, key, "an id no other option has and a name are required")
			}
			ids[option.ID] = true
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
			if err := cat.checkOption(kind, key, option); err != nil {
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
	case "sink":
		if option.Bowls != 1 && option.Bowls != 2 {
			return fileError(AppliancesFile, key+".bowls", "%d: 1 or 2", option.Bowls)
		}
	case "dining":
		if option.Seats < 1 || option.Seats > 8 {
			return fileError(AppliancesFile, key+".seats", "%d: from 1 to 8", option.Seats)
		}
		return nil
	}
	return positive(AppliancesFile, key+".module", option.Module)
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
			if len(module.Widths) > 0 && model.Module > 0 && !slices.ContainsFunc(module.Widths, func(width float64) bool { return width >= model.Module-1e-6 }) {
				return fileError(ModulesFile, fmt.Sprintf("%s.models[%d]", key, j), "%s takes a %g m unit: wider than every width of %s", id, model.Module, module.ID)
			}
		}
		for kind, id := range module.Also {
			if _, ok := cat.Appliance(kind, id); !ok {
				return fileError(ModulesFile, key+".also."+kind, "%q is not a model of %s in %s", id, kind, AppliancesFile)
			}
		}
	}
	for i := range cat.Modules {
		cat.Modules[i].UnitWidth = cat.unitWidth(cat.Modules[i])
		cat.moduleByID[cat.Modules[i].ID] = cat.Modules[i]
	}
	return nil
}

// unitWidth is how wide a unit comes with its first model: its model's unit width, else the preferred
// width if the unit comes in it, else its narrowest; a freestanding appliance is as wide as its model.
func (cat *Catalog) unitWidth(module Module) float64 {
	var model Appliance
	if module.Holds != "" {
		model, _ = cat.Appliance(module.Holds, module.Models[0])
	}
	has := func(width float64) bool {
		return slices.ContainsFunc(module.Widths, func(w float64) bool { return near(w, width) })
	}
	switch {
	case model.Module > 0 && (len(module.Widths) == 0 || has(model.Module)):
		return model.Module
	case has(cat.Kitchen.Arrange.PreferredWidth):
		return cat.Kitchen.Arrange.PreferredWidth
	case len(module.Widths) > 0:
		return module.Widths[0]
	case module.Filler:
		return cat.Kitchen.Filler.Max
	}
	return model.Width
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
	if table := cat.Kitchen.Arrange.Table; table != None {
		if _, ok := cat.Appliance("dining", table); !ok {
			return fileError(KitchenFile, "arrange.table", "%q: none, or a model of dining in %s", table, AppliancesFile)
		}
	}
	return nil
}

func (cat *Catalog) checkMaterials() error {
	for _, name := range codeMaterials {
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
		if texture.Licence == "" || texture.Source == "" {
			return fileError(TexturesFile, key, "source and licence are required")
		}
		cat.textureByID[texture.ID] = texture
	}
	return nil
}

func (cat *Catalog) checkFinishes() error {
	for _, key := range SurfaceKeys {
		surface, ok := cat.Finishes.Values[key]
		if !ok {
			return fileError(MaterialsFile, "finishes", "the surface %q is missing", key)
		}
		if err := oneOf(MaterialsFile, "finishes."+key+".use", surface.Use, TextureUses); err != nil {
			return err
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

// CheckFinish says whether a finish suits a surface: a texture of the surface's use, or a colour.
func (cat *Catalog) CheckFinish(surface string, finish Finish) error {
	switch {
	case finish.Texture != "" && finish.Colour != "":
		return fmt.Errorf("a texture or a colour, not both")
	case finish.Texture != "":
		texture, ok := cat.textureByID[finish.Texture]
		if !ok {
			return fmt.Errorf("%q is not a texture of %s", finish.Texture, TexturesFile)
		}
		if use := cat.Finishes.Values[surface].Use; texture.Use != use {
			return fmt.Errorf("the texture %q is for %s, the surface takes %s", finish.Texture, texture.Use, use)
		}
		return nil
	default:
		if !hexColour.MatchString(finish.Colour) {
			return fmt.Errorf("%q is not a colour #rrggbb", finish.Colour)
		}
		return nil
	}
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
		for j, opening := range shape.Openings {
			okey := fmt.Sprintf("%s.openings[%d]", key, j)
			if err := oneOf(RoomsFile, okey+".kind", opening.Kind, OpeningKeys); err != nil {
				return err
			}
			if opening.Wall < 0 || opening.Wall >= ShapeWalls[shape.ID] {
				return fileError(RoomsFile, okey+".wall", "%d: the shape has walls 0 to %d", opening.Wall, ShapeWalls[shape.ID]-1)
			}
			if opening.Offset < 0 {
				return fileError(RoomsFile, okey+".offset", "%g: 0 or more", opening.Offset)
			}
		}
	}
	if len(cat.Shapes) == 0 {
		return fileError(RoomsFile, "shapes", "at least one shape is required")
	}
	if err := checkParam("height", cat.Height); err != nil {
		return err
	}
	if err := positive(RoomsFile, "wall_thickness", cat.WallThickness); err != nil {
		return err
	}
	for _, kind := range OpeningKeys {
		opening, ok := cat.Openings[kind]
		if !ok {
			return fileError(RoomsFile, "openings", "%q is missing", kind)
		}
		if err := oneOf(RoomsFile, "openings."+kind+".blocks", opening.Blocks, blocks); err != nil {
			return err
		}
		if err := positive(RoomsFile, "openings."+kind+".width", opening.Width); err != nil {
			return err
		}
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
	if !hexColour.MatchString(hex) {
		return rgb
	}
	for i := range rgb {
		value, _ := strconv.ParseUint(hex[1+2*i:3+2*i], 16, 8)
		rgb[i] = float64(value) / 255
	}
	return rgb
}

func near(a, b float64) bool { return a-b < 1e-6 && b-a < 1e-6 }

func (cat *Catalog) checkSpaces() error {
	ids := map[string]bool{}
	for i, space := range cat.Spaces {
		key := fmt.Sprintf("spaces[%d]", i)
		if space.ID == "" || space.Name == "" || ids[space.ID] {
			return fileError(SpacesFile, key, "an id no other space has and a name are required")
		}
		ids[space.ID] = true
		if space.Ready && !slices.Contains(codeSpaces, space.ID) {
			return fileError(SpacesFile, key+".ready", "the planner cannot plan a %s yet: %s", space.ID, strings.Join(codeSpaces, ", "))
		}
	}
	for _, id := range codeSpaces {
		if !ids[id] {
			return fileError(SpacesFile, "spaces", "the space %q is missing: the planner plans it", id)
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
