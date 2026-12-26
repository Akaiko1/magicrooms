// The export: which files are saved, and those saved last; and the plan's own file, saved as the person chooses.
import { $, download, el } from "./dom.js";
import { OTHER, Refusal } from "./session.js";

export class Exporter {
  constructor(app) {
    this.app = app;
    this.form = $("exportForm");
    this.box = $("savedFiles");
    this.saved = null; // what was saved last, as the server tells it
    this.opened = 0;   // a number of its own for each time the dialog is opened
    this.form.elements.spacing.replaceChildren(...app.spacingOptions());
    this.form.elements.spacing.value = app.view.spacing;
    $("exportButton").addEventListener("click", () => this.open());
    this.form.addEventListener("submit", (e) => this.save(e));
    this.form.addEventListener("change", () => this.show());
  }

  // open shows the dialog: its files are named, and may be saved, once what is being done to the plan is done.
  open() {
    const opened = ++this.opened;
    this.waiting = true;
    this.tell();
    this.show();
    $("exportDialog").showModal();
    this.app.session.settled().then(() => {
      if (this.opened === opened) this.waiting = false;
      this.show();
    });
  }

  // tell shows the files saved last, or why none were now.
  tell(failed = "") {
    const { saved } = this;
    this.box.hidden = !saved && !failed;
    this.box.className = failed ? "saved failed" : "saved";
    this.box.replaceChildren(...(failed ? [failed] : saved ? [el("div", { textContent: files(saved) }), el("div", { className: "folder", textContent: saved.folder }),
      ...saved.files.map(({ url, name, size }) => el("div", { className: "file" }, el("a", { href: url, download: name, textContent: name }), ` · ${weight(size)}`))] : []));
  }

  formats() { return [...this.form.querySelectorAll('input[name="format"]:checked')].map((input) => input.value); }

  // show says where the files go and how many points a cloud would have, going by the one shown of this plan (project: the
  // plan it names), and whether there is anything to save: not before what was being done to the plan when the dialog
  // opened is done.
  show() {
    const { cloud, session: { result, project } } = this.app, spacing = Number(this.form.elements.spacing.value), button = $("saveButton"), none = !this.formats().length;
    $("exportName").textContent = result.spec.name;
    $("planEnding").textContent = suffixOf(this.app);
    this.project = project;
    $("cloudEstimate").textContent = cloud?.of === result ? `about ${((cloud.count * (cloud.spacing / spacing) ** 2) / 1e6).toFixed(1)} million points` : "";
    const title = none ? "Choose what to save" : this.waiting ? "Waiting for the plan" : "";
    Object.assign(button, { disabled: none || this.saving || this.waiting, textContent: this.saving ? "Saving…" : "Save files", title });
  }

  // save saves the plan the dialog names as it is once all asked before is done to it, one save at a time.
  async save(e) {
    if (e.submitter?.value === "cancel") return;
    e.preventDefault();
    if (this.saving || this.waiting) return;
    const { app, opened, project } = this, { session } = app, asked = { formats: this.formats(), spacing: Number(this.form.elements.spacing.value) };
    this.saving = true;
    this.show();
    try {
      const why = (await session.settled()) || (session.project !== project && OTHER);
      if (why) throw new Error(why);
      this.saved = await app.post("/api/save", { spec: session.spec, ...asked });
      this.tell();
      if (this.opened === opened) $("exportDialog").close();
      app.toast(`${files(this.saved)} in ${this.saved.folder.split(/[\\/]/).pop()}`, { label: "Show files", act: () => this.open() });
    } catch (error) {
      this.tell(error.message);
    } finally {
      this.saving = false;
      this.show();
    }
  }
}

// suffixOf is what the plan's file ends in: each kind of room has its own.
const suffixOf = ({ served, session }) => served.files[session.spec.space];
const weight = (bytes) => (bytes < 1e6 ? `${Math.max(1, Math.round(bytes / 1e3))} KB` : `${(bytes / 1e6).toFixed(1)} MB`);
const files = ({ files: { length } }) => `${length} ${length === 1 ? "file" : "files"} saved`;

// PlanFile saves the plan's file under a name the person chooses: where they choose through the browser's own Save
// dialog where it has one (Chrome, Edge), else as a download named in the page's dialog. The plan then takes the name,
// as a document saved as another does.
export class PlanFile {
  constructor(app) {
    this.app = app;
    this.form = $("saveAsForm");
    this.form.addEventListener("submit", (e) => this.named(e));
    $("saveAsCancel").addEventListener("click", () => $("saveAsDialog").close());
  }

  // saveAs takes a size or a name being typed first, then asks where, under the name the plan is to have by then. The
  // browser's dialog only opens straight from the key or the click, before anything is waited for. What is saved is the
  // plan shown then (project): another that comes in its place meanwhile is not.
  saveAs() {
    const { app } = this, suffix = suffixOf(app), name = app.panel.typedName(), { project } = app.session;
    document.activeElement?.blur?.();
    if (!window.showSaveFilePicker) return this.ask(name, project);
    window.showSaveFilePicker({ suggestedName: name + suffix, types: [{ description: "Magic Rooms plan", accept: { "application/json": [".json"] } }] }).then(
      async (handle) => {
        const write = async (text) => { const out = await handle.createWritable(); await out.write(text); await out.close(); };
        // A file name the plan cannot have leaves the plan its own.
        let why = await this.save(stem(handle.name, suffix), write, project);
        if (why instanceof Refusal) why = await this.save(app.session.spec.name, write, project);
        app.toast(why ? `The plan is not saved: ${why.message || why}` : `Saved as ${handle.name}`);
      },
      (error) => { if (error.name !== "AbortError") app.toast(`The plan is not saved: ${error.message}`); });
  }

  // ask is the page's own dialog for a browser without one: the name, the plan file's ending shown after it. Enter in
  // the name saves; Cancel and Escape close it.
  ask(suggested, project) {
    const { form, app } = this, { name } = form.elements;
    this.project = project;
    $("saveAsSuffix").textContent = suffixOf(app);
    this.say("");
    name.value = suggested;
    $("saveAsDialog").showModal();
    name.select();
  }

  async named(e) {
    e.preventDefault();
    const name = this.form.elements.name.value.trim(), file = name + suffixOf(this.app);
    const why = await this.save(name, (text) => download(file, text), this.project);
    if (why) return this.say(why.message || why);
    $("saveAsDialog").close();
    this.app.toast(`Downloaded ${file}`);
  }

  say(text) { Object.assign($("saveAsNote"), { textContent: text, hidden: !text }); }

  // save writes the file of a plan (project) as it is once all asked before is done, under a name, and answers null, or
  // why not (a Refusal for a name the plan cannot have; OTHER when another plan is open by then). The plan takes the name
  // once the file is written, so a file that is not changes nothing; a plan renamed meanwhile keeps its own, and another
  // that came in its place is left as it is.
  async save(name, write, project) {
    const { app } = this, { session } = app, settled = (await session.settled()) || (session.project !== project && OTHER);
    if (settled) return settled;
    const was = session.spec.name;
    try {
      await write(await app.post("/api/file", { ...session.spec, name }, "text"));
    } catch (error) {
      return error;
    }
    if (name !== was && session.spec.name === was && session.project === project) app.tell(app.edits.rename(name));
    return null;
  }
}

// stem is a file's name without the plan file's ending, or a plain .json one.
const stem = (file, suffix) => file.replace(new RegExp(`(${suffix.replace(/\./g, "\\.")}|\\.json)$`, "i"), "");
