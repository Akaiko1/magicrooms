// The 3D view: the kitchen as solid shapes or as a point cloud, in its finishes or its class colours,
// optionally cel-shaded (bands of light and ink outlines from depth and normals), with the walls between
// the camera and the room cut away. A module pressed is the app's to drag: the view turns the pointer into
// a point of the floor plan and shows where the module and its neighbours would go.
import * as THREE from "three";
import { OrbitControls } from "three/addons/controls/OrbitControls.js";
import { RoomEnvironment } from "three/addons/environments/RoomEnvironment.js";

const INK = new THREE.Color("#2b2723"); // linear once THREE.Color has read it
const COPPER = new THREE.Color("#b56236");
const CHILI = new THREE.Color("#c4453a");
const GRID = new THREE.Color("#2f2c29"); // graphite: reads on a light floor and a wood one alike
const MAX_WALLS = 16;
const DRAG = 4; // pixels before a press becomes a drag

// itemOf is the item (dining table) a mesh belongs to, by its object's id (table:N, chair:N:c); -1 for none.
export function itemOf(info) {
  const match = /^(?:table|chair):(\d+)/.exec(info?.id || "");
  return match ? Number(match[1]) : -1;
}

// chairOf is the chair a mesh belongs to, by its object's id (chair:N:c), as "N:c"; null for none.
export function chairOf(info) {
  const match = /^chair:(\d+):(\d+)$/.exec(info?.id || "");
  return match ? `${match[1]}:${match[2]}` : null;
}

// openingOf is the door, window, radiator or riser a mesh belongs to, by its object's id (opening:N); -1 for none.
export function openingOf(info) {
  const match = /^opening:(\d+)$/.exec(info?.id || "");
  return match ? Number(match[1]) : -1;
}

// pickOf is what a press on a mesh takes hold of: a module ({run, index}), a chair ({chair: "N:c"}), a
// table with its chairs ({item}) or an opening ({opening}); null for the room itself.
function pickOf(info) {
  if (!info) return null;
  if (info.run >= 0) return { run: info.run, index: info.index };
  if (chairOf(info)) return { chair: chairOf(info) };
  if (itemOf(info) >= 0) return { item: itemOf(info) };
  if (openingOf(info) >= 0) return { opening: openingOf(info) };
  return null;
}

function decode(b64, Type) {
  const bytes = Uint8Array.from(atob(b64), (c) => c.charCodeAt(0));
  return new Type(bytes.buffer);
}

// Three tones of light for cel shading.
function toonRamp() {
  const data = new Uint8Array([90, 170, 255]);
  const texture = new THREE.DataTexture(data, data.length, 1, THREE.RedFormat);
  texture.minFilter = texture.magFilter = THREE.NearestFilter;
  texture.needsUpdate = true;
  return texture;
}

const pointsVertex = `
  attribute vec3 colour;
  attribute float cls;
  attribute float wall;
  uniform float size;
  uniform float scale;
  uniform float hidden;      // the walls cut away, a bit each
  uniform float ceiling;     // the ceiling's class, -1 to show it
  uniform vec3 classColours[32];
  uniform bool useClass;
  varying vec3 vColour;
  varying vec3 vNormal;
  varying float vHide;
  vec3 linear(vec3 c) { return mix(c / 12.92, pow((c + 0.055) / 1.055, vec3(2.4)), step(0.04045, c)); }
  void main() {
    vColour = useClass ? classColours[int(cls)] : linear(colour);
    vNormal = normalize(normal);
    vHide = (wall >= 0.0 && mod(floor(hidden / exp2(wall)), 2.0) > 0.5) || cls == ceiling ? 1.0 : 0.0;
    vec4 mv = modelViewMatrix * vec4(position, 1.0);
    gl_PointSize = clamp(size * scale / -mv.z, 1.0, 24.0);
    gl_Position = projectionMatrix * mv;
  }`;

const pointsFragment = `
  uniform bool cel;
  uniform bool normalPass;
  uniform vec3 light;
  varying vec3 vColour;
  varying vec3 vNormal;
  varying float vHide;
  void main() {
    if (vHide > 0.5) discard;
    vec2 c = gl_PointCoord - 0.5;
    if (dot(c, c) > 0.25) discard;
    if (normalPass) { gl_FragColor = vec4(vNormal * 0.5 + 0.5, 1.0); return; }
    float lambert = max(dot(vNormal, light), 0.0);
    float shade = cel ? (lambert > 0.6 ? 1.0 : lambert > 0.2 ? 0.82 : 0.66) : 0.62 + 0.38 * lambert;
    gl_FragColor = vec4(vColour * shade, 1.0);
    #include <colorspace_fragment>
  }`;

