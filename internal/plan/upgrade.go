package plan

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/Akaiko1/magicrooms/internal/catalog"
)

// Read is the plan in the text of a plan file of any version, checked. A surface the file does not know of has the
// finish a new plan gives it.
func Read(cat *catalog.Catalog, data []byte) (*Spec, error) {
	var file map[string]any
	err := json.Unmarshal(data, &file)
	if err == nil && file == nil {
		err = errors.New("there is nothing in it")
	}
	if err != nil {
		return nil, fmt.Errorf("it is not a plan file: %w", err)
	}
	upgrade(cat, file)
	if data, err = json.Marshal(file); err != nil {
		return nil, err
	}
	spec := &Spec{}
	if err := Decode(bytes.NewReader(data), spec); err != nil {
		return nil, fmt.Errorf("it is not a plan file: %w", err)
	}
	spec.fillFinishes(cat)
	return spec, spec.Check(cat)
}

// FileSuffix ends the name of a plan file of a kind of room: the export's and the page's Save as name theirs so. A file
// opens by what it says, whatever its name.
func FileSuffix(space string) string { return "." + space + ".json" }

// Folder is the folder a plan's files are saved to: its name, and for a room that is no kitchen what it is, so that a
// kitchen and a bedroom of one name do not write over each other's drawings.
func Folder(spec *Spec) string {
	if spec.kitchen() {
		return spec.Name
	}
	return spec.Name + "." + spec.Space
}

// Write writes the text of a plan file, as Read reads it back: the one writer of plan files.
func Write(w io.Writer, spec *Spec) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(spec)
}

// Decode reads one JSON value and refuses what the value has no place for and what comes after it: what a plan says is
// not lost unsaid.
func Decode(from io.Reader, into any) error {
	decoder := json.NewDecoder(from)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return errors.New("there is more after it")
	}
	return nil
}

// upgrade brings a plan file of any version to the form Decode reads, filling in what it leaves out; what it says
// wrong stays, for Decode to refuse. Before 0.1.0 units stood side by side from where their run started, and the plan
// chose the appliance models for the whole kitchen. Wall cabinets those plans only implied are not made up: Arrange
// or the tray adds them.
func upgrade(cat *catalog.Catalog, file map[string]any) {
	models, chosen := take[map[string]any](file, "appliances"), map[string]string{}
	for kind := range models {
		chosen[kind] = take[string](models, kind)
	}
	if len(models) > 0 {
		file["appliances"] = models // none of them a model's name
	}
	if !given(file, "space") {
		file["space"] = defaultSpace
	}
	// A bar counter's end panels were in its worktop's finish before they had their own: theirs is that, where it suits
	// them (a catalog may give them textures of another use), else a new plan's (fillFinishes). A room of furniture has none.
	if finishes, ok := file["finishes"].(map[string]any); ok && file["space"] == catalog.SpaceKitchen && !given(finishes, "panels") && given(finishes, "worktop") {
		top, _ := finishes["worktop"].(map[string]any)
		texture, _ := top["texture"].(string)
		colour, _ := top["colour"].(string)
		if cat.CheckFinish("panels", catalog.Finish{Texture: texture, Colour: colour}) == nil {
			finishes["panels"] = finishes["worktop"]
		}
	}
	for _, run := range objects(file["runs"]) {
		next := take[float64](run, "from")
		take[float64](run, "to")
		for _, module := range objects(run["modules"]) {
			if !given(module, "at") {
				module["at"] = next
			}
			at, _ := module["at"].(float64)
			width, _ := module["width"].(float64)
			next = at + width
			kind, _ := module["kind"].(string)
			unit, _ := cat.Module(kind)
			if id := chosen[unit.Holds]; !given(module, "model") && slices.Contains(unit.Models, id) {
				module["model"] = id
			}
			take[string](module, "upper")
		}
	}
	for _, item := range objects(file["items"]) {
		// A table of a file made before there were models takes one; a bench or a bar counter always names its own.
		if kind, _ := item["kind"].(string); given(item, "model") || kind != "" && kind != catalog.KindDining {
			continue
		}
		item["model"] = cat.Table("").ID
		if id := chosen[catalog.KindDining]; id != "" && id != catalog.None {
			item["model"] = id
		}
	}
}

// objects are the objects of a list.
func objects(list any) []map[string]any {
	values, _ := list.([]any)
	var out []map[string]any
	for _, value := range values {
		if object, ok := value.(map[string]any); ok {
			out = append(out, object)
		}
	}
	return out
}

// take is what an object says under a key that Decode has no place for, taken out of it; what is not such a value stays,
// for Decode to refuse.
func take[T any](object map[string]any, key string) T {
	value, ok := object[key].(T)
	if ok || object[key] == nil {
		delete(object, key)
	}
	return value
}

// given says whether an object says anything under a key, right or wrong.
func given(object map[string]any, key string) bool { return object[key] != nil && object[key] != "" }
