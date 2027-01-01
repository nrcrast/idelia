# Design

## Context

See proposal.md for why. What the code relies on today, in the order of effort:

- **Colours.** Themes have an `AdaptiveColor` for each role, and Lip Gloss picks the light or the dark one when it draws, by asking the terminal itself. It also reduces colours itself. Three places ask it how many colours there are: `cmd/idelia`, `internal/app` and the list. In version 2, Lip Gloss knows nothing of the terminal, and Bubble Tea reduces the colours of the finished screen.
- **Keys.** About 65 places. A key was a struct with a type and runes, and is now a code, a text and modifiers. The space bar is called `space`, not a space; five places compare with a space. What is pasted comes as a message of its own, not as a key.
- **The mouse.** One place reads it. The kinds of event are now types.
- **The screen.** `View` returns a struct that also asks for the other screen and the mouse. `internal/ui/mouse.go` and the tests read the screen as text.
- **Text fields.** Styles, width and cursor are set in another way.

An experiment with 2.4.1 answered the largest question: the placeholder characters for real covers in kitty and Ghostty all get through its new way of drawing, 1200 of 1200 with their colour, and count as one column each. Keys and pasted text came as the guide says.

## Goals / Non-Goals

**Goals:**

- The same screen, cell by cell, where version 1 and 2 are given the same music, size and keys.
- No global state about the terminal.

**Non-Goals:**

- `tea.View` features such as a real cursor, a progress bar in the taskbar, or a window title.
- A shared library for idelia and soulterm. They stay copies.

## Decisions

- **All at once, on a branch from `main`.** The three libraries depend on each other's types, so there is no state in between that builds. The steps in tasks.md are the order of work, not of releases.
- **Screens are recorded before anything changes.** The end-to-end tests compare text only, so a lost colour would go unnoticed. A tool records the main screens in version 1 as cells with text, colours and attributes, in three sizes, for a dark and a light terminal. The same screens are compared afterwards. Comparing the raw output wouldn't work, since version 2 writes the same picture with other codes.
- **Themes are resolved once.** `main` asks for the background before the program starts, as Lip Gloss does today, and `theme.Get` returns plain colours for it. That is simpler than `LightDark` in every place, and `hex` and `between` lose their cases. The `compat` package would be less work, but asks the terminal when the program is loaded, even for `idelia --version`, and in a page there is nothing to ask.
- **The number of colours is an option** of `internal/ui`, found with `colorprofile.Detect`. The list gets it with the theme. `cover.Best` and `cover.Trial` take the new type.
- **`Screen() string` stays beside `View() tea.View`.** The first draws, as `View` does today, and is what the mouse code and the tests read. The second wraps it and asks for the other screen and the mouse.
- **Keys keep being compared by name,** with `space` as the name everywhere. Keys that idelia makes itself, for clicks on the bottom row and in the menu, go through one function that turns a name into a message.
- **Pasted text goes to the text field that has the focus,** and nowhere else. As before, pasting while no field is active does nothing.
- **Tests keep `WithoutRenderer`.** Lip Gloss always writes colours now, also in tests, so tests that compare text take the codes out first.

## Risks / Trade-offs

- [The new way of drawing shows wide characters, emoji or accents differently] → compare titles in Japanese, with emoji and with combined accents in Ghostty, kitty, Terminal and VS Code; there is a test for widths already.
- [Bubble Tea 2 asks terminals for more exact keys, so some arrive under another name] → go through every key in the help in the four terminals, also with Caps Lock and a layout other than US.
- [Covers are written past the drawing, and the new drawing may cut in] → they have an outbox of their own; if they mix, use `tea.Raw`, which writes in order.
- [Some screens become slower] → measure scrolling through the largest list before and after.
- [Other work on `main` meanwhile leads to conflicts] → the branch is short-lived, and no other change to the interface starts before it is merged.
- [A problem is found after the merge] → it is one merge, so it can be reverted as one.
