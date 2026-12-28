// Files pasted with Cmd+V (screenshots, copied images) and thumbnails for them.
import { el, toast } from "./ui.js";
import { openImage } from "./image-viewer.js";
import { api } from "./api.js";

const MAX_SIZE = 50 << 20; // as for upload

// uniqueName: pasted images often come with the generic name "image.png"; they get "screenshot-HHMMSSmmm.<ext>",
// so that two pastes in a row do not look like the same file
function uniqueName(f) {
  const generic = f.type.startsWith("image/") && (!f.name || /^image\.\w+$/.test(f.name));
  if (!generic) return f;
  const ext = { "image/jpeg": "jpg", "image/gif": "gif", "image/webp": "webp" }[f.type] || "png";
  const d = new Date();
  const t = d.toTimeString().slice(0, 8).replaceAll(":", "") + String(d.getMilliseconds()).padStart(3, "0");
  return new File([f], `screenshot-${t}.${ext}`, { type: f.type });
}

// fromSystem: Firefox gives the page only the first file copied from Finder / Explorer. The server (local) reads
// the system clipboard; if there are more files there and among them is the one received from the browser, they are taken
// from there. null = the browser's files stay (screenshot, same list, error).
async function fromSystem(browserFiles) {
  let list;
  try {
    list = (await api("/api/clipboard/files", { method: "POST" })).files || [];
  } catch { return null; }
  if (list.length <= browserFiles.length || !list.some((f) => f.name === browserFiles[0].name)) return null;
  const big = list.filter((f) => f.tooBig || f.size > MAX_SIZE);
  if (big.length) toast(`Skipped ${big.map((f) => f.name).join(", ")}: over 50 MB`);
  try {
    return await Promise.all(list.filter((f) => !big.includes(f)).map(async (f) => {
      const res = await fetch("/api/clipboard/file", {
        method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ path: f.path }),
      });
      if (!res.ok) throw new Error(res.statusText);
      const blob = await res.blob();
      return new File([blob], f.name, { type: blob.type === "application/octet-stream" ? "" : blob.type });
    }));
  } catch { return null; }
}

// onPasteFiles: on a paste with files on node it calls onFiles(list). If there is also text (e.g. copied from Word),
// the text is pasted normally and the files are added anyway. Without files: the ordinary paste, untouched.
export function onPasteFiles(node, onFiles) {
  node.addEventListener("paste", async (e) => {
    const files = Array.from(e.clipboardData?.files || []);
    if (!files.length) return;
    if (!e.clipboardData.getData("text/plain")) e.preventDefault();
    const all = await fromSystem(files);
    onFiles(all || files.map(uniqueName));
  });
}

// thumbnails: one blob URL per file, released with releaseThumb when the file leaves the list
const thumbs = new WeakMap();

// fileThumb: small <img> for an image, null for the rest
export function fileThumb(f) {
  if (!f.type.startsWith("image/")) return null;
  let url = thumbs.get(f);
  if (!url) { url = URL.createObjectURL(f); thumbs.set(f, url); }
  return el("img", { class: "file-thumb", src: url, alt: "" });
}

// openPicture: a picture not sent yet, big, with the others beside it
export function openPicture(files, f) {
  const list = files.filter((x) => x.type.startsWith("image/"));
  openImage(list.map((x) => ({ src: fileThumb(x).src, name: "" })), list.indexOf(f));
}

// pendingFiles: what the next message carries, above its field: a picture as a tile (a click makes it big), another file by
// its name. onRemove(f): × was pressed.
export function pendingFiles(files, onRemove) {
  let n = 0;
  return files.map((f) => {
    const img = fileThumb(f), what = img ? `picture ${++n}` : f.name;
    const x = el("button", { type: "button", class: img ? "pic-x" : null, title: "Remove", "aria-label": `Remove ${what}`,
      onclick: () => { releaseThumb(f); onRemove(f); } }, "\u00d7");
    return img ? el("span", { class: "pic" }, el("button", { type: "button", class: "pic-open", title: "See it", "aria-label": `See ${what}`,
      onclick: () => openPicture(files, f) }, img), x) : el("span", { class: "chip" }, f.name, x);
  });
}

export function releaseThumb(f) {
  const url = thumbs.get(f);
  if (url) { URL.revokeObjectURL(url); thumbs.delete(f); }
}

// dropZone: files dragged over the node; the counter accounts for dragenter/dragleave on children
export function dropZone(node, onFiles) {
  const hasFiles = (e) => Array.from(e.dataTransfer?.types || []).includes("Files");
  let depth = 0;
  node.addEventListener("dragenter", (e) => { if (hasFiles(e)) { depth++; node.classList.add("dropping"); } });
  node.addEventListener("dragover", (e) => { if (hasFiles(e)) e.preventDefault(); });
  node.addEventListener("dragleave", () => { if (--depth <= 0) { depth = 0; node.classList.remove("dropping"); } });
  node.addEventListener("drop", (e) => {
    depth = 0;
    node.classList.remove("dropping");
    if (!hasFiles(e)) return;
    e.preventDefault();
    e.stopPropagation();
    onFiles(e.dataTransfer.files);
  });
}
