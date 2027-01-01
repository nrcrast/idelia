# Design

## Decisions

**Jekyll stays, the theme goes.** One layout, one stylesheet, one script, without a framework. The pages are plain
Markdown with ordinary images and Mermaid blocks, because the user's home site converts them, too.

**The site loads only from itself.** It shares its origin with the web player, so any script on it could read the
player's key. A content security policy enforces this. Mermaid is fetched with a checksum when the site is built.

**Borders are CSS, and shapes in pictures.** Box characters leave gaps in many fonts.

**Screens are SVG files** with text on a grid. One file has the colours for light and dark. They come from the real
program in the tests' virtual terminal, so a check can tell when they are out of date.

**Only the default theme,** light or dark as the reader's system says.

**Keys help, nothing depends on them.** They are off while typing and with Ctrl, Alt or Cmd. Without JavaScript the
pages are complete, apart from search and diagrams.

## Risks

- **Hard to read** → only the frame is like a terminal; text is at most 80 characters wide with room between lines.
- **Mermaid is large** → only on pages with diagrams, after the text.
