// The page's own elements: how one is made, how a form is brought up to date without losing the field one is
// in, and the few controls every form shares: what is typed in a field, a size in millimetres, a choice of one, a
// note of what was refused.

export const $ = (id) => document.getElementById(id);
export const mm = (metres) => Math.round(metres * 1000);

// el makes an element: ARIA states, data and the role go in as attributes (as properties they would not reach
// assistive technology or the [aria-pressed] styles), the rest as properties.
export function el(tag, props = {}, ...children) {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(props)) {
    if (key === "role" || key.startsWith("aria-") || key.startsWith("data-")) node.setAttribute(key, value);
    else node[key] = value;
  }
  for (const child of children.flat()) if (child != null && child !== false) node.append(child);
  return node;
}

// download saves a text as a file the browser puts where it keeps its downloads.
export function download(name, text) {
  const href = URL.createObjectURL(new Blob([text], { type: "application/json" }));
  el("a", { href, download: name }).click();
  setTimeout(() => URL.revokeObjectURL(href), 1000);
}

export function svgIcon(path, viewBox = "0 0 34 28") {
  const span = document.createElement("span");
  span.innerHTML = `<svg viewBox="${viewBox}" aria-hidden="true">${path}</svg>`;
  return span.firstChild;
}

// keyed brings the children of a box to a list of parts ({key, make, show}): a part met before keeps its
// element, with what is typed in it and the focus; show brings it up to date. Parts left out go.
export function keyed(box, parts) {
  const old = new Map([...box.children].map((node) => [node.dataset.key, node]));
  const nodes = parts.filter(Boolean).map(({ key, make, show }) => {
    const node = old.get(String(key)) || make();
    node.dataset.key = key;
    old.delete(String(key));
    show?.(node);
    return node;
  });
  for (const node of old.values()) {
    for (const input of node.querySelectorAll("input")) input.gone = true; // what is typed in it goes with it (entry)
    node.remove();
    for (const note of node.querySelectorAll(".field-note")) note.left();
  }
  nodes.forEach((node, i) => { if (box.children[i] !== node) box.insertBefore(node, box.children[i] || null); });
}

// fieldNote is the one line under a group of fields that says what was not taken and why, for the last of
// them refused; away is told of it when the fields go with it (left), and of what is refused after that.
export function fieldNote(away = () => {}) {
  const refused = new Map(), node = el("p", { className: "field-note", role: "alert", hidden: true });
  // A field that is not in the group any more has nothing to say.
  node.show = () => {
    node.textContent = [...refused].filter(([field]) => field.isConnected).at(-1)?.[1] || "";
    node.hidden = !node.textContent;
  };
  node.left = () => { if (!node.hidden) away(node.textContent); };
  node.say = (field, message) => {
    if (message && !field.isConnected) away(message);
    if (refused.get(field) !== message) refused.delete(field);
    if (message) refused.set(field, message);
    node.show();
  };
  return node;
}

// entry is what is typed in a field of text: the plan takes it, or it stays there with the reason. read(text) is what
// is asked for it: {value}, or {why} it cannot be; commit(value) asks the plan and answers with a promise of null, or of
// why not; say(why) shows the reason, "" for none. It is taken by Enter and when the field is left, given up by Escape.
// What the plan has already is asked for again only if it can come to something else (again). Its show(text) is what the
// plan has, put in the field unless what is typed there waits or was refused; type(text) types in it, take() takes what
// is typed. A size with a live preview keeps its draft until confirmation. On refusal
// it restores the last accepted number and reports the reason through rejected; without that, what is typed stays with it.
// leaves: false is for one that is taken when it is asked for alone, by Enter or submit(), not when the field is left: what is
// typed waits there, its preview gone until the field has the keys again.
export function entry(input, { read, commit, say = () => {}, again = true, preview, rejected, leaves = true }) {
  // What the plan has, and what the text in the field is: the plan's, typed and not asked yet, asked, or refused, for
  // what it says or by the plan.
  let has = "", state = "plan", asked = 0, answered = 0, away = false, draft;
  const undraw = () => { draft?.clear(); draft = null; };
  const be = (next, why = "") => {
    if (next !== "typed") undraw();
    state = next;
    // Taken away, not left empty: an empty title would hide its field's.
    for (const [name, value] of [["title", why], ["aria-invalid", "true"]]) {
      if (why) input.setAttribute(name, value);
      else input.removeAttribute(name);
    }
    say(why);
  };
  const reset = () => { input.value = has; be("plan"); };
  const type = () => {
    if (!preview) return be("typed");
    undraw();
    const { value, why } = read(input.value);
    if (!why && !away && input.value !== String(has)) draft = preview(value);
    be("typed", why || draft?.why);
  };
  const refuse = (next, why) => {
    if (!rejected) return be(next, why);
    reset();
    rejected(why);
  };
  const take = async () => {
    if (state === "plan" || state === "asked") return;
    if (!again && asked === answered && input.value === String(has)) return reset(); // as the plan has it
    const { value, why } = read(input.value);
    if (why) return refuse("wrong", why);
    const turn = ++asked;
    be("asked");
    const answer = await commit(value);
    answered++;
    if (turn !== asked || state !== "asked") return; // something else has been typed since
    if (answer) refuse("refused", answer);
    else reset();
  };
  // A field taken out of the page (keyed) with something typed in it, losing the focus as it goes, asks nothing: what it was
  // of is not there.
  const taken = () => { if (state === "typed" && !input.gone) take(); };
  input.addEventListener("input", type);
  if (leaves) for (const type of ["change", "blur"]) input.addEventListener(type, taken);
  else {
    input.addEventListener("blur", () => { away = true; undraw(); });
    input.addEventListener("focus", () => { away = false; if (state === "typed") type(); });
  }
  input.addEventListener("keydown", (e) => {
    if (e.key === "Enter") take();
    else if (e.key === "Escape" && state !== "plan") {
      e.stopPropagation();
      reset();
      input.select();
    }
  });
  return {
    reset, take: taken, submit: take,
    type(text) { input.value = text; type(); },
    show(text) {
      has = text;
      if (state === "plan") reset();
      else if (state === "typed" && preview) type();
      else if (state === "wrong") be("wrong", read(input.value).why || "fits now: press Enter to set it");
    },
  };
}

