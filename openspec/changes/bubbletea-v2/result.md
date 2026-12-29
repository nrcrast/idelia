# Result

## Speed

`IDELIA_SPEED=1 go test -v -run TestSpeed ./internal/app`: 10,000 albums, a window of 200 by 50, on the machine used for development.

| | Version 1 |
|---|---|
| Work for each key press, sent as fast as possible | 6.5 ms to 6.7 ms |
| Written to the terminal for each | 3.4 kB |
| Down held for 3 seconds (200 presses) | 1.5 s of work, 1.4 MB |
