// Connects xterm.js with idelia, which runs as WebAssembly.
//
// idelia sets idelia.input, idelia.resize and idelia.wake, and calls
// idelia.write and idelia.ended.
import { Terminal } from "./vendor/xterm.mjs";
import { FitAddon } from "./vendor/addon-fit.mjs";
import { WebglAddon } from "./vendor/addon-webgl.mjs";
import { Pictures } from "./pictures.js";

const note = document.getElementById("note");

// Not every host can forbid other sites to show this page as a part of theirs.
if (window.top !== window) {
  note.textContent = "Open idelia in a tab of its own.";
  throw new Error("idelia doesn't run inside another page");
}

const term = new Terminal({
  fontFamily: '"Cascadia Mono", Menlo, Consolas, "DejaVu Sans Mono", monospace',
  fontSize: 15,
  scrollback: 0,
  convertEol: true, // as Bubble Tea expects where there is no real terminal
  theme: { background: "#101014", foreground: "#c8c8d0" },
});
const fit = new FitAddon();
term.loadAddon(fit);
term.open(document.getElementById("terminal"));
try {
  const gl = new WebglAddon();
  gl.onContextLoss(() => gl.dispose());
  term.loadAddon(gl);
} catch {
  // Without WebGL, xterm.js draws with the page's own elements.
}
fit.fit();

const pictures = new Pictures(term);

globalThis.idelia = {
  picture: (id, file) => pictures.add(id, file),
  pictureSize: (id, w, h) => pictures.size(id, w, h),
  forget: (id) => pictures.forget(id),
  cols: term.cols,
  rows: term.rows,
  term,
  write: (bytes) => term.write(bytes),
  ended(why) {
    note.textContent = (why || "idelia has ended.") + " Press a key to start it again.";
    pictures.clear();
    term.dispose();
    addEventListener("keydown", () => location.reload());
  },
};

// Sound may only begin with a key or a click.
for (const kind of ["keydown", "pointerdown"]) {
  addEventListener(kind, () => idelia.wake?.(), { capture: true });
}
term.onData((text) => idelia.input?.(text));
term.onBinary((text) => idelia.input?.(text));
term.onResize(({ cols, rows }) => {
  idelia.cols = cols;
  idelia.rows = rows;
  idelia.resize?.(cols, rows);
});
new ResizeObserver(() => fit.fit()).observe(document.getElementById("terminal"));

try {
  const go = new Go();
  const { instance } = await WebAssembly.instantiateStreaming(fetch("idelia.wasm"), go.importObject);
  note.textContent = "";
  term.focus();
  await go.run(instance);
} catch (e) {
  console.error(e);
  idelia.ended("idelia can't run in this browser: " + e.message + ".");
}
