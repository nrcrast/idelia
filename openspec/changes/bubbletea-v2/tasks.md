# Tasks

## 1. A record of today

- [x] 1.1 A tool that records the main screens as cells with text, colours and attributes, at 80, 120 and 200 columns, for dark and light terminals, and says where two records differ. Verify: two records of version 1 are equal, and a changed colour in one theme is found.
- [x] 1.2 How long drawing and scrolling take with a library of 10,000 albums. Verify: the numbers are written down in this change.

## 2. The move

- [x] 2.1 Themes and colours: plain colours for a given background, and the number of colours as an option; `termenv` is gone. Verify: tests of the themes for both backgrounds, and of the list with 16 colours.
- [x] 2.2 Keys, pasting and the mouse. Verify: the end-to-end tests pass, with new ones for pasting into a field and with no field active, and for clicks on `space` in the bottom row.
- [x] 2.3 Text fields, the spinner, `Screen` and `View`. Verify: the whole test suite passes with the race detector, and Linux and macOS build.
- [x] 2.4 Covers, coarse and real. Verify: their tests pass, with a new one that sends a cover's placeholder text through Bubble Tea's drawing and finds every cell again.

## 3. The same as before

- [x] 3.1 Records of version 2 against those of 1.1. Verify: no cell differs, or each difference is explained in this change.
- [x] 3.2 The measurements of 1.2 again. Verify: not noticeably slower; the numbers are written down.
- [ ] 3.3 The user tries it in the terminals they use: real covers, titles in other scripts, every key in the help, pasting, the mouse, Ctrl-Z, and leaving with the terminal as it was.
- [x] 3.4 Documentation that names the libraries, and notes for soulterm on what had to change. Verify: a search of the documentation and `go.mod` finds no version 1.

## Workflow follow-up

- Merge into `main` and push, once the user agrees.
- Move `web-trial` onto it, drop `third_party/bubbletea`, and try the page again in Chrome and Firefox.
- Propose the same change in soulterm's repository, after its change `tonetest` is done.