// The ink pass: outlines where depth jumps or the surface turns.
const inkFragment = `
  uniform sampler2D colour;
  uniform sampler2D depth;
  uniform sampler2D normals;
  uniform vec2 texel;
  uniform float near;
  uniform float far;
  uniform vec3 ink;
  uniform bool sparse;   // a point cloud: the background between points is no edge
  varying vec2 vUv;
  float linear(vec2 uv) {
    float z = texture2D(depth, uv).x * 2.0 - 1.0;
    return 2.0 * near * far / (far + near - z * (far - near));
  }
  void main() {
    vec4 base = texture2D(colour, vUv);
    float d = linear(vUv);
    float edge = 0.0;
    vec3 n = texture2D(normals, vUv).xyz;
    for (int i = 0; i < 4; i++) {
      vec2 o = i == 0 ? vec2(texel.x, 0.0) : i == 1 ? vec2(-texel.x, 0.0) : i == 2 ? vec2(0.0, texel.y) : vec2(0.0, -texel.y);
      if (sparse && (texture2D(depth, vUv + o).x > 0.9999 || texture2D(depth, vUv).x > 0.9999)) continue;
      float dn = linear(vUv + o);
      edge = max(edge, smoothstep(0.012, 0.04, abs(dn - d) / max(d, 0.001)));
      vec3 nn = texture2D(normals, vUv + o).xyz;
      edge = max(edge, smoothstep(0.18, 0.4, distance(n, nn)));
    }
    gl_FragColor = vec4(mix(base.rgb, ink, edge * 0.9), base.a);
    #include <colorspace_fragment>
  }`;

export class Viewer {
  constructor(canvas, { onPick, onHover, onPress, onFinish, onHandle } = {}) {
    this.canvas = canvas;
    this.onPick = onPick || (() => {});
    this.onHover = onHover || (() => {});
    this.onPress = onPress || (() => false);
    this.onFinish = onFinish || (() => {});
    this.onHandle = onHandle || (() => {});
    this.renderer = new THREE.WebGLRenderer({ canvas, antialias: true, alpha: true, preserveDrawingBuffer: true });
    this.renderer.setPixelRatio(Math.min(window.devicePixelRatio, 2));
    this.renderer.outputColorSpace = THREE.SRGBColorSpace;
    this.renderer.shadowMap.enabled = true;
    this.renderer.shadowMap.type = THREE.PCFShadowMap;
    // The shadows change only when something moves: turning the camera does not redraw them.
    this.renderer.shadowMap.autoUpdate = false;
    this.scene = new THREE.Scene();
    // A soft studio room to reflect: steel and glass read as such, not as black.
    const pmrem = new THREE.PMREMGenerator(this.renderer);
    this.scene.environment = pmrem.fromScene(new RoomEnvironment(), 0.04).texture;
    this.scene.environmentIntensity = 0.55;
    this.camera = new THREE.PerspectiveCamera(38, 1, 0.05, 200);
    this.camera.up.set(0, 0, 1);
    this.controls = new OrbitControls(this.camera, canvas);
    this.controls.enableDamping = true;
    this.controls.dampingFactor = 0.12;
    this.controls.screenSpacePanning = true;
    this.controls.addEventListener("change", () => this.invalidate());
    this.hemi = new THREE.HemisphereLight(0xfff8ee, 0xb9ad9a, 0.9);
    this.sun = new THREE.DirectionalLight(0xfff1e0, 1.5);
    this.sun.castShadow = true;
    this.sun.shadow.mapSize.set(2048, 2048);
    this.sun.shadow.bias = -0.0004;
    this.sun.shadow.normalBias = 0.02;
    this.scene.add(this.hemi, this.sun, this.sun.target);
    this.group = new THREE.Group();
    this.scene.add(this.group);
    this.ramp = toonRamp();
    this.textures = new Map();
    this.state = { display: "model", colour: "finishes", cel: false, cutaway: true, pointSize: 2.5, spacing: 0.01 };
    this.trial = null;
    this.outline = [];
    this.classColours = new Map();
    this.selection = new THREE.Box3Helper(new THREE.Box3(), COPPER);
    this.selection.visible = false;
    this.hoverBox = new THREE.Box3Helper(new THREE.Box3(), new THREE.Color("#5b5650"));
    this.hoverBox.visible = false;
    this.scene.add(this.selection, this.hoverBox);
    this.moved = [];       // meshes a preview moved
    // A preview's outline and ghost, made once and only moved, scaled and coloured per pointer move.
    this.drag = new THREE.Group();
    const unit = new THREE.BoxGeometry(1, 1, 1);
    this.outlineBox = new THREE.LineSegments(new THREE.EdgesGeometry(unit), new THREE.LineBasicMaterial({ color: COPPER, depthTest: false, transparent: true }));
    this.ghostBox = new THREE.Mesh(unit, new THREE.MeshBasicMaterial({ color: COPPER, transparent: true, opacity: 0.22, depthWrite: false }));
    for (const box of [this.outlineBox, this.ghostBox]) { box.matrixAutoUpdate = false; box.renderOrder = 10; box.visible = false; }
    this.drag.add(this.outlineBox, this.ghostBox);
    this.scene.add(this.drag);
    this.byModule = new Map(); // "run:index" -> its meshes
    this.measures = document.createElement("div");
    this.measures.className = "measures";
    // The handle that moves a whole island, over its middle while one of its units is selected.
    this.handle = Object.assign(document.createElement("button"), { className: "island-grip", hidden: true, title: "Drag to move the island" });
    this.handle.setAttribute("aria-label", "Move the island");
    this.handle.innerHTML = '<svg viewBox="0 0 20 20" aria-hidden="true"><path d="M3 10h14M10 3v14M5.5 7.5 3 10l2.5 2.5M14.5 7.5 17 10l-2.5 2.5M7.5 5.5 10 3l2.5 2.5M7.5 14.5 10 17l2.5-2.5"/></svg>';
    this.handle.addEventListener("pointerdown", (e) => { if (e.button === 0) { e.preventDefault(); this.onHandle(e); } });
    this.handleAt = null;
    canvas.parentElement.append(this.measures, this.handle);
    this.labels = [];
    this.raycaster = new THREE.Raycaster();
    this.setupInk();
    this.setupPointer();
    new ResizeObserver(() => this.resize()).observe(canvas);
    this.resize();
    const loop = () => {
      if (this.controls.update() || this.dirty) {
        this.dirty = false;
        this.draw();
      }
      requestAnimationFrame(loop);
    };
    requestAnimationFrame(loop);
  }

