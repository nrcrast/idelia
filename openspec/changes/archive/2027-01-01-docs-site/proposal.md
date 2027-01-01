# Documentation that looks like idelia

## Why

The documentation uses a stock theme, has no picture of idelia, and idelia doesn't mention it. It also loads a script
from another site, at the same address where the web player keeps its key.

## What Changes

- The site looks and works like idelia: numbered tabs, panels, a row of keys, idelia's default colours.
- Pictures of real screens, made from the program with an invented library, and three short recordings.
- Nothing is loaded from other sites.
- The help screen and the first-run setup lead to the documentation.

## Capabilities

### New Capabilities

- `documentation`: how the site can be read, what it may load, and how idelia leads to it.

### Modified Capabilities

None.

## Impact

- `docs/`, `.github/`, `Makefile`, `README.md`; `internal/ui` for the links; `internal/demo` and `tools/` for the pictures.
- The pages stay plain Markdown, as another site takes them over.
