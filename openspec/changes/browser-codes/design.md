# Design

## Decisions

**The music server checks the login.** The server passes user, salt and token on to the address that it uses itself. It
keeps none of it. The password isn't sent, only its hash with a salt, as in the Subsonic API.

**Only the user whose login the server has.** Others may have an account on the same music server, but what the server
shares is one person's. They get the same answer as for a wrong password.

**Each kind of music server has its own part in the message.** For Subsonic servers that is a user name, a salt and a
hash. Plex, which is to come, signs in through an account elsewhere, and can be added beside it. Nothing on the
screen names one of them.

**Ten wrong tries in ten minutes,** for all together, then only codes work until the time is over. Tries that are
under way count, so sending many at once doesn't help.

**A call of its own,** so that an older server says that it is older, and not that a code is wrong.

**The login is the first choice in a page,** as people know it. A new server has no library yet; it says so, and
that a code is needed.

**Codes for programs** say in the answer that they are for one. An older server would give a device's code.

## Risks

- **The hash can be read on the way without HTTPS** → as with the music server itself; the page warns as before.
- **Somebody keeps the user from signing in by guessing** → codes and paired devices aren't affected.