  invalidate() { this.dirty = true; }

  setupInk() {
    // The scene renders into a linear target; the ink pass converts to the screen's colours.
    this.colourTarget = new THREE.WebGLRenderTarget(1, 1, { type: THREE.HalfFloatType });
    this.colourTarget.depthTexture = new THREE.DepthTexture(1, 1);
    this.normalTarget = new THREE.WebGLRenderTarget(1, 1);
    this.inkMaterial = new THREE.ShaderMaterial({
      uniforms: {
        colour: { value: this.colourTarget.texture }, depth: { value: this.colourTarget.depthTexture },
        normals: { value: this.normalTarget.texture }, texel: { value: new THREE.Vector2() },
        near: { value: this.camera.near }, far: { value: this.camera.far }, ink: { value: INK }, sparse: { value: false },
      },
      vertexShader: "varying vec2 vUv; void main() { vUv = uv; gl_Position = vec4(position.xy, 0.0, 1.0); }",
      fragmentShader: inkFragment,
      depthTest: false,
      depthWrite: false,
    });
    this.inkScene = new THREE.Scene();
    this.inkScene.add(new THREE.Mesh(new THREE.PlaneGeometry(2, 2), this.inkMaterial));
    this.inkCamera = new THREE.OrthographicCamera(-1, 1, 1, -1, 0, 1);
    this.normalMaterial = new THREE.MeshNormalMaterial();
  }

  setupPointer() {
    let down = null;
    // A press on something movable is the app's (it drags it); the orbit never sees it. Capture runs
    // before the orbit's own listener on the canvas.
    this.canvas.addEventListener("pointerdown", (e) => {
      down = { x: e.clientX, y: e.clientY, taken: false };
      if (e.button !== 0) return;
      const hit = this.hit(e);
      if (hit && this.onPress(e, hit.object.userData.info, hit.point)) {
        down.taken = true;
        this.controls.enabled = false;
        e.stopImmediatePropagation();
        this.hoverBox.visible = false;
        this.canvas.style.cursor = "grabbing";
        window.addEventListener("pointerup", () => { this.controls.enabled = true; this.canvas.style.cursor = ""; }, { once: true });
      }
    }, { capture: true });
    this.canvas.addEventListener("pointerup", (e) => {
      if (!down || down.taken || Math.hypot(e.clientX - down.x, e.clientY - down.y) > DRAG || e.button !== 0) return;
      const hit = this.hit(e);
      this.onPick(hit ? { ...hit.object.userData.info, clientX: e.clientX, clientY: e.clientY } : null);
    });
    this.canvas.addEventListener("dblclick", (e) => {
      const hit = this.hit(e);
      if (hit) this.onFinish({ ...hit.object.userData.info, clientX: e.clientX, clientY: e.clientY });
    });
    let pending = false;
    this.canvas.addEventListener("pointermove", (e) => {
      if (pending || e.buttons) return;
      pending = true;
      requestAnimationFrame(() => {
        pending = false;
        const hit = this.hit(e);
        const info = hit ? hit.object.userData.info : null;
        this.onHover(info ? { ...info, clientX: e.clientX, clientY: e.clientY } : null);
        const pick = pickOf(info);
        this.canvas.style.cursor = pick ? "grab" : info?.surface ? "pointer" : "";
        this.boxAround(this.hoverBox, pick);
      });
    });
    this.canvas.addEventListener("pointerleave", () => { this.onHover(null); this.boxAround(this.hoverBox, null); });
  }

