// Lays pictures over the terminal, where idelia has left room for them:
// non-breaking spaces in a colour that is the picture's number. Where other text is in front, such
// as a menu, the picture has a hole.
export class Pictures {
  #term;
  #all = new Map(); // by number: { img, url, w, h, box }

  constructor(term) {
    this.#term = term;
    term.onRender(() => this.#place());
  }

  async add(id, file) {
    const img = new Image();
    const url = URL.createObjectURL(new Blob([file]));
    this.#all.set(id, { img, url, w: 0, h: 0, box: null });
    img.className = "picture";
    img.alt = "";
    img.src = url;
    try {
      await img.decode();
    } catch (e) {
      this.forget(id);
      throw e;
    }
    if (!this.#all.has(id)) return; // forgotten meanwhile
    img.hidden = true;
    this.#term.element.querySelector(".xterm-screen").append(img);
  }

  size(id, w, h) {
    const p = this.#all.get(id);
    if (p) Object.assign(p, { w, h, box: null });
  }

  forget(id) {
    const p = this.#all.get(id);
    if (!p) return;
    this.#all.delete(id);
    p.img.remove();
    URL.revokeObjectURL(p.url);
  }

  clear() {
    for (const id of [...this.#all.keys()]) this.forget(id);
  }

  #place() {
    if (!this.#all.size) return;
    const { cols, rows, buffer } = this.#term;
    const runs = new Map(); // by number: [column, row, length]
    const cell = buffer.active.getNullCell();
    for (let y = 0; y < rows; y++) {
      const line = buffer.active.getLine(buffer.active.viewportY + y);
      for (let x = 0, last; line && x < cols; x++) {
        const c = line.getCell(x, cell);
        const id = c?.isFgRGB() && c.getChars().trim() === "" ? c.getFgColor() : 0;
        if (!this.#all.has(id)) {
          last = undefined;
        } else if (last?.id === id) {
          last.run[2]++;
        } else {
          last = { id, run: [x, y, 1] };
          if (!runs.has(id)) runs.set(id, []);
          runs.get(id).push(last.run);
        }
      }
    }
    const screen = this.#term.element.querySelector(".xterm-screen").getBoundingClientRect();
    const cw = screen.width / cols;
    const ch = screen.height / rows;
    for (const [id, p] of this.#all) {
      const mine = runs.get(id);
      p.img.hidden = !mine;
      if (!mine) continue;
      const whole = mine.length === p.h && mine.every((r) => r[2] === p.w);
      if (whole || !p.box) {
        p.box = [Math.min(...mine.map((r) => r[0])), Math.min(...mine.map((r) => r[1]))];
      }
      const [left, top] = p.box;
      Object.assign(p.img.style, {
        left: left * cw + "px",
        top: top * ch + "px",
        width: p.w * cw + "px",
        height: p.h * ch + "px",
        clipPath: whole
          ? "none"
          : `path("${mine.map(([x, y, n]) => `M${(x - left) * cw} ${(y - top) * ch}h${n * cw}v${ch}h${-n * cw}z`).join("")}")`,
      });
    }
  }
}
