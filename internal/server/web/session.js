// The plan being edited and the changes asked of it. The plan is always one the server took: a change is made
// on a copy of it and sent, and only what the server sends back replaces it. A change the server or a rule
// refuses leaves the plan as it was and says why. Changes wait in line, one at a time, each made on the plan
// the one before it left; what they are about is followed there (edit.js, Layout.follow).
import { Layout, find, keyOf, ofRoom, refsOf } from "./edit.js";

// Refusal is why a change cannot be made, in words for the person asking for it. The server's are thrown by
// post as well.
export class Refusal extends Error {}

const HISTORY = 100; // changes that can be undone
const GONE = "It is no longer in the plan";
export const OTHER = "It was asked of the plan open before this one";
// NO_ANSWER is why a change was not made when the server did not say.
export const NO_ANSWER = "The planner does not answer";

export class Session {
  // post(path, body) asks the server, throwing a Refusal for what it will not take and another error when it
  // does not answer; served is its /api/catalog. accepted({moved, picked, change, anew}) is told of every new plan: moved
  // says where a thing of the plan before it is now (null: gone), picked is what the change made, anew whether its units
  // and furniture are other ones than before. failed(message) is told when the server does not answer, busy(on) when
  // there is work. asking() is kept with each change as asked: what the page wants to know of the moment it was asked for.
  constructor({ post, served, accepted, failed, busy, asking = () => null }) {
    Object.assign(this, { post, served, accepted, failed, busy, asking });
    this.result = null;
    this.waiting = [];
    this.holds = new Set();
    this.project = this.projects = 0; // a number of its own for each plan started or opened
    // The plans before this one and, after an undo, those after it: each with its project, what the planner said of
    // it, and where the things of the two either side of the change went (paths).
    this.history = [];
    this.future = [];
  }

  get spec() { return this.result.spec; }

  // unanswered says whether a change asked for is not answered yet: what the page shows may not be the plan yet.
  get unanswered() { return !!this.working; }

  layoutOf(spec) { return new Layout(spec, this.result.analysis, this.served); }

  // layout answers placing questions about the plan as it is.
  get layout() { return (this.placing ||= this.layoutOf(this.spec)); }

  // run puts a change in line; the promise is of null once it is made, or of why it is not. A change is
  //   change(spec, layout, ...refs, ...near)   changes the plan in place, or throws a Refusal; returns the
  //                                            thing of it to select (or a reference to it), or nothing
  //   refs      what it is about: with one of them gone it is refused
  //   near      what it goes by besides, each null when it is gone
  //   strict    refused when it brings an error of the planning rules; any other when it brings one of the room itself
  //   edited    made to the units or the furniture by hand: the room's changes then keep them
  //   arrange   of the room: lays an arranged kitchen out anew, but where only its sockets and switches change
  //             (Layout.arranged), or a function that says so once the plan is changed; force: an edited one too, and for
  //             no change
  //   reshaped()   of the outline of the room, once changed: where its walls and corners went (outline.js; Layout.refits)
  //   asks(spec, ...near)   {path, body} to ask for the plan it makes, where the server has more to do than to build it
  // or, for another plan in place of this one, plan(): {path, body} to ask for it, or a promise of it, null for none;
  // draft: it is the one the page keeps for the next visit (app.js, accepted).
  // A change is made to the plan it was asked of: one asked before another plan came in its place (an undo or a redo
  // to another, one opened or started) is refused when its turn comes, unless it would change nothing.
  run(change) {
    return new Promise((resolve) => {
      this.waiting.push({ refs: [], near: [], ...change, asked: this.asking(), project: this.project, resolve });
      this.work();
    });
  }

  async work() {
    if (this.working) return;
    this.working = true;
    this.busy(true);
    while (this.waiting.length) {
      const change = this.waiting.shift();
      let why = null;
      try { why = await this.make(change); } catch (error) {
        if (error instanceof Refusal) why = error.message;
        else why = this.stop(error);
      }
      change.resolve(why);
    }
    this.working = false;
    this.busy(false);
  }

  // stop drops what waits: the server does not answer, and what it would have made of the plan is not known.
  stop(error) {
    console.error(error);
    for (const change of this.waiting.splice(0)) change.resolve(NO_ANSWER);
    this.failed(error.message);
    return NO_ANSWER;
  }

