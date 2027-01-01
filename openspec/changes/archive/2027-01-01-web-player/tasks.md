# Tasks

## 1. The server

- [x] 1.1 `/rest/`: the list of calls, access by key, the server's login. Verify: tests with a stand-in for Navidrome: each call, one that isn't listed, no key, a withdrawn key, a part of a file, a stream longer than the time limit, and no login in answers or output.
- [x] 1.2 Calls from idelia.cra.st. Verify: a test of preflights and calls from it, the server's own page and another site.
- [x] 1.3 The page's files from a folder, with the headers from `web/serve`. Verify: tests with and without files; the image test loads the page.

## 2. The page

- [x] 2.1 Syncing in a package that compiles for browsers, with a place to keep its copy. Verify: the tests with two computers pass unchanged.
- [x] 2.2 Pairing in the page, the server's libraries, New screen, wishlist and stations. Verify: a test that pairs through the screens; by hand, a wish from the browser reaches the terminal.
- [ ] 2.3 What the browser keeps, "Stay signed in" and signing out. Verify: tests of what is kept where; by hand, with the tab closed and opened again.
- [x] 2.4 Similar artists for radio through the server. Verify: a test.

## 3. Publishing

- [x] 3.1 The pages workflow builds from `main`; `docs/server.md` tells about the web player. Verify: the workflow's steps run here.
- [x] 3.2 A security review, with its findings dealt with.
- [ ] 3.3 The user tries it in Chrome and Firefox, from the server and from idelia.cra.st.

## Closed

The user closed this change on 1 January 2027. What is not ticked was not confirmed by then.
