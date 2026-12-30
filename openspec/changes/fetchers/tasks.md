# Tasks

## 1. The server

- [ ] 1.1 Codes and keys for fetchers, `idelia pair --fetcher`. Verify: every call with both kinds of key; a withdrawn fetcher.
- [ ] 1.2 `GET /api/wanted`, also waiting. Verify: a new wish arrives while waiting; nothing new; an unreadable library; the server stops while somebody waits.
- [ ] 1.3 `PUT /api/fetched`, per fetcher. Verify: replaced, unknown states, too many, two fetchers, over a new start.

## 2. idelia

- [ ] 2.1 States on New and Home, and the reason with `i`; syncing every minute while New is open. Verify: an end-to-end test in which a made-up fetcher goes through all states while the screen follows, and the same in the web player.
- [ ] 2.2 The list of devices says which ones are fetchers. Verify: a test.

## 3. Result

- [ ] 3.1 `docs/fetchers.md`; the other pages point there. Verify: links work, and the example runs in the image test.
- [ ] 3.2 A security review, with its findings dealt with.
