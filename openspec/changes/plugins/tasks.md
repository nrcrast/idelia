# Tasks

## 1. The server

- [x] 1.1 Codes and keys for plugins, `idelia pair --plugin`. Verify: every call with both kinds of key; a withdrawn plugin.
- [x] 1.2 `GET /api/wanted`, also waiting. Verify: a new wish arrives while waiting; nothing new; an unreadable library; the server stops while somebody waits.
- [x] 1.3 `PUT /api/fetched`, per plugin. Verify: replaced, unknown states, too many, two plugins, over a new start.

## 2. idelia

- [x] 2.1 States on New and Home, and the reason with `i`; syncing every minute while New is open. Verify: an end-to-end test in which a made-up plugin goes through all states while the screen follows, and the same in the web player.
- [x] 2.2 The list of devices says which ones are plugins. Verify: a test.

## 3. Permissions

- [x] 3.1 Permissions in place of the kind "fetcher". Verify: every call with both kinds of key; unknown permissions; a program from before, over two new starts.

## 4. Result

- [ ] 4.1 `docs/plugins.md`; the other pages point there. Verify: links work, and the example runs in the image test.
- [x] 4.2 A security review, with its findings dealt with.