  // boxAround puts a helper round everything of a module ({run, index}), an item ({item}: a table and its
  // chairs), a chair ({chair: "N:c"}) or an opening ({opening}).
  boxAround(helper, info) {
    const box = new THREE.Box3();
    if (info && this.meshes) {
      for (const mesh of this.meshes) {
        const other = mesh.userData.info;
        const same = info.opening >= 0 ? openingOf(other) === info.opening
          : info.chair ? chairOf(other) === info.chair
          : info.item >= 0 ? itemOf(other) === info.item
          : other.run === info.run && other.index === info.index;
        if (same && mesh.visible) box.expandByObject(mesh);
      }
    }
    const show = !box.isEmpty();
    if (show) helper.box.copy(box.expandByScalar(0.008));
    if (show !== helper.visible || show) this.invalidate();
    helper.visible = show;
  }

  // planPoint is the point of the floor plan under the pointer, on the plane at height z; null when the
  // pointer points away from it.
  planPoint(clientX, clientY, z) {
    const rect = this.canvas.getBoundingClientRect();
    const ndc = new THREE.Vector2(((clientX - rect.left) / rect.width) * 2 - 1, -((clientY - rect.top) / rect.height) * 2 + 1);
    this.raycaster.setFromCamera(ndc, this.camera);
    const point = new THREE.Vector3();
    if (!this.raycaster.ray.intersectPlane(new THREE.Plane(new THREE.Vector3(0, 0, 1), -z), point)) return null;
    if (this.box && point.distanceTo(this.box.getCenter(new THREE.Vector3())) > 4 * this.box.getSize(new THREE.Vector3()).length()) return null;
    return { x: point.x, y: point.y };
  }

  // wallPoint is the point of the floor plan under the pointer read on the vertical face t in front of a
  // line (a wall, the front of the units along it); null when the pointer points away from it.
  wallPoint(clientX, clientY, line, t) {
    const rect = this.canvas.getBoundingClientRect();
    const ndc = new THREE.Vector2(((clientX - rect.left) / rect.width) * 2 - 1, -((clientY - rect.top) / rect.height) * 2 + 1);
    this.raycaster.setFromCamera(ndc, this.camera);
    const normal = new THREE.Vector3(line.normal.x, line.normal.y, 0);
    const on = new THREE.Vector3(line.origin.x + line.normal.x * t, line.origin.y + line.normal.y * t, 0);
    const point = new THREE.Vector3();
    if (!this.raycaster.ray.intersectPlane(new THREE.Plane().setFromNormalAndCoplanarPoint(normal, on), point)) return null;
    return { x: point.x, y: point.y };
  }

  // metresPerPixel is how much of the plan a pixel covers at a point at height z.
  metresPerPixel(point, z) {
    const distance = this.camera.position.distanceTo(new THREE.Vector3(point.x, point.y, z));
    return (2 * distance * Math.tan((this.camera.fov * Math.PI) / 360)) / this.canvas.clientHeight;
  }

  // preview shows a placement: the modules it moves where they would go (from one line's place to
  // another's), an outline where the module lands (copper, or chili when it does not fit), a ghost for a
  // new one, the floor grid and the free stretches either side. p is null to show nothing.
  preview(p) {
    this.unmove();
    this.showBoxes(null);
    if (!p) { this.showGrid(false); this.setLabels([]); this.invalidate(); return; }
    for (const move of p.moves) {
      const turn = Math.atan2(move.to.dir.y, move.to.dir.x) - Math.atan2(move.from.dir.y, move.from.dir.x);
      const a = { x: move.from.origin.x + move.from.dir.x * move.from.s, y: move.from.origin.y + move.from.dir.y * move.from.s };
      const b = { x: move.to.origin.x + move.to.dir.x * move.to.s, y: move.to.origin.y + move.to.dir.y * move.to.s };
      const cos = Math.cos(turn), sin = Math.sin(turn);
      for (const mesh of this.byModule.get(`${move.run}:${move.index}`) || []) {
        mesh.rotation.set(0, 0, turn);
        mesh.position.set(b.x - (cos * a.x - sin * a.y), b.y - (sin * a.x + cos * a.y), 0);
        this.moved.push(mesh);
      }
    }
    this.showBoxes(p);
    this.showGrid(true);
    this.setLabels(p.labels.map((label) => ({
      at: new THREE.Vector3(p.line.origin.x + p.line.dir.x * label.s + p.line.normal.x * (p.depth + 0.02), p.line.origin.y + p.line.dir.y * label.s + p.line.normal.y * (p.depth + 0.02), p.labelZ),
      text: String(Math.round(label.length * 1000)),
    })));
    this.renderer.shadowMap.needsUpdate = true;
    this.invalidate();
  }

