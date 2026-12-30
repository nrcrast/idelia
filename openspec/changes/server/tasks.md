# Tasks

## 1. The server

- [ ] 1.1 `internal/server/api`: messages and client. `internal/server`: codes, devices, access. Verify: a table test of every call without a key, with a withdrawn one, and for another site; codes that are old, used or guessed; two devices pairing at once.
- [ ] 1.2 Syncing and lists over HTTP, with lists made after the answer. `idelia serve` and `idelia pair`. Verify: 20 devices syncing at once lose nothing; a new week gets a list without any device; a stop ends it within seconds.
- [ ] 1.3 Setup: libraries and the ListenBrainz name. Verify: a wrong login isn't kept; no salt or token in answers or output; a new address without a login is refused.

## 2. idelia

- [ ] 2.1 A computer uses a hub or a server through the same copy, and joins again when the server is another one. Verify: the tests with two computers, once per way; moving from a hub to an empty server; a server that lost its data; lost answers.
- [ ] 2.2 Settings: pairing, setup, devices, leaving, all while idelia runs. Verify: an end-to-end test that pairs from the settings, sees the lists, pairs a second computer, withdraws the first, and leaves.
- [ ] 2.3 Texts say "idelia server", and `idelia suggest --tracks` works with one. Verify: tests.

## 3. Container

- [ ] 3.1 `Dockerfile`, `compose.yaml`, and a workflow for amd64 and arm64. Verify: the workflow starts the image, pairs, syncs, starts it again with the same volume, and syncs with the same key.

## 4. Result

- [ ] 4.1 `docs/server.md` with Synology, `tailscale serve`, updating and backups; the other pages point there. Verify: links work.
- [ ] 4.2 A security review, with its findings dealt with.
- [ ] 4.3 The user runs it on the NAS and pairs two computers.
