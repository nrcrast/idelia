# Result

## The same screens

69 screens, each for a dark and a light terminal, recorded with `TestRecord` before and after. Text, positions, and attributes such as bold are the same in every cell. The only difference is one step in a colour channel: version 1 rounded down when it wrote a colour, so `#8b949e` in a theme came out as `#8b939e`. Version 2 writes what the theme says.

## Speed

`IDELIA_SPEED=1 go test -v -run TestSpeed ./internal/app`: 10,000 albums, a window of 200 by 50, on the machine used for development. The output has no colours, as it isn't a terminal.

| | Version 1 | Version 2 |
|---|---|---|
| Work for each key press, sent as fast as possible | 6.5 ms to 6.7 ms | 6.2 ms to 6.7 ms |
| Written to the terminal for each | 3.4 kB | 0.2 kB |
| Down held for 3 seconds (200 presses) | 1.5 s of work, 1.4 MB | 1.7 s of work, 55 kB |

## In a terminal

Both versions were run in a pseudo-terminal: the background is recognized, a pasted folder is added and played, and Ctrl-C leaves with the terminal's settings and modes as before.

## Notes for soulterm

- The three libraries have to change together; nothing builds in between. Imports first, then let `go vet` list the rest.
- `theme.Get` takes a `theme.Terminal` (dark or not, number of colours) and returns plain colours. Themes are functions of `pick(light, dark)`, so the list of colours hardly changes.
- `lipgloss.HasDarkBackground(os.Stdin, os.Stdout)` and `colorprofile.Detect(os.Stdout, os.Environ())` are asked once in `main`, before the program starts.
- `colorprofile` has one value below `Ascii`, `NoTTY`: compare with `<=`, not `==`.
- Compare keys by `msg.String()`. The space bar is `space`: look for `" "` in every `case` and key binding, as the compiler doesn't find these.
- Handle `tea.KeyPressMsg`, not `tea.KeyMsg`, which also covers releases.
- `tea.PasteMsg` goes to the field with the focus, and through the same code as typing, or filters don't follow.
- One function makes text fields (`internal/ui/keys.go`). The new default styles would change the colour of the cursor and the text.
- Without a terminal, Bubble Tea sends a window of 0 by 0. Tests need `tea.WithWindowSize`, or every screen stays empty.
- Tests read `View().Content`; code that reads the screen has `Screen()`.
