# Magic Rooms reference

How the planner behaves in detail, what it writes, and what you can change in its catalog. The
[front page](../README.md) has the short version.

## Contents

- [Terms and abbreviations](#terms-and-abbreviations)
- [Running](#running)
- [Using it](#using-it)
- [Saved files](#saved-files)
- [Point classes](#point-classes)
- [The catalog](#the-catalog)
- [Planning rules](#planning-rules)
- [Third-party material](#third-party-material)
- [Development](#development)

## Terms and abbreviations

| Term | Meaning |
|---|---|
| 3D | three-dimensional: the room as a model you turn and look into |
| API | Application Programming Interface: the planner's HTTP endpoints under `/api/` |
| CC0 | Creative Commons Zero: a public-domain dedication; the textures carry it |
| CLI | Command-Line Interface: the `magicrooms` command |
| DW | dishwasher, as the plan labels it |
| GLB | binary glTF: the model, its textures and its buffers in one file |
| glTF | GL Transmission Format 2.0, the Khronos Group's open format for 3D scenes |
| GL | Graphics Library, as in glTF |
| HTTP | Hypertext Transfer Protocol |
| JSON | JavaScript Object Notation: the plan files and the API's data |
| MIT | the MIT Licence of three.js |
| NKBA | National Kitchen & Bath Association (United States): the planning rules come from its guidelines |
| PDF | Portable Document Format: the project's documents to print |
| A3, A4 | the ISO 216 paper sizes the documents print on: 420 × 297 mm and 210 × 297 mm |
| GOST | Gosudarstvenny Standart, a Russian state standard: GOST 2.302 gives the series of drawing scales |
| ISO | International Organization for Standardization |
| SIL OFL | the Open Font Licence of SIL International: the IBM Plex fonts carry it |
| PLY | Polygon File Format: the binary point cloud with normals, colours and classes |
| RGB | red, green, blue: a point's colour |
| SVG | Scalable Vector Graphics: the plan and the elevations |
| UV | texture coordinates of a surface; here in metres, so a texture keeps its real size |
| SP | Svod Pravil, a Russian code of practice: the source of one boiler distance |
| BS | British Standard: BS 7671, the UK wiring rules, sets no distance from a socket to a sink |
| DIN | Deutsches Institut für Normung, the German standards body: DIN 18015-3 gives the height of sockets over a worktop and how far a switch is from a door |
| ECA | Electrical Contractors' Association (UK): a source of the distance from a socket to a sink |
| TV | television set |
| UK | United Kingdom |
| WM | washing machine, as the plan labels it |
| XYZ | the point cloud as text, a point per line |
| YAML | YAML Ain't Markup Language: the catalog's files |
| Elevation | a wall drawn as seen from inside the room, with what stands and hangs on it |
| Landing | free worktop beside the sink, the hob or the fridge |
| Opening | a door, an arch, a window, a radiator, the water riser, a recess, a socket or a light switch: what stands in a wall |
| Block | several sockets, switches or both side by side, or one under another, in one frame |
| Recess | a niche in a wall, of its own width, height, bottom and depth: a window, a radiator or the riser in it stands at its back, a tall unit or an appliance may stand in it from the floor. Not the room shape *Niche*, a bay of the room |
| Custom shape | a room whose corners you put where you like: 3 to 24 of them, the walls between them at any angle |
| Furniture | what stands, hangs or lies in a bathroom, a living room or a bedroom (`furniture.yaml`); in a kitchen the tables, the chairs, the benches and the bar counters |
| Clear floor | the floor a thing of furniture wants free before it and beside it to be used |
| Plan cut | the height the plan is drawn at, 1200 mm: a recess across it is drawn cut through the wall, any other dashed |
| Run | the units along one wall, or an island |
| Module, unit | one cabinet, appliance or shelf of a run, standing where it starts along its wall |
| Floor unit | a base unit, a tall unit or a freestanding appliance: it stands on the floor |
| Wall unit | a wall cabinet, an open shelf, a utensil rail or a hood: it hangs on the wall above the worktop |
| Utensil rail | a tube on the wall over the worktop, with hooks for ladles, towels and the like |
| Small appliance | what stands on a worktop, a table or a shelf and is picked up by hand: an air fryer, a bread maker, a kettle |
| Corner unit | a unit that fills a corner of the room: a blind one stands at one wall, an L-shaped or a diagonal one against both |
| Placed freely | a floor unit taken off the walls by hand: it stands where it is put, lined up with nothing |
| Bar counter | a raised top to sit at on bar stools: on legs, held by brackets at a wall or resting on units, over whatever is lower than it |
| Knee room | the free floor under a counter before a stool, from the counter's edge in, where the knees of someone sitting go |
| Work triangle | the sink, the hob and the fridge, and the walk between them |

## Running

The planner is a small HTTP server on your own computer, and its page loads nothing from the internet:
three.js, the fonts and the textures ship with it.

```sh
go build -o bin/magicrooms ./cmd/magicrooms
./bin/magicrooms                   # serves http://127.0.0.1:8095 and opens it in the browser
```

Double-clicking the program works too: it runs in a terminal window, and closing that window stops it.
Started again while it runs, it opens the running planner instead. However it is started, it uses the
`catalog/` folder beside its binary or one folder up from it, and saves plans to `output/` in that same
folder; `-catalog` and `-out` name other folders, and `-open=false` keeps the browser closed.

The CLI also writes plans without the browser:

```sh
./bin/magicrooms new -shape l_shape -layout u -name flat12 -formats json,glb,svg,ply   # an arranged plan and its files
./bin/magicrooms save -plan output/flat12/flat12.kitchen.json -formats glb,xyz -spacing 5
./bin/magicrooms catalog                                                              # check the catalog and list it
./bin/magicrooms version                                                              # the release it is
```

## Using it

**What you plan.** The switcher at the top: *Kitchen*, *Bathroom*, *Living room*, *Bedroom*. Each has a plan
of its own, kept while you work on another; `⌘Z` goes back over the switch too. A plan file opens as the
room it is of, whichever is shown. The list is `catalog/spaces.yaml`. A kitchen is laid out in units along
its walls (see *Kitchen*), the other rooms in furniture that stands freely (see *Furniture*). The room, the
openings, the finishes, the views and the saved files are the same for all.

**Room** (the first tab on the left). Choose a shape: Rectangle, L-shaped, Niche, Cut corner, or Custom.
Set the sizes of any of the first four and the ceiling height in whole millimetres; a cut-out that does not
fit the room is refused. The walls are lettered A, B, C… counter-clockwise from the bottom-left corner of
the plan, or from the first corner of a custom room. The plan prints the letters beside the walls.

**A room of any shape.** *Custom* starts from the room as it is, with everything in it, and shows the plan
with a square at each corner and a *+* in the middle of each wall that has room for one more (zoom in to see
it on a short wall). A room of a ready shape becomes custom as soon as one of
its walls or corners is changed. With the *Room* tab open:
- *Drag a corner* anywhere: it stays where you let go of it, to the millimetre, and lines up with nothing.
  `Shift` keeps it on the line of one of its walls, the nearer one when you press the key, until you let go of
  the key. The lengths of its walls and the angles that change are shown as you drag.
- *Drag a wall*: it moves parallel to itself, and the walls beside it grow or shrink. A wall that goes on
  straight past its end gets a short wall square to it there.
- *Add corners* turns on putting corners by the pointer: near a wall the plan shows where the next one goes
  and how long the two parts of the wall are. Click to put it there, or press and pull it straight to its
  place. It stays on for the next corner until you press `Esc` or the button again, leave the plan or the
  *Room* tab, or the room has all the corners it may have. *+* adds one corner the same way.
- *Click a wall* to type its *Length*, how far to *Move into the room* the whole wall (less than 0 moves it
  out), and *New corners* on it: their distances from the end of the wall that the plan measures from, marked
  0 on the plan. One distance puts one corner there. Several, with commas or spaces between them, put all of
  them at once and select the piece between the first two.
- *Click a corner* for its *Angle*, the lengths of its two walls and *Across*: the distance between the
  corners on either side of it. Measure the walls and that diagonal, and a corner that is not square comes
  out as it is. *X* and *Y* are its place from the zero of the plan, where the two arrows start; only this
  corner moves. The lengths of a corner that is still on a straight wall are its distances from the two ends.
  *Delete* makes one wall of its two.
- *Grid* draws a grid over the plan, and corners and walls go by its lines from then on. *Grid step* is how
  far apart they are: 100 mm at first, from 10 mm to 1 m. A corner goes to the crossings, a level or upright
  wall to the lines. A wall at an angle moves by whole steps from where it is, and a corner goes along it by
  whole steps from its end. *Add corners* and *+* put a new corner at the nearest line of the grid that is free,
  and on a wall that no line crosses they put none. `Alt` lets go of the grid, and what you type is taken as
  typed. The browser remembers the grid; the plan file does not hold it. Turning it on moves nothing that is
  there already.
- `←` `↑` `→` `↓` move the selected corner, or the selected wall across itself, by 50 mm, or to the next line of
  the grid while that is on; with `Alt` by 10 mm.
- The lengths of all the walls are in the *Room* tab as well.

A chimney breast 800 mm wide and 300 mm deep, 1200 mm from the left end of its wall: click the wall, type
`1200, 2000` under *New corners*, press `Enter`, type `300` in *Move into the room*, press `Enter`. An alcove
is the same with `-300`.

A corner on a straight wall only divides it. Put there, moved along the wall or deleted, it leaves everything
at the wall where it is.

A corner does not go into a door, a window or another opening. A distance typed there is refused with the
place of the opening, and so is a corner moved there; a new one put by the pointer goes beside it. Units and
things on the wall that you put there yourself are kept whole in the same way. What the planner arranged gives
way: it is laid out anew when a corner goes through something at a wall, or the room gets another shape.

A custom room has 3 to 24 corners, walls of 50 mm or more, corners of 15° or more, and is 15 m across at
most; no wall runs into another (`free` of the shape `custom` in `rooms.yaml`, but for the last). What would
break this is shown in red with the reason and is refused. So is a wall too short for the doors, windows and
other openings in it, side by side. A curved wall is drawn as several short ones. Columns in the middle of a
room are not planned.

What is at a wall goes with it, turned as the wall turns: its openings, a kitchen's units as one row, and
the furniture standing or hanging there. It keeps its distance from the end of the wall it was nearer to;
things that stand side by side, such as a bed and its bedside tables, go together, and on a shorter wall
they move up to one another before anything overlaps. Furniture in the open goes along with the nearest
thing at a wall. The same holds for another size of a ready shape. What no longer fits is listed under
Issues.

**Measured from a corner.** Every size along a wall is measured from one of its corners, as seen from the
room: its left one, or with *Measured from: Right* (above the plan and the elevations) its right one, for
the whole plan. The fields of where a unit or an opening stands (*From the left*, *From the right*) are
from that corner to its nearer side, and so are the issues that name a place on a wall. Each elevation has
a row under its widths of how far each edge along the wall is from that corner, 0 in the corner; *Corner
sizes* above the plan shows the same rows outside its walls. A unit selected on the plan has its
distances to its wall's ends drawn outside the wall, as the wall's own length is. A unit that runs past
the end of its wall is less than nothing from that end, in each of these and in the fields. The plan
file keeps the corner as `measure_from`: `"right"`, else left out for the left. A plan saved before
there was a choice opens measured from the left: its units stand where they did, and *Right* gives the
numbers it showed then.

Doors, arches, windows, radiators and the water riser stand in a wall, at a distance from its corner,
each in its own sizes. *Opens* is how a door opens, drawn as the plan draws it: into the room or out of it,
with its hinges on one side or the other. An arch has a *rise*: how high its curve goes over its
straight sides, 0 for a flat top; it is a hole in the wall, with no leaf and no boards round it. A window's
*From the floor* is how high its sill is, beside *From the left* under *At the wall*. A new window comes with a radiator under it, in its middle and no wider
than it, where there is room for one: at the wall, or at the back of a recess under the window that holds
it whole.

A *Recess* is a niche in a wall: its *Width*, its *Height*, *From the floor* (its bottom) and its *Depth*
into the wall, up to 1200 mm, are yours to set. A window, a radiator or the riser that stands within its
stretch and its heights stands at its back, as deep in the wall as it is: a window in a niche, a radiator
under it in the niche, a pipe in a chase. One that stands half in it is an error. Moved, a recess takes
what stands at its back with it. A recess from the floor takes what stands on the floor and fits in it: a
fridge, a tall pantry or an oven column goes into it as deep as the recess is free behind it (before a
radiator or a pipe at its back, and before a radiator beside it closer than the room a radiator keeps at
its sides, `rules.door_clearance` in `kitchen.yaml`, 100 mm), its front no deeper than the wall. Base
units and wall cabinets stay at the wall, and the worktop runs straight past it. As you drag such a unit
into a recess it is shown sunk there, and what stands before it has the room it leaves; one stepping
aside for another may step into a recess as it would stand there, and one clicked in goes into a recess
where its wall has no other room for it. Turned or placed freely, it comes out of the recess to the
wall's line. A window, a radiator or the riser added, or moved to another wall, goes at the wall where
there is room for it, else at the back of a recess that holds it whole, where what stands sunk in the
recess, standing less deep before it, still stands clear; so does a new window's radiator. A recess
added, or moved to another wall, goes where what it carries has room too, clear of the openings there; it
may go round a window, a radiator or the riser it holds whole, never round part of one, and never into
another recess behind an inside corner. An empty recess is a place for a cupboard; one under a window,
from the floor to its sill, is the old cold cupboard of many flats. The plan draws a recess cut through
the wall when it crosses the plan's height (1200 mm, `plan_cut` in `rooms.yaml`), else dashed; 3D shows
it as a niche; the elevations its mouth, with what stands in it, and its heights.

A door keeps its opening and its swing clear, and the units along the walls keep 100 mm from its sides and
from a radiator (`rules.door_clearance` in `kitchen.yaml`; `aside` of an opening in `rooms.yaml` sets one
of its own). An arch is a hole in the wall: units and furniture stand up to its sides and before it, a bar
counter across it too. Nothing hangs on the hole itself. Where they leave less than 600 mm of its width to
walk through, or less than all of a narrower arch, the plan warns and says how much is left
(`rules.arch_way`). *Layout* and *Arrange* still keep the way through an arch clear, and a click
in the list or *Duplicate* puts a thing there only when there is no room for it elsewhere. A window keeps
its glass clear from the sill up: a tall unit or a wall cabinet stands beside it, up to its edge, not in front of it. A base
run of its own wall stands under it; where its worktop rises over the sill, the plan warns
(`rules.window_sill_over_worktop` in `catalog/kitchen.yaml` warns of one nearer the sill than that). A
radiator keeps its own room: a unit can stand before it when it is set off the wall far enough, and the
plan says how far. A recess keeps its mouth clear of what would hang there; what stands on the floor may
stand in it. One stretch of a wall takes one opening through it; a radiator
may hang under a window, but not in a door's swing, round the corner either, nor on an arch. A door
that opens into the room needs room for its leaf to swing: by a corner cut off, a wall past it may lean
over the door. A new door goes where its leaf clears the walls, unless that would put it before a unit or
furniture. The sink goes near the riser.

A *Socket* and a *Light switch* are plates on the wall, 80 mm square each. They are in the *Room* tab with the
other openings, and at the end of the *Kitchen* tab's list, under *Sockets and switches*. Drag one from
there onto a wall, in 3D or on the plan: in 3D it hangs at the height you drop it at, on the plan at the
height it comes at. Clicked, a socket goes over the worktop, in the middle of the longest stretch clear of
the sink and the hob, and a switch goes beside a door on its handle side, 150 mm from it
(`rules.switch_to_door` in `kitchen.yaml`), or beside an arch where there is no such door. Dragged later, a
plate goes over to any wall you see, and up and down it in 3D. `⇧` `↑` `↓` change its height too. A new
socket hangs 1060 mm off the floor to its bottom (1100 mm to its middle, over the worktop), a switch 860 mm
(900 mm to its middle).

Several in one frame are a *block*: sockets, switches, or both. The *Kitchen* tab has ready ones beside the
single ones: 2, 3 and 4 sockets, 2 switches, a switch and a socket, 2 or 3 sockets with a switch
(`blocks.sets` in `rooms.yaml`). One that starts with a switch goes by the door, one that starts with a
socket over the worktop. Any other is put together under *In the frame*, in the inspector and in the *Room*
tab: a click on a socket makes it a switch and back, *+* adds one more like the last, up to 5, *−* takes the
last out, and the two buttons under them put them in a row or in a column. They are in order from the left
as seen from the room, in a column from the top. The frame takes the size such frames are made in: 80 mm for
one and 71 mm for each more, so 80, 151, 222, 293 and 364 mm. Its left end and its bottom stay where they
are as it grows; where another opening or the wall's end is in the way, it moves as far as it has to,
along the wall first, else over or under that opening. The
*Width* and the *Height* are yours to change after, for frames of another make: what is in one of another
size is spaced evenly. A plan of an earlier version opens with as many in a row as it showed: a socket
160 × 80 mm is a double one, one 160 × 120 mm a single one. With a catalog of an
earlier version, that has no `blocks`, the size goes on saying how many there are.

The other fields of a socket, a switch or a block are those of any opening: *From the left* and *From the floor* are to the plate's edge and its
bottom. A plate keeps nothing clear: units stand before it, and it can go behind them. It does not share
its stretch of the wall at its heights with another opening, but for a recess it stands in whole, at the
recess's back. The plan warns of a switch (or a block with one in it) with a unit, a bar counter or a corner bench before it, and of a
socket with one before it, as out of reach, except where a plug goes behind a unit: under a base unit's
worktop (for that unit or an appliance beside it), behind a hood (in its cover) and behind a fridge standing
free. A table, a chair or a stool is moved away and does not count. A thing is before a plate when it stands
in front of it nearer the wall than a unit's back may stand off a wall (`sizes.wall_gap`), or in the recess
the plate is in; a unit of the wall round a corner too, by its side. Of an open shelf only its board counts,
of a chimney hood its canopy and chimney, of a bar counter its top and legs: a switch under a counter's top
is at hand. The plan also warns of a switch behind a door's leaf: beside its hinges, nearer them than the
leaf is wide, on the door's wall or on the wall it opens up against, when the door opens into the room. A
plate that no one thing before it covers whole (two units side by side that cover it between them do not
hide it), in the open over a sink's or a hob's
worktop, is warned of when it is nearer the cut-out along the wall than 300 mm from a sink and 200 mm from
a hob (`rules.socket_to_sink` and `rules.socket_to_hob` in `kitchen.yaml`). The plates
are moved to suit the kitchen, not it to suit them: the arrangement does not go by this advice, and adding,
moving or deleting a plate does not lay an arranged kitchen out anew. The plan
draws a socket as a cup on the wall and a switch as a ring with its lever, over the units, and a block as
one of each it has, with their number where there are several; plates one over
another step into the room, the lowest at the wall, so that each shows; the elevations
draw the plates with their sockets and keys, and size each by its middle, along the wall and up; the
specification lists them by their middles, with what is in each frame in its order, for the electrician.

A size that cannot be taken stays in its field with the reason under it, until you change it or press
`Esc`.

**Kitchen** (the second tab, for a kitchen).
- *Layout*: Straight, L, U, Galley or Island. The planner tries every way to share the
  sink, the hob and the tall units (fridge, oven column) between the walls, hangs wall cabinets over
  the base units and the hood over the hob. It keeps one without an error where there is one, the best
  by its warnings (how many, how far off) and the length of its work triangle weighed together. Where
  each has an error it keeps one with the most of the appliances.
  Which units it places, and as which models, is `kitchen.yaml`, `arrange.units` and `arrange.table`.
  When the room cannot take the layout, it says so and uses the next best one. *Empty* takes every
  unit away, at the walls and standing free, to start from nothing; tables, chairs and benches stay.
- *Add to the room*: base units, tall units, appliances and wall units, each at the width it
  comes in; the appliances by the kitchen's work zones (cooking, washing, cooling, heating), every hood
  and microwave among them; under *Furniture* tables, a corner bench, with a small table or
  without, and a chair; under *Bar counters* one of each shape and a bar stool; under *Small appliances* what stands on a worktop
  (see *Small appliances*); under *Sockets and switches* the plates in the walls, single ones and blocks. Drag one into the room
  in 3D or on the plan, or click it: a hood goes over a
  hob (the one selected first), a wall unit over the unit selected, each where some wall over it is
  free and nothing has to move; else it goes beside the unit selected, else into the first free stretch
  of the walls. A floor unit dropped on open floor, far from the walls' units, stands free
  there (see *Units standing free and islands*). An L-shaped or a diagonal corner unit, clicked, goes
  into a free square corner of the room (see *Corner units*). A table goes where it is dropped, or where there is
  room nearest the middle of the room; a bench, clicked, into a free corner. A bar counter dropped
  within 900 mm of a wall stands with its back to it, else where it is dropped; clicked, it goes where
  there is room nearest the middle of the room. A chair joins the table whose edge is nearest where it is
  dropped, a stool the counter; clicked, each goes to the table or the counter selected, where there is
  room at it.

**Furniture** (the second tab of a bathroom, a living room or a bedroom, named after the room).
- *Arrange* furnishes the room with what `furnish` in `spaces.yaml` names, one thing after another, each where
  it breaks the fewest rules: a bed with its bedside tables, a wardrobe, a chest with a mirror; a sofa with a
  TV stand across from it, a coffee table on a rug before it; a bath or a shower, a basin with a mirror, a
  toilet. What has no place left is left out, and the panel says so. A change of the room arranges it anew
  until you change something in it by hand. *Empty* takes everything out.
- *Add to the room*: the 45 things of `furniture.yaml` by kind, each in the rooms it belongs to, dining tables
  and chairs in a living room, small things for a table or a shelf (a lamp, a vase), sockets and switches.
  Drag one in, or click it: it goes where *Arrange* would put it (a bedside table by the bed, a coffee table
  before the sofa), else to a free stretch of a wall, else onto the open floor; what hangs goes over lower
  furniture where no wall is bare.
- *Standing.* A thing goes anywhere on the floor in 50 mm steps, 10 mm with `Alt`, and lines up with the
  walls and with the things beside it. One with a back (a sofa, a wardrobe, a bath) turns its back to a wall
  brought within 300 mm behind it, a slanting one too, and leaves the wall when pulled further. `R` turns it
  90°, `⇧` `R` 15°. *From the left* and *Off the wall* place it at its wall by numbers.
- *Hanging.* A mirror, a TV, a picture, a shelf, a wall cabinet, a towel rail, a water heater and a wall-hung
  basin or toilet stay on a wall: they go along it and onto another, in 3D up and down too, and `⇧` `↑` `↓` or
  *From the floor* set their height. Nothing hangs in front of a door, a window or an arch; a shelf fits above one.
- *Lying.* A rug goes under everything else. A click on what stands on it, once more, selects the rug.
- *Sizes.* Width, depth and height are any you type, within the limits of `furniture.yaml`; the sizes sold
  ready-made are beside them, one press each. *Shape* makes a bath or a mirror round or oval where it comes so;
  *Mirror* puts the arm of a corner sofa or the round front of a shower at its other side. *Kind* changes a
  thing for another of its kind in its place.
- *Together.* No two things stand in one place. A chair goes under a desk or a table, up to its back, and a
  thing goes under what hangs higher than it. A small thing on a table goes along with it.

**Sizes.** A unit's width, depth and height are any you type in, within limits (`kitchen.yaml`,
`sizes`): a fridge of 800 × 730 mm stands on the plan as one. The widths a unit comes in are beside
them, one press each. A base unit's height includes its worktop. Changing it leaves the unit in place
and turns on *Placed freely* for that unit alone. Move it under a counter, or line it up with an island
and turn off *Placed freely* to join it. Corners that need two walls keep the usual worktop height.
The planner warns if a built-in appliance needs more height. A built-in fridge's column takes any height
from 500 to 3000 mm (`heights` of `fridge_column` in `modules.yaml`); its models are the niche heights
built-in fridges come in, from 88 to 178 cm, and the fronts follow the model: a door
as high as the fridge, a freezer's door under it on the tall ones, a door or a panel over it up to the
column's top. A change of worktop height ends the
continuous landing area beside a sink or appliance.

A table, a bench or a bar counter given another size, shape or model stays about its middle, a counter with
its back where it was. Where something is in its way there, it grows to the side that has room, so one
standing off the middle of a gap can be made as wide as the gap. It moves over no farther than its growth.

As you type a size for a unit or furniture, the view shows its proposed outline. If it cannot fit,
the inspector says why and the obstacles, including walls, turn violet. Correct the size or press
`Esc` to cancel. Pressing `Enter` or leaving the field applies a size that fits and restores the
previous size otherwise. When other units leave too little room, the reason says how much there is.

**At the wall.** *From the left* (or *the right*: see *Measured from a corner*) is how far the unit's
nearer side is from its wall's corner; the units beside it make room for it there, on its other side if
they have to. *Off the wall* is the gap behind it, up to 300
mm: what a fridge needs when there is a radiator or a pipe behind it. An open shelf and a utensil rail have
*From the ceiling* too: from the ceiling down to the top of the board or the tube.

**Open shelves** hang one over another. A shelf comes 45% up the wall cabinets (`wall_cabinet.shelf_at` in
`catalog/kitchen.yaml`) and goes as low as they hang. It keeps 180 mm free over its board for what stands on
it (`wall_cabinet.shelf_room`): its *Height* is the board's and that room's. Dragged along its wall in 3D, a
shelf goes up and down with the pointer. Dropped where another shelf hangs, it goes 300 mm over or under that
one (`wall_cabinet.shelf_step`), or as close as there is room, and the other stays where it is. With a shelf
selected, a click on *Open shelf* in the list hangs the new one over it, or under it where there is no room
over it, and so does *Duplicate*. `⇧` `↑` `↓`
move a shelf up and down past what is in its way. On the plan a click on the shelf already selected takes
the one under it.

**A utensil rail** (*Utensil rail*, among the wall units) is a tube 16 mm across on two brackets, with hooks
70 mm long. It comes in 400 to 1200 mm, or any length you type, and hangs with its top 450 mm over the
worktop, its hooks no lower than 100 mm over it. It moves along its wall and up and down as a shelf does, and
hangs under wall cabinets and shelves. Its tube, its hooks and its heights are `rail` in `kitchen.yaml`.

**An appliance's model** is the unit's own: select the unit, and the second list under *Kind and model*
has the models it takes (an induction or a gas hob, 60 or 80 cm; a 60 or 70 cm fridge or a side by
side; a single or a double sink…). A wider model widens the unit, the neighbours stepping aside. A
table's model is chosen the same way, and comes with its own chairs.

A change of a kitchen's room lays the kitchen out anew until you change a unit or the furniture by hand. After
that, your kitchen stays until you press *Arrange*, choose a layout or another ready shape of the room; *Custom*
keeps it. The
last 100 changes can be undone, *New* too.

**Placing a unit.** A unit dragged moves along its wall in cells of 50 mm from the wall's start; near a
neighbour's edge, a wall's end or a door's or window's edge it lines up with it. Hold `Alt` for 10 mm
steps without lining up. Units in its way step aside along the wall while there is room; dropped onto a
neighbour in a packed row, the two swap. Where it does not fit, its outline turns red and the drop is
refused. A hob that goes along its wall, moved or stepping aside for a unit put on that wall, a corner unit
put in its corner or a unit turned beside it, takes the hood over it along with it where the hood has room
there and stays on its wall, as far as it could be moved itself; elsewhere the hood stays, and the hood
of another hob moved along with it still goes where it has room. It never goes in front of a door, over
another run's corner unit or onto furniture, and a wall unit never in front of a window or into a tall unit: a unit, an island or furniture cannot be dragged,
turned or given a size to where the planning rules would call it an error. (Moving a door or a window
can still leave units in its way; the issues then say so.) While you drag, the floor shows its grid and
the free stretches either side of the unit are measured.

In 3D a unit slides along its own wall, and goes over to another wall when the pointer is over that
wall's row of units. On the plan, *Floor units* or *Wall units* above the drawing chooses which the
pointer takes; the other kind is drawn back.

**Rotate** (or `R`) turns what is selected a quarter round its middle: a unit or an island round its
cabinets, the worktop's overhang left out. A unit leaving a wall keeps its middle where it was along the
wall and its side as far from the wall as its back was. A unit that turns its back to a wall, the one it
left or the next one at a corner, goes to it the other way round where there is room: its back as far
from the wall as its side was, when that is no more than *Off the wall* allows. A unit whose back comes
that close to a wall, either way, stands at that wall from then on; elsewhere it stands free, facing the
way you turned it. So four turns bring a unit back where it began, unless one had to move it in from a
wall or aside from what stood in its way, or took it to a wall its side was farther from than *Off the
wall* allows.
What hangs on a wall faces the room, and a corner unit of two walls does not turn. A unit placed freely
turns round its middle where it stands, and stays placed freely.

**Units standing free and islands.** A floor unit dropped on open floor (at least 900 mm from every
wall's units, from where it would stand at a wall itself and from every island) stands free there: a
base unit with its front to the nearest wall, where the worktops are, anything else with its front to
the side with the most room. One that stood free already keeps the way it faces. It moves over the
floor as furniture does. A unit put beside it makes the two an island, with a seating overhang behind
base units. The island's units move along it as a wall's do. Select any of them: the ✥ handle over
the island's middle (in 3D and on the plan) moves the whole island in cells of 50 mm, red where it
would leave the room or stand on something; *Rotate* turns all of it; *Delete the island* takes it
away with its units. *Start from a layout*, *Island* arranges one by itself in a room large enough.

**Placed freely.** Tick *Placed freely* under a floor unit's place in the inspector, and it stands
where it is, taken off its wall or out of its island: by a radiator, a window or a pipe, at any
distance from the wall. It no longer lines up with anything: dragged or moved with the arrow keys, it
goes where you put it, in cells of 50 mm (10 mm with `Alt`), up to what is in its way (see *Up against
what is in the way*), keeps the way it faces, joins no wall or
island, and no unit dropped beside it joins it. Its worktop is no deeper than the unit, with no seating
overhang. It still keeps out of the walls, the other units, the furniture and a door's swing, and
*Rotate* turns it where it stands. Standing with its back along a wall, no farther off it than *Off the
wall* allows, it still belongs to that wall in the drawings and the checks: the wall's elevation draws it
with its sizes, the plan measures it to the wall's ends, a backsplash runs behind it, the specification
lists it at that wall, a base unit may stand under a window there as the wall's units may, the window's sill
and a hob under a window are warned of as for them,
a hob there wants a hood, and a hood or a wall cabinet added while it is selected hangs on the wall over
it. A copy of it (*Duplicate*) is placed freely beside it where there is room
there, else it goes where any other copy would. Untick the box
to line it up again: at the wall its back is along, when it is no farther off it than *Off the wall*
allows; else at the nearest wall or island it is within reach of, as a drag there would put it; else it
stands free where it is, as a unit dropped on open floor. Wall units, which hang on a wall, and corner
units of two walls cannot be placed freely.

**Corner units.** A kitchen's corner is filled in one of three ways, and the tray has all three:

| Unit | Shape | Stands |
|---|---|---|
| *Blind corner unit* (base), *Blind corner cabinet* (wall) | a box with a door on one side; the rest of it is hidden behind the run round the corner | at one wall; the next wall's run starts in front of its blind end |
| *L-shaped corner unit* (base), *L-shaped corner cabinet* (wall) | two arms, one along each wall, doors in the inner corner | in a corner, against both walls |
| *Diagonal corner unit* (base), *Diagonal corner cabinet* (wall) | a pentagon, one door across the corner at 45° | in a corner, against both walls |

A blind one is as wide as it is along its own wall: a base unit 900 to 1200 mm, a wall cabinet 600 or 700
mm. The width of an L-shaped or a diagonal unit is how far each arm runs along its wall from the corner:
900 or 1000 mm for a base unit, 600 or 650 mm for a wall cabinet, or any width you type; each arm is
at least 200 mm (`sizes.corner_front` in `kitchen.yaml`) longer than the unit is deep, the room its
doors take. Such a unit stands only in a square inner corner of the room, where two walls meet at 90°,
and it is never pushed aside: the units on both walls make room for its arms, and a unit dragged into
an arm stops beside it. Dragged, it goes to the corner nearest the pointer; where that corner has no
room (a door, an opening, what cannot step aside), its outline turns red and the drop is refused.
`⇧` `←` `→` and the width grip widen it from its free end, its corner staying put. It does not turn,
step with `←` `→`, stand off the wall or stand free. *Corner*, in the inspector, swaps a corner unit for
another shape in the same place: blind, L-shaped or diagonal, keeping the sizes you gave it where the new shape
may have them. A corner of another
angle, such as a bay's or a chamfer's, takes a blind unit only: L-shaped and diagonal units for such
corners are not made yet.
The plan draws the unit's shape, the elevations of both walls show the arm along each, and the
specification names both walls.

**Up against what is in the way.** A table, a bench, a bar counter, a chair, an island or a unit placed
freely, dragged or moved with the arrow keys, goes as far as it stands clear and stops up against what is
in its way: a wall, a unit, other furniture, a door's way. It stands there flush, and the view says what
stopped it and marks it; moved on into it, it is refused for that. Dragged, it follows the pointer: within
10 pixels of a place where it would stand flush (`edit.magnet` in `kitchen.yaml`) it goes there; dragged
into something, it goes as near the pointer as it stands clear, into a gap just as wide as it or a corner
just as big too, flush with both sides (a counter's end panels round a unit as well); a bar counter with no
legs of its own goes no further than it is held up, within its brackets' reach of a wall or on a unit. A
unit placed freely moves in whole cells from where it stands, so that one up against a wall off the grid
slides along it. With `Alt` there is no pull, only the 10 mm steps: dragged into something, it stops on
their way, flush with it. A bar counter's top may reach over the units: it stops at a unit's edge first,
and moved on, it goes over it, up to its legs.

**Tables and their chairs.** A table is rectangular, oval or round (*Shape*), in any size you type. It
moves over the floor in cells of 50 mm and turns by 90°, its chairs with it. Each chair also moves on its
own: dragged beside the table (within a chair's depth of its edge) it turns to the nearest point of the
edge, elsewhere it keeps the way it faced, and `R` turns it. Nothing goes outside the room, onto the
units or onto other furniture, and a chair may stand under its own table only as far as its middle. *Add
a chair* puts one more where there is room at the table. When a table changes its shape or size, a chair
with no room left beside it goes to the next free place.

**The corner bench** stands in a corner of the room, two seats along the two walls, each side any length.
*Add its table* puts a small table into its corner, its edge a little over the seats. The two move on
their own.

**Bar counters.** A bar counter is a top to sit at on bar stools. It stands on its legs, is held by
brackets where its edge runs along a wall, or rests on units whose worktop is under its top. It comes in four
shapes, and *Shape* in the inspector swaps one for another where it stands:

| Shape | Its top |
|---|---|
| *Straight* | a rectangle |
| *Rounded end* | its right end a half circle |
| *L-shaped* | a second arm, *Other arm* long, coming forward at its right end |
| *Half-moon* | a half ring, its straight side at its back, as wide as it is across |

Its *Length* (a half-moon's *Width*) is 600 to 4000 mm, its *Depth* 250 to 1000 mm and no more than its
length (half its width for a half-moon), its *Height* 700 to 1200 mm to the top: a bar is about 1050 mm
high, a counter-height one 900 mm, and the models come at those. Its top goes over whatever is lower
than its underside: a radiator, base units, a window's sill. It may stand before a window as a worktop
may, and the plan warns where it rises over the sill; its legs never stand before one. Nothing of it
goes into a unit, a door's way, the water riser, the tap of a sink or the top of a hob.

*Legs* are a kind and a number, 0 to 6:

| Leg | |
|---|---|
| *Pipe* | 50 mm across, to the floor |
| *Ceiling pipe* | 50 mm across, from the floor up through the top to the ceiling |
| *Post* | 60 mm square |
| *End panel* | 40 mm thick, as deep as the counter, square to its end and flush with it; on a half-moon a few millimetres short of its curved edges, so that it stays under the top |

They stand under the middle of the top, evenly: with two or more the outer ones 100 mm in from its ends
(an end panel 20 mm), one alone at its right end (an L-shaped counter's: the end of its other arm). A
number of legs that would stand in one another is greyed out. Where the edge of the top runs along a wall,
no farther than 50 mm from it, brackets hold it, at most 450 mm apart; a bracket that would stand in
something, such as a radiator under the top, or before a recess with no wall to fix it to, is left out. A
counter with no legs has to be held by a wall or rest on units: one that nothing would hold turns red as
you drag it, and is refused there, saying why; so is a change of its legs or sizes that would leave it so,
and a unit moved, turned or resized from under it that something else would not hold it up after.
The plan draws its legs and brackets, and says where it wants another leg (see *Planning rules*). The
elevation of a wall it stands at draws it, its legs and brackets, how high its top is and where along the
wall it runs; its stools stand free and are left out.

**Bar stools.** A stool is a round seat 400 mm across, 280 mm under the counter's top. A model comes
with its stools, along its front, 600 mm apart and a quarter of each under the top; a half-moon's
round its curve. They move and turn with the counter, each also on its own as a chair does; *Add a
stool* (or `D`) puts one more where there is room, along the front first, then the back. A stool goes
under the top no farther than its middle, and never into a leg. A counter made deeper, or an L-shaped one
given a longer other arm, keeps its back where it was and comes forward. When the counter changes its
shape, sizes or legs, each stool stays at the stretch of the counter it was at, as far from its edge,
and one with no room left goes to the next free place. *Delete* takes the counter away with its stools.

**Small appliances.** Air fryers with one basket and two, a bread maker, a multicooker, a microwave, a mini
oven, a kettle, a toaster, a coffee machine, a stand mixer and a blender, each in its maker's size
(`small` in `appliances.yaml`), and in any size you type from 80 mm (`sizes.small` in `kitchen.yaml`). One
stands on a worktop, a table, a bar counter, an open shelf, a tall unit or a freestanding appliance. The top
of a wall cabinet is out of reach and takes none.
- Drag one from the list onto what it is to stand on, in 3D or on the plan. A click puts it on what is
  selected where there is room, else on a worktop, first on one with the air it wants.
- It turns to face as what it stands on does, goes by the cells of the grid (`Alt`: 10 mm) and stays whole on
  the top. Over nothing, in a sink, on a hob, in a boiler's pipes or in another appliance its outline turns red
  and the drop is refused.
- *Stands on* in the inspector chooses between tops one over another: the worktop or the shelf over it.
- It goes with what it stands on: a unit moved or turned, a table, a shelf hung higher. When that is deleted
  it stands on the next top there, a worktop under a shelf; with none it stays in the plan, with a warning
  that it stands on nothing, until you put it elsewhere.
- Units and furniture never give way to it. The plan warns of one left standing wrong, too high for what is
  over it, or with less air round it than its maker wants (`air` in `appliances.yaml`).
- *Arrange* and the layouts lay the furniture out anew and take the small appliances away; Undo brings them
  back. The plan, the elevations, the specification, the model and the point cloud all have them.

**The gas boiler** hangs on a wall. Nothing stands in its pipes and its flue; it warns when a hob is
closer than 100 mm sideways and when less than 700 mm is free in front of it. These are planning
distances: the boiler's manual and the local gas rules decide.

**Doors, arches, windows, radiators and the riser** slide along their wall, in 3D and on the plan (a socket
or a switch goes over to another wall too), in
cells of 50 mm (10 mm with `Alt`), lining up with the wall's ends and the other openings' edges, with the
distance to the wall's ends beside them. Their fields are the same in the *Room* tab and in the
inspector.

**The inspector** (on the right, for what is selected) has what can be done with it, its sizes, its place,
its model and its finishes. Rules the selection breaks are listed under them.

**Finishes.** Double-click a surface in 3D, click a wall or the floor, use a unit's finish in the
inspector, or the *Finishes* tab. A board of samples opens: textures for that surface, colours, and any
other colour typed in. The *Finish* of what is selected changes *This one* or *All*, as the switch beside it
says; a double click in 3D does the same. *This one* gives that unit, table, bench or bar counter a finish
of its own, the others staying as they are; its button says whether the one it shows is its own or the
room's, and *Use the room's finishes* takes its own ones away. *All* and the *Finishes* tab give
every one the same finish, their own ones of that surface going. A bar counter on end panels has their
finish apart from its top's (*Bar end panels*); a plan saved before has them in its worktop's. The
specification lists the finishes of their own. With a texture chosen a colour does one of two things, as the switch over them
says: *Recolour the texture* keeps its grain, joints and pattern in the new colour, *Plain colour* takes
the texture away. Hovering over a sample tries it on the 3D view; clicking it applies it. The files saved
have the recoloured texture too.

**Views.**
- **3D**: *Model* (solid shapes) or *Points* (the cloud at 5, 10 or 20 mm). Colours show the
  *Finishes* or the point *Classes*. Points are only to look at: nothing is moved or put down in them.
- *Lock* keeps everything where it is in 3D: a drag anywhere turns the room, the keys move and delete
  nothing, nothing new can be dropped there, a click still selects. Undo, redo and the inspector work as
  before. It stays on until you press it again.
- *Cel shading* draws flat bands of light and ink outlines.
- *Cutaway* hides the walls between you and the room, from any height, with their doors and windows,
  and nothing else: the units standing against them stay, closed from behind.
- **Plan**: DW marks the dishwasher and WM the washing machine; wall units are dashed; a chair's back
  is its bold edge.
- **Elevations** shows each wall from the room, with the unit widths and the heights, a recess's
  mouth and a bar counter at the wall.

| Mouse, in 3D and on the plan | |
|---|---|
| drag a unit | move it along the walls (see *Placing a unit*) |
| drag something from *Add to the room* | put a new one in the room |
| click a unit, a table, a bench, a chair, a bar counter, a stool or anything in a wall | select it |
| click a face on an elevation | select what it is of |
| drag the ● at a selected unit's edge (plan) | its width, snapping to the widths it comes in; any in 10 mm steps with `Alt` |
| drag the ✥ over an island | move the whole island, in 50 mm cells |
| drag a table, a bench or a bar counter | move it over the floor, a table with its chairs and a counter with its stools, in 50 mm cells, up to what is in its way |
| drag the furniture of a bathroom, a living room or a bedroom | move it over the floor, or over the walls where it hangs |
| drag a wall, a corner or a *+* (plan, *Room* tab) | change the shape of the room |
| drag a chair or a stool | move it on its own, in 50 mm cells, up to what is in its way |
| drag a door, an arch, a window, a radiator or the riser | slide it along its wall |
| drag a socket or a switch | move it along its wall or onto another; in 3D up and down too |
| drag an open shelf, a utensil rail or furniture that hangs (3D) | move it along the wall, and up and down |
| drag a small appliance | move it over the worktops, the tables and the shelves |
| click the wall unit or the furniture selected again (plan) | select what is under it |
| click a wall (3D, *Room* tab) | select it, for its length and its corners |
| drag the room (3D), right-drag, scroll | turn, pan, zoom |
| drag the paper, scroll (plan) | pan, zoom |
| double-click a surface (3D) | its finishes |
| click an amber or red dot (plan) | the rule it breaks |

| Keys | |
|---|---|
| `←` `→` | move the selected unit or opening 50 mm along its wall, 10 mm with `Alt` |
| arrows | move furniture or a unit standing free over the floor, a small appliance over what it stands on, a wall or a corner of the room (plan) |
| `⇧` + `←` `→` | the selected unit's next width down or up |
| `⇧` + `↑` `↓` | hang the selected shelf, rail, furniture, socket or switch higher or lower; on the elevations `↑` `↓` alone |
| `R` | turn what is selected 90°: a unit, its whole island, a table with its chairs, a counter with its stools, a bench, a chair, a stool, a small appliance, a thing of furniture |
| `⇧` + `R` | turn the furniture of a bathroom, a living room or a bedroom 15° (`rules.turn` in `furniture.yaml`) |
| `D` | duplicate the unit, the furniture or the small appliance; one more chair at the table, one more stool at the counter |
| `⌫` | delete what is selected |
| `⌘Z`, `⇧⌘Z` | undo, redo (Ctrl on Windows and Linux) |
| `Esc` | cancel a drag, close a board, clear the selection |

The **issues** button in the top bar lists every rule the plan breaks. Click one to select what it is
about, or to see the work triangle on the plan.

## Saved files

**Export** writes into `output/<plan name>/`, for a room other than a kitchen `output/<plan name>.<its id>/`
(`output/home.bedroom/`), the plan as it is once every change asked for is made:
the project's documents, the model, the drawings and the plan file as they come checked, the point cloud
when asked for. The dialog closes when the files are saved; opened again, it lists them. The *Open* button reads a plan file
back. The plan you are working on is also kept in the browser's own storage, one for each kind of room, and is
there when you open the planner again; *New* starts another. If a newer planner cannot open the plan kept there, it says why
and offers it as a file.

| File | What |
|---|---|
| `<name>.kitchen.json`, `.bathroom.json`, `.living_room.json`, `.bedroom.json` | the plan as JSON: what it plans (`space`), room, layout, finishes, the runs (each unit's kind, width, `at`: where it starts along its wall from the wall's start, its right corner as seen from the room, metres, and `model`: its appliance's; `free: true` on an island's run of one unit placed freely), the tables with their models and `chairs`, the benches, the bar counters (`kind: "bar"`) with their models and `chairs`, their stools, the small appliances (`kind: "small"`) with their models, the furniture of the other rooms (`kind: "piece"`, `model`: its id in `furniture.yaml`, `x` and `y` its middle, metres, `angle` the way its back runs, degrees). An opening's `offset` is from the wall's start too, whatever `measure_from` says |
| `<name>.glb` | the 3D model, glTF 2.0, y up, metres. Its nodes are named `<part> (<class>)`, and each node's extras hold the class key and id. Textures are embedded and tile at their real size |
| `<name>_plan.pdf`, `<name>_elevations.pdf`, `<name>_specification.pdf` | the project's documents to print: the plan on an A3 sheet and each wall's elevation on one of its own, at the largest scale of the GOST 2.302 series that fits (all the walls at one), with the rows of sizes from the corner; the specification on A4: the room; each unit with what it holds (its appliance, and the one it holds besides, such as an oven under a hob), its wall (both, for a corner unit against two; for a unit placed freely, the wall it stands at; *Island* or *Placed freely* off the walls), its distance from the corner (less than nothing for one that runs past the wall's end), how far off the wall it stands and its sizes, an open shelf as high as its board; what stands in the walls; the sockets and switches by their middles, along the wall and above the floor; each table, bench and bar counter as it is now, its shape, sizes, legs and chairs or stools; each small appliance, its sizes and what it stands on; the finishes. Each sheet has a title block: the plan's name, the sheet, its scale, the corner the sizes are from, the day it was made. The sheets and scales are `documents` in `catalog/kitchen.yaml` |
| `<name>_plan.svg`, `<name>_wall_<A…>.svg` | the plan and the elevations, 1 unit = 1 mm |
| `<name>.ply` | the point cloud, binary: `x y z` (metres, z up), `nx ny nz`, the colour as RGB (`red green blue`), `class`. The header names the classes; CloudCompare shows `class` as a scalar field |
| `<name>.xyz` | the same points as text: `x y z r g b class` |

What is left out of a plan file is as it comes: a unit's `depth`, `height` and `gap` (how far its back is
off the wall), the `bottom` of an open shelf or a rail (how high its board or the ends of its hooks hang, metres), a small appliance's `width`, `depth`, `height` and `level` (how high the top it stands on is, metres; left out, the lowest there with room for it), a table's `shape`, `width` and `depth`, a bar counter's `width`, `depth`, `height`, `side` (an L-shaped one's other arm), `legs` (how many) and `leg` (their kind, an id of `bar.legs` in `kitchen.yaml`), a door's `hinge` (`"end"`: at the end of its
opening along the wall, else at its start), a thing of furniture's `width`, `depth`, `height`, `level` (how high what hangs is, metres), `side`, `shape` and `mirror` (`true`), and a door's `swing` (`"out"`: out of the room, else into it), a recess's
`depth` (how deep it goes into the wall, metres; a recess is the opening `kind: "niche"`). A socket's or a
switch's `height` is more than 0, its `gangs` lists what is in its frame (`["socket", "switch"]`: from the left as
seen from the room; its `kind` is one of them; left out, as many of its own kind as its width holds squares of its
height, 100 at most) and `upright` (`true`) has them one under another, from the top. A finish
is a `texture`, a `colour`, or both for a recoloured texture. A unit, a table, a bench or a bar counter
with finishes of its own has them as `finishes`, by surface (`fronts`, `wall_fronts`, `worktop`, `table`,
`panels`, and the furniture's `wood`, `upholstery`, `bedding`, `rug`), over the plan's.

A room of a ready shape has `room.shape` and its `sizes`; one of its own has the shape `"custom"` and
`room.outline`, its corners as `{"x": …, "y": …}` in metres, counter-clockwise, wall A from the first to the
second. This is the room of a slanted 5 by 4 m study (`openings` left out):

```json
"room": {"shape": "custom", "sizes": {}, "height": 2.7,
  "outline": [{"x": 0, "y": 0}, {"x": 5, "y": 0}, {"x": 4.2, "y": 4}, {"x": 0, "y": 4}]}
```

A table's `chairs` lists where each chair stands in the table's own frame, so that they move and turn
with it: `x` along the table's width and `y` across it from its middle, metres, and `facing`, the way
the chair faces in degrees from the table's width. A bar counter's `chairs` are its stools, the same way
in the frame of the box round its top. `null` (or no `chairs`) means the chairs its model
comes with; `[]` means none.

The point cloud samples every visible surface evenly at the spacing you choose. A textured surface's
points take the texture's colours. What a scanner inside the room would never see is left out: the
outer faces of the walls, and the backs and sides of the units standing against a wall or against
each other (the 3D views draw them, so that a cut-away wall shows the units closed). The same plan
always gives the same points.

**Plans saved by earlier versions** open in the planner and with `save -plan`, and are worked on as any
other. Everything stands where the file has it; only the chairs of a table, when none of them was ever
moved, stand where the planner puts them now. What a newer rule finds wrong in a plan, such as a wall
cabinet in the top of a high fridge or a cut-out that does not fit its room, is listed under Issues. A
thing that stands in another like this is still yours to change, turn and move; only what it would run
into anew is refused.

Files from before version 0.1.0 (units packed from a run's start, one choice of each appliance for the
whole kitchen, wall cabinets implied by the base units) are brought up to date when opened: the units
stand side by side as they did, each appliance unit takes the model the file chose (the first one it
comes with, when the catalog no longer has that model), the table its size. Their wall cabinets are not
made up: add them from the tray, or press *Arrange*. A microwave on the worktop is no longer a unit:
microwaves are built into a wall cabinet or above the oven in a tall column.

## Point classes

`catalog/classes.yaml` holds the classes; the ids are what the cloud files store.

| id | key | id | key | id | key |
|---|---|---|---|---|---|
| 0 | floor | 9 | tall_cabinet | 18 | dishwasher |
| 1 | wall | 10 | worktop | 19 | washer |
| 2 | ceiling | 11 | backsplash | 20 | table |
| 3 | door | 12 | sink | 21 | chair |
| 4 | window | 13 | hob | 22 | arch |
| 5 | radiator | 14 | oven | 23 | boiler |
| 6 | riser | 15 | microwave | 24 | bench |
| 7 | base_cabinet | 16 | hood | 25 | bar |
| 8 | wall_cabinet | 17 | fridge | 26 | stool |
|   |   |   |   | 27 | socket |
|   |   |   |   | 28 | switch |
|   |   |   |   | 29 | rail |
|   |   |   |   | 30 | small |

The furniture of the other rooms has classes of its own:

| id | key | id | key | id | key |
|---|---|---|---|---|---|
| 31 | bath | 38 | heater | 45 | sofa |
| 32 | shower | 39 | towel_rail | 46 | armchair |
| 33 | washbasin | 40 | mirror | 47 | tv |
| 34 | toilet | 41 | cabinet | 48 | lamp |
| 35 | bidet | 42 | wardrobe | 49 | rug |
| 36 | dryer | 43 | shelf | 50 | plant |
| 37 | basket | 44 | bed | 51 | picture |

Their washing machines, desks and desk chairs have the kitchen's: washer, table, chair.

In a block of both, each piece of the frame has the class of what is in it, a socket's or a switch's.

## The catalog

Everything a person may want to change is in `catalog/`, in YAML files. Each file explains its keys in
comments. A wrong value or an unknown key stops the planner with an error that names the file and the
key, and a test loads the shipped catalog.

Older catalogs that omit `sizes.base.height` inherit `sizes.free.height`, extended if needed to
include the catalog's standard worktop height.

| File | What |
|---|---|
| `kitchen.yaml` | standard dimensions: plinth, carcass, worktop, wall cabinets, tall units, handles, fillers, hood, chairs (and how far one pushed in stands under the table, half its depth at most), the tables' legs, the corner bench and the table that comes with it; a bar counter (`bar`): its top, the kinds of leg, the brackets at a wall and the stools; a utensil rail (`rail`); the sizes a thing can be given by hand (`sizes`, with `corner_front`: how much longer a corner unit's arm is than the unit is deep). How the planner arranges (preferred module width, island lengths, the units and the table it places); how things move by hand (`edit`: the grid, the fine grid with `Alt`, the magnet in pixels, how far from the walls' units a dropped unit stands free); and the planning rules with their sources |
| `modules.yaml` | the units: their row (base, tall, freestanding, wall), fronts, the corner shape of a corner unit (`corner`: blind, l or diagonal), the appliance each holds and the models of it it takes (the first it comes with), what else it holds (an oven under a hob), the widths it comes in, the wall unit the arrangement hangs above it |
| `appliances.yaml` | the models of each appliance kind with their sizes, and the kitchen work zone of each kind; the tables with their shape (one of each shape at least) and the chairs each comes with; the corner benches; the bar counters with their shape (one of each at least), sizes, stools and legs; the small appliances with their shape, sizes, material and the air each wants. Without bar counters or small appliances the planner offers none |
| `spaces.yaml` | the kinds of room in the switcher; for each but the kitchen the sizes and openings a new one has, its finishes, what it is not complete without (`wants`), and what *Arrange* puts in it, in which order and by what (`furnish`) |
| `furniture.yaml` | the furniture of those rooms: each thing's form, sizes and limits, whether it stands, hangs or lies, whether its back goes to a wall, the finishes it takes, the floor it wants free (`clear`), and the rooms that offer it; the headings of the list; `rules`: a socket's distance from a bath, how near a wall draws a thing to it, how far `⇧` `R` turns. Without this file the planner plans kitchens alone |
| `materials.yaml` | fixed materials (carcass, steel, glass…), the finished surfaces with their defaults, the plain colour palette |
| `textures.yaml`, `textures/` | the textures: what each is for, the real size one tile covers, source (a web address), author, licence |
| `rooms.yaml` | the room shapes with their sizes, defaults and ranges; what a custom shape may be (`free`: how many corners, the least wall and angle, how far across, the step of its grid; without `grid`, as in a catalog of version 0.1.8, 100 mm from 10 mm to 1 m); what stands in walls, how far off the wall, how deep a recess goes, and what it keeps clear; the sockets and switches, and the blocks of them (`blocks`: how far apart they are in a frame, how many one takes, the ready ones); `plan_cut`, the height the plan is drawn at. Without sockets and switches the planner offers none |
| `classes.yaml` | the point classes |

## Planning rules

The planner checks every plan against these rules, the same check whether it arranged the plan or you
edited it. Their numbers are in `kitchen.yaml`, `rules`.

- **Work triangle** (NKBA): each leg 1220–2740 mm, 7920 mm at most in all. With two sinks, hobs or
  fridges, the shortest triangle they make.
- **Work aisle** (NKBA): 1070 mm from the front of a run to the units across from it, 915 mm (a walkway)
  to a wall. For two cooks NKBA asks 1220 mm, which the planner does not check.
- **Landings** (NKBA):
  - beside the sink, 600 mm on one side and 450 mm on the other;
  - beside every hob, 380 mm on one side and 300 mm on the other;
  - beside every fridge, 380 mm;
  - 900 mm to prepare food next to the sink.

  NKBA asks the sink's landings of the primary sink: of two or more, the planner takes the one whose two
  sides and room to prepare food lack least worktop between them (of those, the one further left on the
  plan, then further down).
- **Dishwasher** within 900 mm of a sink (NKBA). **Every sink** within 3 m of the nearest water riser,
  for the drain's slope.
- **Hob** not under a window. Nothing in a door's swing.
- **Arches**: 600 mm of an arch's width left to walk through, or all of a narrower one, past what stands
  within 600 mm of its wall. Nothing hangs on the hole.
- **Units**: inside the room and under its ceiling, and so is what stands on a worktop: a sink's tap,
  305 mm high, and a hob's top, a gas hob's grates 41 mm over the worktop. No unit runs into another or
  into these; a new wall cabinet takes a place clear of them.
- **Corner units**: an L-shaped or a diagonal one only in a square inner corner of the room, at the end
  of a wall, each arm at least 200 mm longer than the unit is deep, its slant inside the room too; a blind
  one keeps room for its door beside what stands or hangs round the corner at its height. A window lets a
  corner base unit stand before it by either arm, as it lets the base units of its own wall.
- **Window sill**: a worktop under a window stays under its sill.
- **Openings**: one through a stretch of a wall; no radiator in a door's swing or on an arch; a door
  opening into the room swings clear of the walls. A window, a radiator, the riser, a socket or a switch
  stands in a recess whole, or out of it, not half in it; two recesses, or a recess and a door or an arch, do not share a
  stretch of a wall at the same heights; two recesses at an inside corner do not run into each other
  behind it. A socket or a switch shares its stretch at its heights with no other opening but the recess it
  stands in.
- **Sockets and switches**: none behind a unit, out of reach, except a socket under a base unit's
  worktop, behind a hood or behind a fridge standing free; one in the open over the worktop 300 mm or
  more along the wall from a sink's cut-out and 200 mm from a hob's. No standard fixes these distances:
  UK guidance asks 300 mm from a sink and 100 mm from a hob (BS 7671 sets none), Russian guides
  300–600 mm and 200–500 mm.
- **Seating**: every chair inside the room, off the units and the doors' way. Behind one that stands so
  and faces its table, 800 mm from the table's edge to a wall or a cabinet; behind an island with seats
  the same.
- **Bar counters**:
  - held up by its legs, brackets at a wall or units it rests on, else an error; its legs not in one
    another;
  - an end reaching 300 mm or more past its last leg or bracket wants a leg under it;
  - at most 1600 mm between two legs or brackets: a planning assumption, as no maker gives one
    (Worktop Express puts two legs under the ends of a bar for three, some 1.8 m);
  - its underside 100 mm or more over a radiator under it, for its heat;
  - its top under a window's sill, as a worktop's.
- **Bar stools**: 800 mm behind each, from the counter to a wall or a unit, as behind a chair. Before
  each, room for the knees under the counter (NKBA): 460 mm deep under a counter 760 mm high, 380 mm at
  910 mm, 300 mm at 1070 mm, for the nearest of these heights. It runs from the counter's edge to a wall,
  or to a unit, a radiator or one of the counter's legs that is there at the height of the seat; the knees
  pass over what is no higher.
- **Small appliances**: each stands whole on a top, clear of the units, the sink, the hob and one another,
  under what is over it, with the air its maker wants free above, behind and at its sides. All of these are
  warnings.
- **Gas boiler**: 100 mm sideways to a hob or a cooker (SP 402.1325800.2018 gives 10 cm from a gas
  cooker), 700 mm free in front to service it. The boiler's manual and the local gas rules decide.
- **Heights**:
  - worktop at 858 mm (100 mm plinth, 720 mm carcass, 38 mm worktop);
  - wall cabinets 550 mm above it;
  - a chimney hood 650 mm above an electric hob and 750 mm above a gas one;
  - a new socket 1100 mm to its middle, over the worktop (DIN 18015-3 gives 1050 mm), a new switch 900 mm;
    in one frame 71 mm from middle to middle;
  - 180 mm or more over an open shelf's board, shelves put over one another 300 mm apart;
  - a utensil rail 450 mm over the worktop to its top.

The furniture of the other rooms goes by `furniture.yaml`. In one place with another thing, outside the room, in
a door's swing or hung on no wall a thing is an error; the rest is advice, given as warnings:
- **Clear floor**: 550 mm before a toilet and 200 mm at its sides (NKBA: 530 mm, and 380 mm from its middle);
  550 mm before a bath, 600 mm before a basin; 600 mm round a bed, at one side of a narrow one; 800 mm before hinged wardrobe doors,
  600 mm before sliding ones, 700 mm before drawers; 350 mm before a sofa. What a hand moves aside, a chair or
  a pouffe, takes none of it.
- **Water**: a socket or a switch 600 mm along the floor from a bath or a shower, up to 2250 mm high (GOST R
  50571.7.701). A Russian standard; where you build, the local wiring rules decide.
- **Windows**: nothing higher than the sill before a window.
- **What a room needs**: a bathroom a bath or a shower and a basin, a bedroom a bed, a living room a seat.

Sources:
- [NKBA Kitchen Planning Guidelines](https://kb.nkba.org/uploads/2022/05/Kitchen-Planning-Guidelines.pdf)
- [IKEA METOD sizes](https://www.ikea.com/sa/en/rooms/kitchen/how-to/how-to-choose-kitchen-cabinets-and-cabinet-interiors-pubde8f91e0)
- [worktop and wall cabinet heights](https://www.cian.ru/stati-gramotnaja-ergonomika-kuhni-za-8-shagov-343227/)
- [hood heights, Bosch](https://www.bosch-home.com/za/experience-bosch/kitchen-planning-tips/appliances)
- [a wall-hung boiler's size and the room it wants, Viessmann](https://res.cloudinary.com/wholesale-plumbing/image/upload/Documents2/Viessmann_B1KA_Specification_Sheet.pdf)
- [how close a socket may be to a sink, ECA on Voltimum](https://www.voltimum.co.uk/news/eca/q-day-how-close-can-i-place-socket)
- [socket and switch distances from a hob, Professional Electrician](https://professional-electrician.com/?p=31943)
- [sockets in a kitchen, Lifehacker](https://lifehacker.ru/rozetki-na-kuxne/) (in Russian)
- [where a switch goes beside a door, wohnglueck.de](https://wohnglueck.de/artikel/steckdosen-hoehe-54261) and
  [the zones of DIN 18015-3, Baunetz Wissen](https://www.baunetzwissen.de/elektro/fachwissen/leitungen-verteiler/leitungsverlegung-und-installationszonen-153012) (in German)
- frames of several sockets and switches: [80.8 and 151.9 mm, Gira E1](https://www4.gira.com/data3/PI_Gira_E1.pdf);
  [a frame of 5, 364 × 80 mm, Busch-Jaeger](https://www.elektro-wandelt.de/Busch-Jaeger-1725-884K-future-linear-Rahmen-5-fach-studioweiss-matt-2CKA001754A4418.html) (in German)
- the way through an arch, the room over a shelf, a rail's sizes and the small appliances' sizes: the pages named
  beside their values in `kitchen.yaml` and `appliances.yaml`
- [SP 402.1325800.2018, gas in homes](https://meganorm.ru/mega_doc/norm/pravila/0/sp_402_1325800_2018_svod_pravil_zdaniya_zhilye_pravila.html) (in Russian)
- [niche sizes of built-in appliances](https://www.mediamarkt.nl/en/content/kitchen/refrigerators/niche-sizes-built-in-appliances)
- recesses: [niches in walls as objects of their own, Live Home 3D](https://www.livehome3d.com/support/help/mac/en/working-with-objects-niches-and-wall-panels);
  [a niche in a wall, Graphisoft Archicad](https://help.graphisoft.com/MEP/30/INT/Topics/040_ElementsVB/040_ElementsVB-262.html);
  [measuring a room with its niches, Room Survey](https://roomsurvey.support.compusoftgroup.com/hc/articles/12897551750673);
  [measuring the niche of a built-in fridge, Coolblue](https://www.coolblue.nl/en/advice/measure-niche-dimensions-build-in-fridge.html);
  [the cupboard under a kitchen window in older flats, T—J](https://t-j.ru/vopros-o-dizaine-kak-obygrat-shkafchik-pod-oknom-v-khrushchevke/) (in Russian)
- corner units: [blind, L-shaped and diagonal, Home Decorators](https://homedecoratorscabinetry.homedepot.com/blogs/inspiration-and-guides/corner-cabinets-kitchen-ideas);
  [a corner base frame of 88 × 60 cm, IKEA METOD](https://www.ikea.gr/en/products/metod-corner-base-cabinet-frame-88x60x80-cm/40596748/);
  [a corner wall cabinet frame of 68 × 68 cm, IKEA METOD](https://mgmt.ikea.gr/en/products/metod-corner-wall-cabinet-frame/00212554/);
  [a diagonal wall cabinet, Kitchen Cabinet Kings](https://kitchencabinetkings.com/glossary/wall-diagonal-corner-cabinet/);
  [a blind corner wall cabinet 24 in wide and 12 in deep, Home Decorators](https://homedecoratorscabinetry.homedepot.com/products/wbcu2736pfgr-ndo)
- bar counters: [bar and counter heights, Upgraded Home](https://upgradedhome.com/standard-bar-height);
  [counter height, Wayfair](https://www.wayfair.com/sca/ideas-and-advice/guides/what-is-standard-counter-height-T23120);
  [L-shaped and curved bars, Dimensions.com](https://www.dimensions.com/element/bar-l-shape-curve);
  [legs under a breakfast bar, how many and where, Worktop Express](https://www.worktop-express.co.uk/use-legs-for-breakfast-bar-support);
  [fitting breakfast bar legs, Worktop Express](https://www.worktop-express.co.uk/install-breakfast-bar-legs-kitchen-worksurfaces/);
  [bar brackets](https://productcenter.ru/products/69836/barnyie-kronshtieiny-mietallichieskiie) (in Russian);
  [a shelf over a radiator, Homes & Gardens](https://www.homesandgardens.com/uk/solved/are-shelves-over-radiators-a-good-idea)
- bathrooms: [clearances of the NKBA, Supply House Times](https://supplyht.com/articles/92491-nkba-placement-of-bath-fixtures);
  [a field guide to baths, Journal of Light Construction](https://www.jlconline.com/how-to/interiors/baths/baths-field-guide);
  [GOST R 50571.7.701, electrics near a bath](https://meganorm.ru/Data1/6/6049/index.htm) (in Russian)
- bedrooms: [clearances, Homes & Gardens](https://www.homesandgardens.com/interior-design/bedrooms/an-expert-guide-to-bedroom-clearances-measurements-and-spacing);
  [sizes of bedrooms, Houzz](https://www.houzz.com.sg/ideabooks/109239110)
- living rooms: [clearances, Homes & Gardens](https://www.homesandgardens.com/interior-design/living-rooms/a-guide-to-living-room-clearances-measurements-and-spacing)
- drawing a room by its corners: [adding corners, magicplan](https://help.magicplan.app/add-corners);
  [walls, Live Home 3D](https://www.livehome3d.com/support/help/mac/en/working-with-objects-walls);
  [a room that is not square from its walls and a diagonal, Sweet Home 3D forum](https://www.sweethome3d.com/support/forum/viewtopic.php?p=7775)
- bar stools: [seat sizes and heights, WebstaurantStore](https://www.webstaurantstore.com/article/1045/bar-stool-dimensions.html);
  [the room each takes, Wayfair](https://www.wayfair.com/sca/ideas-and-advice/guides/bar-stool-dimensions-how-to-choose-the-right-ones-T494);
  the knee room is NKBA's (above)

## Third-party material

- **three.js** 0.187.0 (`internal/server/web/vendor/three/`): MIT, its `LICENSE` beside it. Files
  used: the core, OrbitControls, RoomEnvironment.
- **IBM Plex Sans and Plex Mono** (`internal/server/web/fonts/`): SIL OFL 1.1, `OFL.txt` beside them.
- **Textures** (`catalog/textures/`): every one CC0 1.0. Only their base-colour maps are kept, at
  1024 px.

| Texture | For | Author | Source |
|---|---|---|---|
| White woodchip | walls | ambientCG | <https://ambientcg.com/view?id=Wallpaper001A> |
| Green trellis print | walls | cgbookcase | <https://www.cgbookcase.com/textures/pattern-01> |
| Retro petal print | walls | cgbookcase | <https://www.cgbookcase.com/textures/pattern-02> |
| Sage scallop print | walls | cgbookcase | <https://www.cgbookcase.com/textures/pattern-06> |
| Light oak veneer | fronts | Jenelle van Heerden | <https://polyhaven.com/a/oak_veneer_02> |
| Walnut veneer | fronts | Jenelle van Heerden | <https://polyhaven.com/a/walnut_veneer> |
| White maple veneer | fronts | Jenelle van Heerden | <https://polyhaven.com/a/white_maple_veneer> |
| Light grey concrete | fronts | ambientCG | <https://ambientcg.com/view?id=Concrete034> |
| Dark stained oak veneer | fronts | Jenelle van Heerden | <https://polyhaven.com/a/black_oak_veneer> |
| White marble | worktop | ambientCG | <https://ambientcg.com/view?id=Marble005> |
| Dark granite | worktop | cgbookcase | <https://www.cgbookcase.com/textures/granite-08-large> |
| Birch butcher block | worktop | ambientCG | <https://ambientcg.com/view?id=Wood091A> |
| White terrazzo | worktop | ambientCG | <https://ambientcg.com/view?id=Terrazzo013> |
| Oak laminate planks | floor | Dario Barresi, Charlotte Baglioni | <https://polyhaven.com/a/laminate_floor_02> |
| Large beige ceramic tiles | floor | Charlotte Baglioni | <https://polyhaven.com/a/interior_tiles> |
| Beige limestone tiles | floor | ambientCG | <https://ambientcg.com/view?id=Tiles139> |
| Oak herringbone parquet | floor | Jenelle van Heerden, Sergej Majboroda | <https://polyhaven.com/a/herringbone_parquet> |
| White subway tiles | backsplash | cgbookcase | <https://www.cgbookcase.com/textures/subway-tiles-01> |
| White hexagon mosaic | backsplash | ambientCG | <https://ambientcg.com/view?id=Tiles071> |
| White square tiles | backsplash | ambientCG | <https://ambientcg.com/view?id=Tiles107> |
| Blue and white patterned tiles | backsplash | ambientCG | <https://ambientcg.com/view?id=Tiles101> |

The three wallpaper prints are flat graphic patterns, not scans of paper. No CC0 1.0 damask or
striped wallpaper scan could be found.

## Development

```sh
go vet ./... && go test ./...
```

| Package | What |
|---|---|
| `cmd/magicrooms` | the command: the planner's folder, the browser, `new`, `save`, `catalog`, `version` |
| `internal/catalog` | loads and checks the catalog |
| `internal/plan` | the plan: room geometry, what doors and windows keep clear, the arrangement, the planning rules, where the chairs stand |
| `internal/scene` | the plan in 3D: objects of one class each, meshes per material, UVs in metres |
| `internal/export` | GLB, the point cloud (PLY, XYZ), the drawings (SVG) and the project's documents (PDF); an elevation is the scene's faces seen from the room, a round surface (a round leg, the curve of a counter's top) as one face round it |
| `internal/pdf` | a PDF writer of its own: pages in mm, the IBM Plex fonts embedded as subsets, the planner's SVG drawings put on a page as vectors |
| `internal/server` | the API and the page (`web/`, embedded into the binary): `edit.js` is where things may go, `session.js` the line of changes the server answers, `edits.js` what a person does to a plan, `outline.js` the corners and walls of a room changed by hand, `hands.js` the pointer, the same in 3D and on the plan |
| `internal/texture` | a texture's image, recoloured or as it is |
| `internal/geom` | plane geometry |

The tests cover:
- the catalog and its errors;
- every room shape with every layout, the island, and the wall units and the hood the arrangement hangs;
- rooms of any shape: each kind of room arranged in slanted, L-shaped and triangular ones, corners the
  planner does not take, what goes along with a wall that moves, turns, is split or goes (`/api/refit`), and
  the page's changes of an outline against the server (`testdata/room.test.mjs`);
- the furniture of the other rooms: each rule, each thing of the list put into its room, its place on the
  floor on the page against the server's, dragging, hanging, turning and resizing it in a slanted room;
- refused plans, and every way a hand-placed unit can break a rule (past the wall's end, onto a
  neighbour, in front of a window, into a tall unit, a hood away from the hob);
- the chairs: the ones a model comes with, chairs set by hand moving and turning with their table, a
  chair outside the room or on the units;
- recesses: what stands in one and what may not, a unit set into one from the floor, before a radiator
  at its back or beside it or not, and the errors of openings sharing a stretch or a corner;
- bar counters: held up or not, at a wall, on units and in the open, too long a reach or span, legs in
  one another, over a radiator, before a window, through the riser, a stool's room behind it and for its
  knees; each shape on each kind of leg, the page's against the server's, and what holds one up (legs,
  brackets, a unit under it) on the page against the server;
- the placing rule of the page (`testdata/edit.test.mjs`, run by `go test` through Node when Node is
  installed, skipped otherwise): the grid, lining up, stepping aside, swapping, refusing, doors, corner
  units, tables and benches, wall units and tall units, sizes and gaps set by hand, moving to another wall,
  adding without dragging, starting an island, turning it, where an island and furniture fit, a door
  sliding along its wall, a chair moving on its own, a table moving, turning and changing its shape with
  its chairs, where one more chair goes, a bar counter dropped by a wall and given another height or
  more legs, a unit moved from under one, a hood moving with its hob (dragged, with an island, pushed by a
  corner unit or a turn, never past its wall's end, one of two staying where it has no room), what a recess
  keeps clear, a unit sunk in a recess as the server has it (moved into it, clicked into it, deep in beside a radiator
  at one end of its back, just past the riser, before a radiator 50 mm beside it, a neighbour stepping
  into it, one wholly in it stepping aside in it, turned or placed freely out of it, a hood over a cooker
  in it) and the room it leaves before it, a window moved into a recess, a recess put round a window or
  clear of one behind an inside corner (touching it or not), the riser put in a recess, and a radiator
  moved there from another wall, beside a fridge that would come out onto a table before it, a radiator
  moved from a recess round the corner, the column it leaves going back in;
- the line of changes (`testdata/session.test.mjs`): each made on the plan the one before it left, refused
  ones leaving it as it was, undo, redo and a new arrangement finding the same things again, a recess
  moved with what stands at its back, to another wall clear of a fridge there and of a window there, a
  new window's radiator in a recess before a cooker sunk there, none where the recess is too shallow for
  both;
- plans saved by earlier versions (`testdata/saves`): each opens as it was saved and is worked on with all
  there is now;
- the size field (`testdata/dom.test.mjs`): what is typed is taken, or stays with the reason;
- every face of every unit and thing of furniture turned outwards; the GLB checked against the glTF 2.0
  structure;
- the point cloud, its determinism and its classes, and no points on the faces against a wall;
- the drawings, a door's and a window's own faces on an elevation among them, and a bar counter on the
  elevation of the wall it stands at;
- the API, every kind of room through it in a ready and a custom shape, including refused requests and files outside the served folders.

Releases are built by GitHub Actions when an annotated `v*` tag is pushed (`.github/workflows/release.yml`):
the tests, then archives for macOS (one universal binary), Windows and Linux with the catalog, published
with the tag's message as the release notes. The downloads page (`site/`) reads the releases from the
GitHub API in the browser; `.github/workflows/pages.yml` publishes it when `site/` changes on main.