// What a measure is typed in: how the field (text) and a sentence (after) name it, how many to the plan's own (metres,
// degrees), to how many places, the arrow keys' step.
const LENGTH = { text: "mm", after: " mm", per: 1000, places: 0, step: 10, whole: "whole millimetres" };
export const ANGLE = { text: "°", after: "°", per: 1, places: 1, step: 5, whole: "a tenth of a degree is as fine as it goes" };

// measure is a size in millimetres, or in another unit (entry): range is what the field takes now ([least, most] in metres),
// commit asks the plan for it. Its show(metres, off) is what the plan has; off is why the size cannot be set here; reset() gives up
// what is typed or refused in it, for a field that does not apply now. Its label and title
// may be functions, read again each time it is shown: of a size measured from what the plan says (Layout.corner).
export function measure({ label, name, title = "", range, commit, note, preview, rejected, unit = LENGTH }) {
  const now = (text) => (typeof text === "function" ? text() : text);
  const fine = 10 ** unit.places, shown = (v) => Math.round(v * unit.per * fine) / fine;
  const input = el("input", { type: "number", inputMode: unit.places ? "decimal" : "numeric", step: 1 / fine, name }), caption = el("span", { textContent: now(label) });
  const field = el("label", { className: "field", title: now(title) }, caption, el("span", { className: "measure", "data-unit": unit.text }, input));
  const bounds = () => { const [least, most] = range().map((v) => v * unit.per * fine); return [Math.ceil(least - 1e-6) / fine, Math.floor(most + 1e-6) / fine]; };
  const typed = entry(input, {
    read(text) {
      const [least, most] = bounds(), value = Number(text);
      if (text === "" || value < least || value > most) return { why: `from ${least} to ${most}${unit.after}` };
      return Math.abs(value * fine - Math.round(value * fine)) < 1e-6 ? { value: value / unit.per } : { why: unit.whole };
    },
    commit, preview, rejected, again: false, say: (why) => note.say(field, why && `${caption.textContent} ${input.value || "left empty"}: ${why[0].toLowerCase()}${why.slice(1)}`),
  });
  input.addEventListener("wheel", () => input.blur(), { passive: true });
  // The arrows go to the next whole centimetre (unit: step), the size taken once the key is let go.
  input.addEventListener("keydown", (e) => {
    const step = { ArrowUp: 1, ArrowDown: -1 }[e.key];
    if (!step) return;
    e.preventDefault();
    const [least, most] = bounds(), from = input.value / unit.step;
    typed.type(Math.min(Math.max(unit.step * (step > 0 ? Math.floor(from) + 1 : Math.ceil(from) - 1), least), most));
  });
  input.addEventListener("keyup", (e) => { if (e.key === "ArrowUp" || e.key === "ArrowDown") typed.take(); });
  field.show = (metres, off = "") => {
    const tip = off || now(title);
    caption.textContent = now(label);
    input.disabled = !!off;
    field.title = tip;
    input.setAttribute("aria-description", tip);
    [input.min, input.max] = bounds();
    typed.show(shown(metres));
    if (off) typed.reset();
  };
  field.reset = typed.reset;
  return field;
}