  // showBoxes puts the outline (and for a new unit or one that does not fit, the ghost) where a placement
  // lands: the unit box scaled to the unit and turned to its line.
  showBoxes(p) {
    this.outlineBox.visible = this.ghostBox.visible = !!p;
    if (!p) return;
    const colour = p.ok ? COPPER : CHILI;
    this.outlineBox.material.color.copy(colour);
    this.ghostBox.material.color.copy(colour);
    this.ghostBox.visible = p.ghost || !p.ok;
    const along = new THREE.Vector3(p.line.dir.x, p.line.dir.y, 0).multiplyScalar(p.width);
    const across = new THREE.Vector3(p.line.normal.x, p.line.normal.y, 0).multiplyScalar(p.depth);
    const up = new THREE.Vector3(0, 0, p.z1 - p.z0);
    const centre = new THREE.Vector3(p.line.origin.x + p.line.dir.x * (p.at + p.width / 2) + p.line.normal.x * p.depth / 2,
      p.line.origin.y + p.line.dir.y * (p.at + p.width / 2) + p.line.normal.y * p.depth / 2, (p.z0 + p.z1) / 2);
    for (const box of [this.outlineBox, this.ghostBox]) box.matrix.makeBasis(along, across, up).setPosition(centre);
  }

  showGrid(on) { if (this.grid) this.grid.visible = on; }

  // setLabels shows measures over points of the room, reusing their elements.
  setLabels(labels) {
    this.labels = labels;
    const nodes = this.measures.children;
    while (nodes.length < labels.length) this.measures.appendChild(document.createElement("span"));
    labels.forEach((label, i) => { label.node = nodes[i]; nodes[i].textContent = label.text; });
    for (let i = labels.length; i < nodes.length; i++) nodes[i].hidden = true;
  }

  // settle ends a preview whose placement is being applied: the modules stay where it put them until the
  // new model replaces them.
  settle() {
    this.showBoxes(null);
    this.showGrid(false);
    this.setLabels([]);
    this.moved = [];
    this.invalidate();
  }

  clearPreview() { this.preview(null); }

  // shift shows the meshes a test picks moved by delta on the floor (null: back where they stand), over
  // the room's grid; the selection box follows, chili when the move would not fit.
  shift(test, delta, ok) {
    this.unmove();
    if (delta) {
      for (const mesh of this.meshes || []) {
        if (!test(mesh.userData.info)) continue;
        mesh.position.set(delta.x, delta.y, 0);
        this.moved.push(mesh);
      }
    }
    this.showGrid(!!delta);
    this.selection.material.color.copy(ok === false ? CHILI : COPPER);
    if (this.selection.visible && this.moved.length) {
      const box = new THREE.Box3();
      for (const mesh of this.moved) box.expandByObject(mesh);
      this.selection.box.copy(box.expandByScalar(0.008));
    }
    this.renderer.shadowMap.needsUpdate = true;
    this.invalidate();
  }

  // shiftItem shows a table and its chairs moved by delta, chili when it would not fit there.
  shiftItem(item, delta, ok = true) { this.shift((info) => itemOf(info) === item, delta, ok); }

  // shiftChair shows one chair moved by delta, chili when it would not fit there.
  shiftChair(item, chair, delta, ok = true) { this.shift((info) => chairOf(info) === `${item}:${chair}`, delta, ok); }

  // shiftRun shows a whole island moved by delta, chili when it would not fit there.
  shiftRun(run, delta, ok = true) { this.shift((info) => info.run === run, delta, ok); }

  // setHandle puts the island's handle over a point of the room (null: no handle).
  setHandle(point) {
    this.handleAt = point ? new THREE.Vector3(point.x, point.y, point.z) : null;
    this.handle.hidden = !point || this.state.display !== "model";
    this.invalidate();
  }

  unmove() {
    for (const mesh of this.moved) { mesh.position.set(0, 0, 0); mesh.rotation.set(0, 0, 0); }
    if (this.moved.length) this.renderer.shadowMap.needsUpdate = true;
    this.moved = [];
  }

  // setGrid makes the floor grid a drag shows: cells of step, a darker line every major. It is made again
  // only when the room or the step changed.
  setGrid(step, major) {
    if (!this.box) return;
    const key = `${this.box.min.toArray()}|${this.box.max.toArray()}|${step}|${major}`;
    if (this.grid && this.gridKey === key) return;
    if (this.grid) {
      this.drag.remove(this.grid);
      for (const lines of this.grid.children) { lines.geometry.dispose(); lines.material.dispose(); }
    }
    this.gridKey = key;
    const lines = (every, opacity) => {
      const points = [];
      const { min, max } = this.box;
      const x0 = Math.floor(min.x / every) * every, y0 = Math.floor(min.y / every) * every;
      for (let x = x0; x <= max.x + 1e-9; x += every) points.push(x, min.y, 0.002, x, max.y, 0.002);
      for (let y = y0; y <= max.y + 1e-9; y += every) points.push(min.x, y, 0.002, max.x, y, 0.002);
      const geometry = new THREE.BufferGeometry();
      geometry.setAttribute("position", new THREE.Float32BufferAttribute(points, 3));
      return new THREE.LineSegments(geometry, new THREE.LineBasicMaterial({ color: GRID, transparent: true, opacity, depthWrite: false }));
    };
    this.grid = new THREE.Group();
    this.grid.add(lines(step, 0.22), lines(major, 0.5));
    this.grid.visible = false;
    this.drag.add(this.grid);
  }

