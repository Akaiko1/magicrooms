// The export: which files are saved, and those saved last.
import { $, el } from "./dom.js";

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

  // open shows the dialog: its files are named once what is being done to the plan is done.
  open() {
    this.opened++;
    this.tell();
    this.show();
    $("exportDialog").showModal();
    this.app.session.settled().then(() => this.show());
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

  // show says where the files go and how many points a cloud would have, going by the one shown of this plan, and
  // whether there is anything to save.
  show() {
    const { cloud, session: { result } } = this.app, spacing = Number(this.form.elements.spacing.value), button = $("saveButton"), none = !this.formats().length;
    $("exportName").textContent = result.spec.name;
    $("cloudEstimate").textContent = cloud?.of === result ? `about ${((cloud.count * (cloud.spacing / spacing) ** 2) / 1e6).toFixed(1)} million points` : "";
    Object.assign(button, { disabled: none || this.saving, textContent: this.saving ? "Saving…" : "Save files", title: none ? "Choose what to save" : "" });
  }

  // save saves the plan as it is once all asked before is done to it, one save at a time.
  async save(e) {
    if (e.submitter?.value === "cancel") return;
    e.preventDefault();
    if (this.saving) return;
    const { app, opened } = this, { session } = app, asked = { formats: this.formats(), spacing: Number(this.form.elements.spacing.value) };
    this.saving = true;
    this.show();
    try {
      const why = await session.settled();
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

const weight = (bytes) => (bytes < 1e6 ? `${Math.max(1, Math.round(bytes / 1e3))} KB` : `${(bytes / 1e6).toFixed(1)} MB`);
const files = ({ files: { length } }) => `${length} ${length === 1 ? "file" : "files"} saved`;
