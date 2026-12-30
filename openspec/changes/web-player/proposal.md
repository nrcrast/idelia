# The web player uses the idelia server

## Why

The web player knows nothing of the idelia server: it has no New screen, wishlist or shared stations, forgets
everything with its tab, and holds Navidrome's login. The server is always on and can give it all of that.
This comes before programs that fetch music, as the user chose.

## What Changes

- The idelia server serves the web player at its own address, and passes music on from Navidrome. The browser
  gets a key for the idelia server, never Navidrome's login.
- The page pairs with a code, like any other device. idelia.cra.st can do so too.
- With a server, the page has the New screen, the wishlist and the stations, and shares them.
- Settings and the queue stay in the browser. A key or login stays only with "Stay signed in".
- The page is built from `main`; the branch `web-trial` isn't needed any more.

idelia.cra.st still works with Navidrome alone. Not in this change: programs that fetch music, playing on
another device, and several users.

## Capabilities

### New Capabilities

- `web-access`: the page from the server, music through it, pairing, and what a browser keeps.

### Modified Capabilities

None that is archived. The trial's rule that the login is forgotten with the tab becomes a choice.

## Impact

- `internal/server`: the page, `/rest/`, and other sites that may call.
- `internal/app/shared.go`: the logic of syncing moves to a package that compiles for browsers.
- `cmd/idelia-page`, `web/`, `internal/ui`: pairing in the page, "Stay signed in", signing out.
- `Dockerfile` and the workflows for the image and the pages.
- Reading music through the server puts Navidrome behind a second program that is on the network, so a
  security review comes before publishing.