  // placeHandle keeps the island's handle over the island's middle, moved with it while it is dragged.
  placeHandle() {
    const rect = this.canvas.getBoundingClientRect();
    const at = this.handleAt.clone();
    if (this.moved.length) at.add(this.moved[0].position);
    const p = at.project(this.camera);
    this.handle.style.transform = `translate(${((p.x + 1) / 2) * rect.width}px, ${((1 - p.y) / 2) * rect.height}px) translate(-50%, -50%)`;
  }

  // placeLabels keeps the measures over the points they measure.
  placeLabels() {
    const rect = this.canvas.getBoundingClientRect();
    for (const label of this.labels) {
      const p = label.at.clone().project(this.camera);
      const hidden = p.z > 1;
      label.node.style.transform = `translate(${((p.x + 1) / 2) * rect.width}px, ${((1 - p.y) / 2) * rect.height}px) translate(-50%, -50%)`;
      label.node.hidden = hidden;
    }
  }

  hit(e) {
    if (this.state.display !== "model" || !this.meshes) return null;
    const rect = this.canvas.getBoundingClientRect();
    const ndc = new THREE.Vector2(((e.clientX - rect.left) / rect.width) * 2 - 1, -((e.clientY - rect.top) / rect.height) * 2 + 1);
    this.raycaster.setFromCamera(ndc, this.camera);
    const hits = this.raycaster.intersectObjects(this.meshes.filter((m) => m.visible), false);
    return hits.find((h) => h.object.userData.info.class !== "ceiling") || null;
  }

  resize() {
    const { clientWidth: w, clientHeight: h } = this.canvas;
    if (!w || !h) return;
    this.renderer.setSize(w, h, false);
    this.camera.aspect = w / h;
    this.camera.updateProjectionMatrix();
    const ratio = this.renderer.getPixelRatio();
    this.colourTarget.setSize(w * ratio, h * ratio);
    this.normalTarget.setSize(w * ratio, h * ratio);
    this.inkMaterial.uniforms.texel.value.set(1 / (w * ratio), 1 / (h * ratio));
    if (this.pointsMaterial) this.pointsMaterial.uniforms.scale.value = (h * ratio) / (2 * Math.tan((this.camera.fov * Math.PI) / 360));
    this.invalidate();
  }

  setClasses(classes) {
    for (const c of classes) this.classColours.set(c.key, new THREE.Color(c.colour));
    this.classById = classes;
  }

  // The room's outline on the plan: its walls for the cutaway and its size for the camera.
  setOutline(outline, height) {
    const first = !this.outline.length;
    this.outline = outline;
    this.height = height;
    const box = new THREE.Box3();
    for (const p of outline) box.expandByPoint(new THREE.Vector3(p.x, p.y, 0));
    box.expandByPoint(new THREE.Vector3(0, 0, height).add(new THREE.Vector3(box.min.x, box.min.y, 0)));
    this.box = box;
    const centre = box.getCenter(new THREE.Vector3());
    const size = box.getSize(new THREE.Vector3()).length();
    this.sun.position.set(centre.x - size * 0.35, centre.y - size * 0.6, height * 2.2);
    this.renderer.shadowMap.needsUpdate = true;
    this.sun.target.position.copy(centre);
    const cam = this.sun.shadow.camera;
    cam.left = cam.bottom = -size * 0.7;
    cam.right = cam.top = size * 0.7;
    cam.near = 0.1;
    cam.far = size * 4;
    cam.updateProjectionMatrix();
    if (first) this.resetView();
  }

  resetView() {
    if (!this.box) return;
    const centre = this.box.getCenter(new THREE.Vector3());
    const size = this.box.getSize(new THREE.Vector3());
    const reach = Math.max(size.x, size.y) * 1.55 + 1.5;
    this.controls.target.set(centre.x, centre.y, 0.9);
    this.camera.position.set(centre.x - reach * 0.55, centre.y - reach * 0.85, reach * 0.9 + 1);
    this.controls.update();
    this.invalidate();
  }

  topView() {
    if (!this.box) return;
    const centre = this.box.getCenter(new THREE.Vector3());
    const size = this.box.getSize(new THREE.Vector3());
    const fit = Math.max(size.x / this.camera.aspect, size.y) / (2 * Math.tan((this.camera.fov * Math.PI) / 360));
    this.controls.target.set(centre.x, centre.y, 0);
    this.camera.position.set(centre.x, centre.y - 0.001, fit * 1.15 + this.height);
    this.controls.update();
    this.invalidate();
  }

