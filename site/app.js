// Fills the downloads page from the repository's releases, read from the GitHub API in the browser so
// that a new release shows without publishing the page again: one card per system for the newest
// release, its sizes and checksums, and the recent releases. When the API cannot be reached (or its
// hourly limit for this visitor is used up) the page keeps its links to the releases on GitHub.

const SYSTEMS = {
  macos: { name: "macOS", order: 0 },
  windows: { name: "Windows", order: 1 },
  linux: { name: "Linux", order: 2 },
};
const ARCHES = { universal: "Apple Silicon and Intel", amd64: "x64", arm64: "ARM64" };
// An archive's name says what it is for: magicrooms-<tag>-<system>-<arch>.zip
const ARCHIVE = /-(macos|windows|linux)-(universal|amd64|arm64)\.zip$/;

const $ = (id) => document.getElementById(id);
// The repository whose releases the page lists.
const REPO = document.body.dataset.repo;

function el(tag, props = {}, ...children) {
  const node = document.createElement(tag);
  Object.assign(node, props);
  for (const child of children.flat()) if (child != null) node.append(child);
  return node;
}

function size(bytes) {
  return bytes >= 1048576 ? `${(bytes / 1048576).toFixed(1)} MB` : `${Math.round(bytes / 1024)} KB`;
}

function day(iso) {
  return new Date(iso).toLocaleDateString("en-GB", { day: "numeric", month: "short", year: "numeric" });
}

// thisSystem is the system the page is opened on, as the archives name it; null when it cannot tell.
function thisSystem() {
  const platform = (navigator.userAgentData?.platform || navigator.platform || navigator.userAgent).toLowerCase();
  if (platform.includes("mac")) return "macos";
  if (platform.includes("win")) return "windows";
  if (platform.includes("linux") && !/android/.test(navigator.userAgent.toLowerCase())) return "linux";
  return null;
}

function archives(release) {
  return release.assets
    .map((asset) => ({ ...asset, match: ARCHIVE.exec(asset.name) }))
    .filter((asset) => asset.match)
    .map((asset) => ({ ...asset, system: asset.match[1], arch: asset.match[2] }))
    .sort((a, b) => SYSTEMS[a.system].order - SYSTEMS[b.system].order || (a.arch === "arm64") - (b.arch === "arm64"));
}

// renderDownloads shows one card per system: its main archive (universal on macOS, x64 elsewhere) as the
// button, an ARM64 one as a link under it; the card of this computer's system first and marked.
function renderDownloads(release, mine) {
  const files = archives(release);
  if (!files.length) return;
  $("releaseLine").replaceChildren(
    el("strong", { textContent: release.tag }), ` · ${day(release.published)} · `,
    el("a", { href: release.url, textContent: "release notes" }),
    ". Unpack the zip and start ", el("code", { textContent: "magicrooms" }), "; keep the ", el("code", { textContent: "catalog" }), " folder next to it.",
  );
  const systems = [...new Set(files.map((f) => f.system))].sort((a, b) => (b === mine) - (a === mine) || SYSTEMS[a].order - SYSTEMS[b].order);
  let preferred = null;
  $("downloads").replaceChildren(...systems.map((system) => {
    const own = files.filter((f) => f.system === system);
    const main = own.find((f) => f.arch !== "arm64") || own[0];
    const here = system === mine;
    if (here) preferred = main;
    return el("li", { className: "download" + (here ? " here" : "") },
      el("div", { className: "os" }, el("strong", { textContent: SYSTEMS[system].name }), here ? el("span", { className: "yours", textContent: "This computer" }) : null),
      el("span", { className: "arch", textContent: ARCHES[main.arch] }),
      el("a", { className: "button", href: main.url, textContent: "Download" }),
      el("span", { className: "size", textContent: `zip · ${size(main.size)}` }),
      own.filter((f) => f !== main).map((f) => el("span", { className: "alt" },
        el("a", { href: f.url, textContent: `${ARCHES[f.arch]} version` }), el("span", { className: "size", textContent: size(f.size) }))),
      own.some((f) => f.sha256) ? el("details", {}, el("summary", { textContent: "SHA-256" }),
        own.filter((f) => f.sha256).map((f) => el("code", { className: "hash", textContent: own.length > 1 ? `${ARCHES[f.arch]}: ${f.sha256}` : f.sha256 }))) : null,
    );
  }));
  if (preferred) {
    const button = $("primaryDownload");
    button.href = preferred.url;
    button.textContent = `Download for ${SYSTEMS[preferred.system].name}`;
    $("primaryMeta").textContent = `${release.tag} · ${size(preferred.size)} · ${ARCHES[preferred.arch]}`;
    $("otherSystems").hidden = false;
  }
}

function renderHistory(releases) {
  if (!releases.length) return;
  $("history").replaceChildren(...releases.map((release) => el("li", {},
    el("a", { className: "tag", href: release.url, textContent: release.tag }),
    el("span", { className: "when", textContent: day(release.published) + (release.prerelease ? " · pre-release" : "") }),
    el("span", { className: "files" }, archives(release).flatMap((file, i) => [
      i ? " · " : null,
      el("a", { href: file.url, textContent: `${SYSTEMS[file.system].name} ${ARCHES[file.arch]}` }),
    ])),
  )));
}

async function load() {
  let list;
  try {
    const response = await fetch(`https://api.github.com/repos/${REPO}/releases?per_page=10`, { headers: { Accept: "application/vnd.github+json" } });
    if (!response.ok) return;
    list = await response.json();
  } catch {
    return;
  }
  const releases = list.filter((r) => !r.draft && r.assets?.length).map((r) => ({
    tag: r.tag_name, published: r.published_at, url: r.html_url, prerelease: r.prerelease,
    assets: r.assets.map((a) => ({ name: a.name, size: a.size, url: a.browser_download_url, sha256: (a.digest || "").replace(/^sha256:/, "") })),
  }));
  const newest = releases.find((r) => !r.prerelease) || releases[0];
  if (newest) renderDownloads(newest, thisSystem());
  renderHistory(releases);
}

function wireViewer() {
  const viewer = $("viewer");
  const image = viewer.querySelector("img");
  for (const button of document.querySelectorAll(".shot")) {
    button.addEventListener("click", () => {
      image.src = button.dataset.full;
      image.alt = button.querySelector("img").alt;
      viewer.showModal();
    });
  }
  viewer.addEventListener("click", (e) => { if (e.target === viewer || e.target === image) viewer.close(); });
}

wireViewer();
load();
