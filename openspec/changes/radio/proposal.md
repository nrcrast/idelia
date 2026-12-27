# Radio

## Why

Often there is a mood but no album: music like something that is known. It should play on in the background, from music the user owns.

## What Changes

- **Radio** like an artist, an album or a track, without an end.
- **Stations** by genre and years, kept on Home.

## Capabilities

### New Capabilities

- `radio`: music like an artist, and stations.

## Impact

- New package `internal/radio` for choosing artists; the player's endless queue from the library shuffle is reused.
- ListenBrainz gets the MusicBrainz ID of the artist, when a radio starts.