// lengths is a field for one length or several at once, in whole millimetres, spaces or commas between them, and the button
// that asks for them: Enter does too, leaving the field does not. commit gets them in metres, none for the button alone,
// pressed with nothing typed (placeholder says what that comes to), and answers as measure's; preview shows what is typed so far.
// Its show(placeholder, off) brings it to the plan; off is why there is nothing to ask for here.
export function lengths({ label, title, name, button, note, commit, preview }) {
  const input = el("input", { type: "text", name, autocomplete: "off", spellcheck: false }), caption = el("span");
  const field = el("label", { className: "field" }, caption, el("span", { className: "measure", "data-unit": LENGTH.text }, input));
  const typed = entry(input, {
    read(text) {
      const parts = text.split(/[\s,;]+/).filter(Boolean);
      return parts.length && parts.every((part) => /^\d+$/.test(part)) ? { value: parts.map((part) => part / LENGTH.per) } : { why: `One distance or several, in ${LENGTH.whole}: 1200, 2000` };
    },
    commit, preview, again: false, leaves: false, say: (why) => note.say(field, why),
  });
  let waits = false; // the button alone asks once, until that is answered
  const ask = el("button", { type: "button", className: "secondary", textContent: button, onclick: async () => {
    if (input.value) return typed.submit();
    if (waits) return;
    waits = true;
    try { note.say(field, await commit([]) || ""); } finally { waits = false; }
  } });
  const node = el("div", { className: "asked" }, field, ask);
  node.show = (placeholder, off = "") => {
    caption.textContent = label();
    for (const part of [input, ask]) Object.assign(part, { disabled: !!off, title: off || title() });
    input.placeholder = placeholder;
    typed.show("");
    if (off) typed.reset();
  };
  return node;
}

// group makes the buttons of a box a set one is chosen from (tabs, radios): the arrow keys go from one to the next,
// and Tab stops at the chosen one only. Its show(value) marks that one, the one whose data of the key says so, with an
// ARIA state. Clicked with the pointer, a button does not keep the keys: they are for what is selected in the room.
export function group(box, state, key = "value") {
  const buttons = () => [...box.querySelectorAll("button")];
  box.addEventListener("keydown", (e) => {
    const step = { ArrowLeft: -1, ArrowUp: -1, ArrowRight: 1, ArrowDown: 1 }[e.key], all = buttons().filter((b) => !b.disabled), i = all.indexOf(e.target);
    if (!step || i < 0) return;
    e.preventDefault();
    e.stopPropagation();
    all[(i + step + all.length) % all.length].focus();
  });
  box.addEventListener("click", (e) => { if (e.detail) e.target.closest("button")?.blur(); });
  return { show(value) {
    const all = buttons(), chosen = all.find((b) => b.dataset[key] === value) || all[0];
    for (const button of all) {
      button.setAttribute(state, String(button.dataset[key] === value));
      button.tabIndex = button === chosen ? 0 : -1;
    }
  } };
}

// seg is a choice of one of a few, all in view: options are {value, name, title, icon (what is in the button, the name
// when there is none)}. Its show(value, off) marks the one the plan has; off is why none can be chosen here, or
// {value: why} for those that cannot. Its label is its name, for a heading shown over it as well.
export function seg({ label, options, pick, className = "" }) {
  const node = Object.assign(el("div", { className: `seg ${className}`, role: "group", "aria-label": label }), { label });
  const buttons = options.map(({ value, name, title = name, icon }) => {
    const button = el("button", { type: "button", "aria-label": title, "data-value": value, onclick: () => pick(value) }, icon || name);
    return { value: String(value), title, button };
  });
  node.append(...buttons.map(({ button }) => button));
  node.show = (has, off = "") => {
    for (const { value, title, button } of buttons) {
      const why = typeof off === "string" ? off : off[value] || "";
      button.disabled = !!why;
      button.title = why || title;
      button.setAttribute("aria-pressed", String(value === String(has)));
    }
  };
  return node;
}

// check is a box to tick, with its label: pick(ticked) asks the plan for it and answers with a promise, the box then
// showing what the plan has. Its show(ticked, off) is what the plan has; off is why it cannot be changed here.
export function check({ label, title, pick }) {
  const input = el("input", { type: "checkbox" }), node = el("label", { className: "check", title }, input, label);
  let has = false;
  input.addEventListener("change", async () => {
    await pick(input.checked);
    input.checked = has;
  });
  node.show = (ticked, off = "") => {
    input.checked = has = ticked;
    input.disabled = !!off;
    node.classList.toggle("off", !!off);
    node.title = off || title;
  };
  return node;
}

// choice is a list to choose one from: options are {value, name}. Its show(options, value) is what there is
// to choose now and the one the plan has; pick asks the plan for another and answers with a promise: the list
// then shows what the plan has, the one picked or not. Its label is its name, for a heading shown over it as well.
export function choice({ label, pick }) {
  const node = Object.assign(el("select", { className: "input", title: label, "aria-label": label }), { label });
  let listed = "", has = "";
  node.addEventListener("change", async () => {
    await pick(node.value);
    node.value = has;
  });
  node.show = (options, value) => {
    const list = JSON.stringify(options);
    if (list !== listed) node.replaceChildren(...options.map((o) => el("option", { value: o.value, textContent: o.name })));
    listed = list;
    node.value = has = String(value);
  };
  return node;
}