  async make(change) {
    while (this.holds.size) await this.held;
    if (change.settle) return change.project === this.project ? null : OTHER;
    if (change.plan) {
      const asked = await change.plan();
      if (!asked) return null;
      const result = await this.post(asked.path, asked.body);
      while (this.holds.size) await this.held;
      if (change.notes) result.notes = change.notes();
      this.accept(change, result, change.moved || (() => null), null, !change.back); // another plan has nothing of this one
      return null;
    }
    if (change.refs.includes(null)) return GONE;
    const spec = structuredClone(this.spec), layout = this.layoutOf(spec);
    const made = change.change(spec, layout, ...change.refs, ...change.near);
    const as = JSON.stringify(this.spec);
    if (JSON.stringify(spec) === as && !change.force) return null;
    if (change.project !== this.project) return OTHER; // another plan came in place of the one it was asked of
    if (change.edited) spec.edited = true;
    const asked = typeof change.arrange === "function" ? change.arrange() : change.arrange;
    const arrange = change.force || asked && !spec.edited && layout.arranged(spec) !== layout.arranged(this.spec);
    // What is at the walls goes with them, before an arrangement too; a kitchen's takes a room in other sizes as it is.
    const reshaped = change.reshaped?.() ?? null, refit = layout.refits(this.spec, spec, reshaped);
    // Arranged anew, the units there were are not sent: none of them has to go with a wall, or keeps one from going. The plan
    // here has them still, to be followed where the arrangement comes out as it was (Layout.follow).
    const { path, body } = change.asks?.(spec, ...change.near) || (refit ? { path: "/api/refit", body: { ...refit, spec: arrange ? { ...spec, runs: [] } : spec, arrange } } : { path: arrange ? "/api/arrange" : "/api/build", body: spec });
    let result = await this.post(path, body);
    if (JSON.stringify({ ...result.spec, edited: change.edited ? this.spec.edited : result.spec.edited }) === as) return null; // it is just as it was
    const followed = layout.follow(reshaped, result.analysis.walls.length);
    // An arrangement puts other units and furniture in place of all there were, unless it comes out as it was.
    const set = ({ runs, items }) => JSON.stringify([runs, items]), other = set(result.spec) !== set(this.spec), anew = arrange && other;
    const moved = (ref) => (anew && !ofRoom(ref) ? null : followed(ref));
    // What was said of the arrangement holds while it stands.
    if (!arrange && (!other || reshaped)) result.notes = this.result.notes;
    // The small appliances go with what they stand on, to where the planner has it now (Layout.brought).
    const carried = anew ? [] : new Layout(result.spec, result.analysis, this.served).brought(this.layout, moved);
    if (carried.length) {
      const { notes } = result;
      for (const { item, ...to } of carried) Object.assign(result.spec.items[item], to);
      result = { ...await this.post("/api/build", result.spec), notes };
    }
    const error = this.fresh(result, moved, change.strict);
    if (error) return error;
    while (this.holds.size) await this.held;
    this.accept(change, result, moved, made && (made.type ? made : find(spec, made)), anew);
    return null;
  }

  accept(change, result, moved, picked, anew) {
    const replaced = anew && !change.plan && this.spec.edited; // what was edited by hand, by an arrangement
    if (change.back) change.back();
    else {
      if (this.result) this.history.push({ ...this.kept(), ...paths(this.layout.refs(), moved) });
      if (this.history.length > HISTORY) this.history.shift();
      this.future.length = 0;
      if (change.plan) this.project = ++this.projects;
    }
    this.result = result;
    this.placing = null;
    const now = (ref) => ref && moved(ref);
    for (const waiting of this.waiting) Object.assign(waiting, { refs: waiting.refs.map(now), near: waiting.near.map(now) });
    this.accepted({ moved, picked, change, anew, replaced });
  }

  // kept is what the history keeps of the plan as it is.
  kept() { return { spec: this.spec, notes: this.result.notes, project: this.project }; }

  // settled answers once all that was asked before it is done: null, NO_ANSWER, or OTHER when another plan has come in
  // place of the one there was when it was asked: what was to be done to that one is not to be done to this.
  settled() { return this.run({ settle: true }); }

  // fresh is the first error a result has and the plan did not, or has more of, "" for none: of any rule, or of the
  // room itself alone. A plan opened with one keeps it. One of two things in one place is of both, whichever it names.
  fresh(result, moved, any) {
    const errors = ({ analysis }) => analysis.checks.filter((c) => c.severity === "error" && (any || c.rule === "room"));
    const name = (c, now = (ref) => ref) => [c.rule, ...refsOf(c).map((ref) => keyOf(now(ref))).sort()].join(" "), had = new Map();
    for (const c of errors(this.result)) { const key = name(c, moved); had.set(key, (had.get(key) || 0) + c.count); }
    return errors(result).find((c) => {
      const key = name(c), left = (had.get(key) || 0) - c.count;
      had.set(key, left);
      return left < 0;
    })?.message || "";
  }

  // undo goes back to the plan before the last change, redo forward again.
  undo() { return this.step(this.history, this.future, "back"); }
  redo() { return this.step(this.future, this.history, "forth"); }

  step(from, to, way) {
    let entry;
    return this.run({
      plan: () => { entry = from.at(-1); return entry && { path: "/api/build", body: entry.spec }; },
      notes: () => entry.notes,
      moved: (ref) => entry[way](ref),
      back: () => {
        from.pop();
        to.push({ ...entry, ...this.kept() });
        this.project = entry.project;
      },
    });
  }

  // hold keeps the plan as it is while something of it is under a pointer, until the function it returns is called.
  hold() {
    const own = {};
    if (!this.holds.size) this.held = new Promise((resolve) => { this.let = resolve; });
    this.holds.add(own);
    return () => { if (this.holds.delete(own) && !this.holds.size) this.let(); };
  }
}

// paths are where each thing of a plan (its refs) went in the plan that took its place, forth and back: null for one
// the other does not have.
function paths(refs, moved) {
  const to = new Map(), from = new Map();
  for (const ref of refs) {
    const now = moved(ref);
    if (!now) continue;
    to.set(keyOf(ref), now);
    from.set(keyOf(now), ref);
  }
  const along = (map) => (ref) => map.get(keyOf(ref)) || null;
  return { forth: along(to), back: along(from) };
}