  texture(file, size) {
    const key = `${file}|${size}`;
    if (!this.textures.has(key)) {
      const texture = new THREE.TextureLoader().load("/" + file, () => this.invalidate());
      texture.colorSpace = THREE.SRGBColorSpace;
      texture.wrapS = texture.wrapT = THREE.RepeatWrapping;
      texture.repeat.set(1 / size[0], 1 / size[1]);
      texture.anisotropy = this.renderer.capabilities.getMaxAnisotropy();
      this.textures.set(key, texture);
    }
    return this.textures.get(key);
  }

  // material makes a three.js material of a scene material, cel-shaded or not, or of a class colour.
  material(m, classKey) {
    const cel = this.state.cel;
    const params = { color: new THREE.Color(m.colour), transparent: m.opacity < 1, opacity: m.opacity };
    if (this.state.colour === "classes") {
      params.color = this.classColours.get(classKey) || new THREE.Color("#999");
      params.transparent = false;
      params.opacity = 1;
    } else if (m.file) {
      params.map = this.texture(m.file, m.size);
      params.color = new THREE.Color(0xffffff);
    }
    if (cel) return new THREE.MeshToonMaterial({ ...params, gradientMap: this.ramp });
    return new THREE.MeshStandardMaterial({ ...params, metalness: m.metallic, roughness: m.roughness });
  }

  setModel(model) {
    this.model = model;
    this.buildMeshes();
  }

  buildMeshes() {
    if (this.meshes) for (const mesh of this.meshes) { this.group.remove(mesh); mesh.geometry.dispose(); }
    for (const material of this.built || []) material.dispose();
    this.meshes = [];
    this.built = [];
    this.byModule = new Map();
    this.moved = [];
    this.hoverBox.visible = false;
    this.renderer.shadowMap.needsUpdate = true;
    if (!this.model) return;
    const cache = new Map();
    const materials = this.model.materials;
    for (const o of this.model.objects) {
      for (const m of o.meshes || []) {
        const geometry = new THREE.BufferGeometry();
        geometry.setAttribute("position", new THREE.BufferAttribute(decode(m.positions, Float32Array), 3));
        geometry.setAttribute("normal", new THREE.BufferAttribute(decode(m.normals, Float32Array), 3));
        geometry.setAttribute("uv", new THREE.BufferAttribute(decode(m.uvs, Float32Array), 2));
        geometry.setIndex(new THREE.BufferAttribute(decode(m.indices, Uint32Array), 1));
        const source = this.trial && materials[m.material].surface === this.trial.surface ? { ...materials[m.material], ...this.trial.material } : materials[m.material];
        const key = `${m.material}|${o.class}|${this.trial?.surface === source.surface ? "p" : ""}`;
        if (!cache.has(key)) { cache.set(key, this.material(source, o.class)); this.built.push(cache.get(key)); }
        const mesh = new THREE.Mesh(geometry, cache.get(key));
        mesh.userData.info = { id: o.id, class: o.class, label: o.label, run: o.run, index: o.index, surface: o.surface, wall: o.wall, material: m.material };
        const glass = materials[m.material].opacity < 1;
        mesh.castShadow = !glass && o.class !== "ceiling" && o.wall < 0;
        mesh.receiveShadow = !glass;
        this.group.add(mesh);
        this.meshes.push(mesh);
        if (o.run >= 0) {
          const key = `${o.run}:${o.index}`;
          if (!this.byModule.has(key)) this.byModule.set(key, []);
          this.byModule.get(key).push(mesh);
        }
      }
    }
    this.applyVisibility();
    this.invalidate();
  }

  // The cloud as the server sends it: a count, then positions, normals, colours, classes and walls.
  setCloud(buffer, spacing) {
    if (this.points) { this.group.remove(this.points); this.points.geometry.dispose(); }
    const view = new DataView(buffer);
    const n = view.getUint32(0, true);
    let offset = 4;
    const take = (Type, count) => {
      const array = new Type(buffer.slice(offset, offset + count * Type.BYTES_PER_ELEMENT));
      offset += count * Type.BYTES_PER_ELEMENT;
      return array;
    };
    const positions = take(Float32Array, n * 3), normals = take(Int8Array, n * 3), colours = take(Uint8Array, n * 3);
    const classes = take(Uint8Array, n), walls = take(Int8Array, n);
    const geometry = new THREE.BufferGeometry();
    geometry.setAttribute("position", new THREE.BufferAttribute(positions, 3));
    geometry.setAttribute("normal", new THREE.BufferAttribute(normals, 3, true));
    geometry.setAttribute("colour", new THREE.BufferAttribute(colours, 3, true));
    geometry.setAttribute("cls", new THREE.BufferAttribute(new Float32Array(classes), 1));
    geometry.setAttribute("wall", new THREE.BufferAttribute(new Float32Array(walls), 1));
    if (!this.pointsMaterial) {
      const classColours = Array.from({ length: 32 }, () => new THREE.Color("#999"));
      for (const c of this.classById || []) if (c.id < 32) classColours[c.id] = new THREE.Color(c.colour);
      this.pointsMaterial = new THREE.ShaderMaterial({
        uniforms: {
          size: { value: 1 }, scale: { value: 1 }, hidden: { value: 0 }, ceiling: { value: -1 },
          classColours: { value: classColours }, useClass: { value: false }, cel: { value: false },
          normalPass: { value: false }, light: { value: new THREE.Vector3(-0.35, -0.6, 0.72).normalize() },
        },
        vertexShader: pointsVertex,
        fragmentShader: pointsFragment,
      });
      this.resize();
    }
    this.spacing = spacing;
    this.points = new THREE.Points(geometry, this.pointsMaterial);
    this.points.frustumCulled = false;
    this.group.add(this.points);
    this.applyVisibility();
    this.invalidate();
  }

