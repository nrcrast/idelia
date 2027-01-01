# Design

## Decisions

**Plugins ask; the server never calls.** It needs no address of theirs, and they may be off.

**Permissions, not kinds.** A plugin names what it needs when it pairs, and idelia shows that in its list. Each call
needs one permission. The server refuses permissions that it doesn't know. New ones come when a plugin needs them.
Plugins that were paired before there were permissions have `wanted`.

Code and program both have to say that it is a plugin, so that none gets a device's
access by mistake. Plugins are kept apart in the file, as an older server would take them for devices. A plugin's key doesn't
open `/api/sync`, `/api/devices`, `/api/setup` or `/rest/`, and a device's key doesn't open the plugins' calls.

**No library for this.** A list of names for each key is all there is to check. Libraries such as Casbin are for rules
about roles, owners and conditions.

**Complete lists both ways,** as with `hand_over`. What isn't in a report has no state, so nothing has to be taken
back, and a lost request does no harm. Each plugin replaces only its own report. When its access is withdrawn,
its report goes.

**The words of the things name them.** A report repeats artist and title of a track, or artist and album of a
wish. They are compared as elsewhere in idelia, without case, accents and punctuation. Extra IDs would change the
message that `hand_over` commands get.

**Waiting for news.** The answer has a `tag`. With `?after=TAG` the server answers when it has something else, or
after some 45 seconds with 204. That is below the server's own limit and that of usual proxies.

**Five states:** `waiting`, `searching`, `downloading`, `fetched`, `not-found`, each with an optional reason. If
several plugins report the same thing, the one that is furthest counts.

**"fetched" isn't "owned".** Wishes still leave the list when the album is in the library. What is in the
library already shows no state.

**What is wanted is worked out only if somebody asks:** reading the libraries after each change is work, so it is
only done with a plugin paired or a command set.

## Risks

- **A plugin sends rubbish or very much** → limits on size and number, no control characters, unknown states refused,
  and devices only get what is about the lists.
- **Old states** → a report has no end date; docs ask plugins to report after each round, and withdrawing one clears it.
