// Keys, search, copying and diagrams. Without this script the pages are still complete.
(() => {
  const own = document.currentScript;
  const root = document.documentElement;
  root.classList.add("js");
  const $ = (s, from = document) => from.querySelector(s);
  const all = (s, from = document) => [...from.querySelectorAll(s)];
  const make = (name, props = {}) => Object.assign(document.createElement(name), props);
  const search = $("#_search"), help = $("#_keys"), field = $("input", search), list = $("#_found"), note = $("p", search);

  // Tables may be wider than the text, and code gets a title and a button.
  for (const t of all("article table")) {
    const box = make("div", { className: "table", tabIndex: 0 });
    t.replaceWith(box);
    box.append(t);
  }
  for (const box of all("article div.highlighter-rouge")) {
    const lang = (box.className.match(/language-(\w+)/) || [])[1];
    if (lang === "mermaid") continue;
    if (lang && lang !== "plaintext") box.append(make("span", { className: "title", textContent: lang }));
    const b = make("button", { type: "button", className: "copy", textContent: "copy" });
    b.onclick = async () => {
      try {
        await navigator.clipboard.writeText($("code", box).textContent.trimEnd());
        b.textContent = "copied";
      } catch {
        b.textContent = "not possible here";
      }
      setTimeout(() => (b.textContent = "copy"), 1500);
    };
    box.append(b);
  }

  // Where the reader is.
  const place = $(".place"), heads = all("article h2[id]"), links = all(".side .contents a");
  let due = false;
  const where = () => {
    due = false;
    const most = root.scrollHeight - innerHeight;
    place.textContent = most < 40 ? "" : scrollY < 5 ? "top" : scrollY > most - 5 ? "end" : Math.round((100 * scrollY) / most) + "%";
    let at = heads.findLastIndex((h) => h.getBoundingClientRect().top < innerHeight / 3);
    if (most >= 40 && scrollY > most - 5) at = heads.length - 1;
    links.forEach((a, i) => {
      if (i !== at) a.removeAttribute("aria-current");
      else if (!a.hasAttribute("aria-current")) {
        a.setAttribute("aria-current", "true");
        const box = a.closest(".pages");
        if (a.offsetTop < box.scrollTop || a.offsetTop > box.scrollTop + box.clientHeight - 30) box.scrollTop = a.offsetTop - box.clientHeight / 2;
      }
    });
  };
  addEventListener("scroll", () => due || ((due = true), requestAnimationFrame(where)), { passive: true });
  addEventListener("resize", where);
  where();
  $(".tabs [aria-current]")?.scrollIntoView({ block: "nearest", inline: "center" });

  // Search reads all pages once.
  let pages;
  const read = () =>
    (pages ??= Promise.all(
      [...new Set(all(".tabs a, .side .pages > li > a, .next a").map((a) => a.href))].map(async (href) => {
        const more = (doc) => all(".side .pages > li > a", doc).map((a) => new URL(a.getAttribute("href"), href).href);
        const get = async (at) => new DOMParser().parseFromString(await (await fetch(at)).text(), "text/html");
        const doc = await get(href);
        return [[href, doc], ...(await Promise.all(more(doc).map(async (at) => [at, at === href ? doc : await get(at)])))];
      }),
    ).then((found) => {
      const out = [];
      for (const [href, doc] of new Map(found.flat())) {
        const title = $(".frame .title", doc).textContent;
        let part = { href, title, head: "", text: "" };
        out.push(part);
        for (const x of $("article", doc).children) {
          if (/^H[23]$/.test(x.tagName)) out.push((part = { href: href + "#" + x.id, title, head: x.textContent, text: "" }));
          else if (!x.matches("h1") && !x.querySelector(".language-mermaid")) part.text += " " + x.textContent.replace(/\s+/g, " ").trim();
        }
      }
      return out;
    }));
  const marked = (text, words) => {
    const out = make("span");
    const re = new RegExp("(" + words.map((w) => w.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")).join("|") + ")", "gi");
    text.split(re).forEach((x, i) => out.append(i % 2 ? make("mark", { textContent: x }) : x));
    return out;
  };
  let chosen = 0;
  const choose = (i) => {
    const rows = all("a", list);
    chosen = Math.max(0, Math.min(i, rows.length - 1));
    rows.forEach((a, j) => a.setAttribute("aria-selected", j === chosen));
    if (rows[chosen]) field.setAttribute("aria-activedescendant", rows[chosen].id);
    else field.removeAttribute("aria-activedescendant");
    rows[chosen]?.scrollIntoView({ block: "nearest" });
  };
  const find = async () => {
    const typed = field.value;
    const words = typed.toLowerCase().split(/\s+/).filter(Boolean);
    let parts;
    try {
      parts = await read();
    } catch {
      pages = undefined;
      note.textContent = "The pages can't be read now.";
      return;
    }
    if (typed !== field.value) return;
    const hits = [];
    if (words.length) {
      for (const p of parts) {
        const head = (p.head || p.title).toLowerCase(), text = p.text.toLowerCase();
        if (!words.every((w) => head.includes(w) || text.includes(w) || p.title.toLowerCase().includes(w))) continue;
        if (!words.some((w) => head.includes(w) || text.includes(w))) continue;
        const count = (where) => words.filter((w) => where.includes(w)).length;
        hits.push([count(head) * 10 + (p.head ? count(p.title.toLowerCase()) * 5 : 0) + count(text), p]);
      }
    }
    hits.sort((a, b) => b[0] - a[0]);
    list.replaceChildren(
      ...hits.slice(0, 30).map(([, p], i) => {
        const a = make("a", { href: p.href, id: "_hit" + i, tabIndex: -1 });
        a.setAttribute("role", "option");
        const at = Math.max(0, Math.min(...words.map((w) => p.text.toLowerCase().indexOf(w)).filter((n) => n >= 0), p.text.length) - 20);
        const small = make("small");
        small.append(marked(p.text.slice(at, at + 90), words));
        a.append(marked(p.head ? p.title + " › " + p.head : p.title, words), small);
        const li = make("li");
        li.setAttribute("role", "none");
        li.append(a);
        return li;
      }),
    );
    note.textContent = !words.length ? "" : hits.length ? "↑↓ choose   enter open   esc back" : "Nothing found.";
    choose(0);
  };
  field.addEventListener("input", find);
  list.addEventListener("click", () => search.close()); // also for a place on this page
  search.addEventListener("keydown", (e) => {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      e.preventDefault();
      choose(chosen + (e.key === "ArrowDown" ? 1 : -1));
    } else if (e.key === "Escape" && !e.isComposing) {
      e.preventDefault(); // otherwise it only clears the field
      search.close();
    } else if (e.key === "Enter" && !e.isComposing) {
      e.preventDefault();
      all("a", list)[chosen]?.click();
    }
  });
  for (const d of [search, help]) d.addEventListener("click", (e) => e.target === d && d.close());

  const go = {
    search: () => {
      search.showModal();
      field.select();
      find();
    },
    help: () => help.showModal(),
  };
  for (const b of all("[data-do]")) b.onclick = go[b.dataset.do];

  addEventListener("keydown", (e) => {
    if (e.ctrlKey || e.altKey || e.metaKey || e.isComposing || e.defaultPrevented) return;
    if (e.target.closest?.("input, textarea, select, [contenteditable]")) return;
    if ($("dialog[open]")) return;
    const line = 24 * 3;
    const act = {
      "/": go.search,
      "?": go.help,
      j: () => scrollBy({ top: line, behavior: "instant" }),
      k: () => scrollBy({ top: -line, behavior: "instant" }),
      g: () => scrollTo({ top: 0, behavior: "instant" }),
      G: () => scrollTo({ top: root.scrollHeight, behavior: "instant" }),
    }[e.key];
    const link = /^[1-9w]$/.test(e.key) && $(`[data-key="${e.key}"]`);
    if (!act && !link) return;
    e.preventDefault();
    act ? act() : link.click();
  });

  // Diagrams
  const drawings = [...new Set(all("article .language-mermaid").map((x) => x.closest("article > *")))]
    .map((box) => ({ box, source: box.textContent }));
  if (!drawings.length) return;
  const light = matchMedia("(prefers-color-scheme: light)");
  let round = 0;
  const draw = async () => {
    const mine = ++round;
    const c = (name) => getComputedStyle(root).getPropertyValue("--" + name).trim();
    mermaid.initialize({
      startOnLoad: false, securityLevel: "strict", theme: "base", class: { hideEmptyMembersBox: true, nodeSpacing: 24, rankSpacing: 36 },
      sequence: { width: 110, actorMargin: 20, wrap: true },
      flowchart: { nodeSpacing: 24, rankSpacing: 36, padding: 10 },
      fontFamily: getComputedStyle(document.body).fontFamily,
      themeVariables: {
        darkMode: !light.matches, fontSize: "14px", background: c("bg"), primaryColor: c("raised"), primaryTextColor: c("fg"),
        primaryBorderColor: c("focus"), secondaryColor: c("raised"), tertiaryColor: c("bg"), tertiaryBorderColor: c("border"), tertiaryTextColor: c("muted"),
        lineColor: c("muted"), textColor: c("fg"), clusterBkg: c("bg"), clusterBorder: c("border"), titleColor: c("accent"), edgeLabelBackground: c("bg"),
        actorBkg: c("raised"), actorBorder: c("focus"), actorTextColor: c("fg"), actorLineColor: c("border"), signalColor: c("muted"), signalTextColor: c("fg"),
        labelBoxBkgColor: c("raised"), labelBoxBorderColor: c("accent"), labelTextColor: c("fg"), loopTextColor: c("fg"),
        noteBkgColor: c("raised"), noteBorderColor: c("warning"), noteTextColor: c("fg"), classText: c("fg"),
      },
    });
    for (const [i, d] of drawings.entries()) {
      try {
        const { svg } = await mermaid.render(`d${mine}-${i}`, d.source);
        if (mine !== round) return;
        const out = make("div", { className: "diagram", tabIndex: 0, innerHTML: svg });
        // A wide diagram shrinks a little. After that it scrolls, so that its text stays readable.
        const pic = $("svg", out), width = pic.viewBox.baseVal.width;
        pic.style.cssText = `width: ${width}px; max-width: max(100%, ${Math.round(width * 0.78)}px)`;
        d.box.replaceWith(out);
        d.box = out;
      } catch (e) {
        console.error(e); // its text stays
      }
    }
    where();
    if (location.hash && mine === 1) document.getElementById(location.hash.slice(1))?.scrollIntoView({ behavior: "instant" });
  };
  const script = make("script", { src: own.dataset.mermaid, onload: draw });
  document.head.append(script);
  light.addEventListener("change", () => window.mermaid && draw());
})();
