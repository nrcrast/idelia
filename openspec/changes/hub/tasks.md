# Tasks

- [x] 1.1 Changes and how they combine, without network or disk. Verify: tests that every order of arrival, and every repetition, ends in the same state.
- [x] 1.2 `idelia hub sync`, with locking. Verify: tests with 20 syncs at the same time, a broken message, another version, and a sync ended in the middle.
- [x] 1.3 The app uses the hub: copy, waiting changes, joining. Verify: end-to-end tests with two idelias and one hub, with and without a connection.
- [x] 1.4 `idelia hub run`. Verify: end-to-end test with a fake ListenBrainz and server, also when each is down.
- [x] 1.5 Handing over from the hub (needs `hand-over` 1.4). Verify: end-to-end test that a wish on a computer reaches the command.
- [ ] 1.6 A page on setting up a hub, with the scheduled task. Verify: followed step by step on a real NAS.
- [ ] 1.7 The user tries it with two computers for a week.
