#!/usr/bin/env python3
"""Checks the built site: every link in the docs leads somewhere, and the docs load nothing from elsewhere.

Usage: check-site.py SITE, where SITE has the docs in /docs.
"""
import re
import sys
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import unquote, urljoin, urlsplit

site = Path(sys.argv[1]).resolve()
LOADS = {("script", "src"), ("img", "src"), ("source", "src"), ("video", "src"), ("video", "poster"), ("iframe", "src"),
         ("object", "data"), ("embed", "src"), ("audio", "src"), ("image", "href"), ("use", "href")}


class Page(HTMLParser):
    def __init__(self, text):
        super().__init__()
        self.ids, self.links, self.loads, self.policy = set(), [], [], False
        self.feed(text)

    def handle_starttag(self, tag, attrs):
        a = dict(attrs)
        if a.get("id"):
            self.ids.add(a["id"])
        if a.get("http-equiv", "").lower() == "content-security-policy":
            self.policy = True
        if tag == "a" and a.get("href"):
            self.links.append(a["href"])
        if tag == "link" and a.get("rel") != "canonical":
            self.loads.append(a.get("href", ""))
        self.loads += [a[k] for t, k in LOADS if t == tag and a.get(k)]


def file_of(path):
    """The file that GitHub Pages serves for a path, or None."""
    at = site / unquote(path).lstrip("/")
    for f in (at, at.with_name(at.name + ".html"), at / "index.html"):
        if f.is_file() and site in f.resolve().parents:
            return f
    return None


problems = []
files = sorted((site / "docs").rglob("*.html"))
pages = {f: Page(f.read_text(encoding="utf-8")) for f in files}
for f, page in pages.items():
    name = f.relative_to(site).as_posix()
    base = "https://site/" + name.removesuffix("index.html")
    if page.loads and not page.policy:
        problems.append(f"{name}: has no content security policy")
    for kind, targets in (("link", page.links), ("loads", page.loads)):
        for target in targets:
            to = urlsplit(urljoin(base, target))
            if to.scheme not in ("http", "https"):
                continue
            if to.netloc != "site":
                if kind == "loads":
                    problems.append(f"{name}: loads {target} from another site")
                continue
            found = file_of(to.path)
            if not found:
                problems.append(f"{name}: {target} doesn't exist")
            elif to.fragment and found in pages and unquote(to.fragment) not in pages[found].ids:
                problems.append(f"{name}: {target} has no such heading")
for f in sorted((site / "docs").rglob("*")):
    if f.suffix in (".css", ".svg"):
        text = f.read_text(encoding="utf-8")
        for m in re.findall(r"""(?:url\(\s*["']?|@import\s+["']|href=["'])(https?:[^"')\s]+|//[^"')\s]+)""", text):
            problems.append(f"{f.relative_to(site)}: loads {m} from another site")
if len(files) < 5:
    problems.append("the docs aren't there")
print("\n".join(problems) or f"{len(files)} pages are fine")
sys.exit(bool(problems))