  set(options) {
    const before = { ...this.state };
    Object.assign(this.state, options);
    if (before.cel !== this.state.cel || before.colour !== this.state.colour) this.buildMeshes();
    this.handle.hidden = !this.handleAt || this.state.display !== "model";
    this.applyVisibility();
    this.invalidate();
  }

  // previewFinish shows a finish on a surface until the preview ends: material is the scene material's
  // fields it changes ({colour} or {colour, file, size}), null to end it.
  previewFinish(surface, material) {
    this.trial = material ? { surface, material: { file: undefined, size: undefined, ...material } } : null;
    this.buildMeshes();
  }

  hiddenWalls() {
    const hidden = new Array(MAX_WALLS).fill(0);
    if (!this.state.cutaway) return hidden;
    const eye = this.camera.position;
    const n = this.outline.length;
    for (let i = 0; i < n && i < MAX_WALLS; i++) {
      const a = this.outline[i], b = this.outline[(i + 1) % n];
      const dx = b.x - a.x, dy = b.y - a.y;
      const length = Math.hypot(dx, dy);
      const normal = { x: -dy / length, y: dx / length };
      // Whatever the camera's height: from above a wall still hides the units in front of it.
      if ((eye.x - a.x) * normal.x + (eye.y - a.y) * normal.y < 0) hidden[i] = 1;
    }
    return hidden;
  }

  applyVisibility() {
    const hidden = this.hiddenWalls();
    this.renderer.shadowMap.needsUpdate = true;
    const model = this.state.display === "model";
    for (const mesh of this.meshes || []) {
      const info = mesh.userData.info;
      mesh.visible = model && !(info.wall >= 0 && hidden[info.wall]) && !(this.state.cutaway && info.class === "ceiling");
    }
    this.inkMaterial.uniforms.sparse.value = !model;
    if (this.points) {
      this.points.visible = !model;
      const u = this.pointsMaterial.uniforms;
      u.hidden.value = hidden.reduce((mask, on, i) => mask + (on ? 2 ** i : 0), 0);
      u.ceiling.value = this.state.cutaway ? this.classById?.find((c) => c.key === "ceiling")?.id ?? -1 : -1;
      u.useClass.value = this.state.colour === "classes";
      u.cel.value = this.state.cel;
      u.size.value = this.state.pointSize * (this.spacing || 0.01) * 0.8;
    }
    this.hidden = hidden.join("");
  }

  // select marks the selection: a module ({type: "module", run, index}), a table ({type: "item", item}), a
  // chair ({type: "chair", item, chair}) or an opening ({type: "opening", index}).
  select(s) {
    const pick = s?.type === "module" ? { run: s.run, index: s.index }
      : s?.type === "item" ? { item: s.item }
      : s?.type === "chair" ? { chair: `${s.item}:${s.chair}` }
      : s?.type === "opening" ? { opening: s.index }
      : null;
    this.boxAround(this.selection, pick);
  }

  draw() {
    if (this.hiddenWalls().join("") !== this.hidden) this.applyVisibility();
    if (this.labels.length) this.placeLabels();
    if (this.handleAt) this.placeHandle();
    const renderer = this.renderer;
    if (!this.state.cel) {
      renderer.setRenderTarget(null);
      renderer.render(this.scene, this.camera);
      return;
    }
    renderer.setRenderTarget(this.colourTarget);
    renderer.render(this.scene, this.camera);
    const selection = this.selection.visible, hover = this.hoverBox.visible, drag = this.drag.visible;
    this.selection.visible = this.hoverBox.visible = this.drag.visible = false;
    if (this.state.display === "model") {
      this.scene.overrideMaterial = this.normalMaterial;
      renderer.setRenderTarget(this.normalTarget);
      renderer.render(this.scene, this.camera);
      this.scene.overrideMaterial = null;
    } else if (this.pointsMaterial) {
      this.pointsMaterial.uniforms.normalPass.value = true;
      renderer.setRenderTarget(this.normalTarget);
      renderer.render(this.scene, this.camera);
      this.pointsMaterial.uniforms.normalPass.value = false;
    }
    this.selection.visible = selection;
    this.hoverBox.visible = hover;
    this.drag.visible = drag;
    renderer.setRenderTarget(null);
    renderer.render(this.inkScene, this.inkCamera);
  }
}
