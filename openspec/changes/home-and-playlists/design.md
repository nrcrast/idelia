# Design

- **Home needs no store of its own.** All of Navidrome's albums load in about a second, with play counts and dates. Home waits for the libraries, but no longer than 3 seconds, and shows what is there.
- **Rediscover** is a function without network access. Its choice is random, but the same all day, so the list doesn't change under the cursor. Albums played more often are more likely. Each artist is there once.
- **Local folders have no play counts**, so albums that are only there are left out of Rediscover. Calling them "never played" would be wrong.
- **Shuffling orders the tracks before they are played.** The queue then shows what comes, and works like any other.
- **Repeating a track** gives mpv the same track as the next one, so it is as gapless as an album.
- **Playlists live on the server**, so other apps see them.
