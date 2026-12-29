# Design

- **Similar artists, not similar songs.** The server's call for songs took 17 to 45 seconds in a trial, and many were by the artist itself. Lists of artists take 3 seconds, and idelia chooses the tracks.
- **The first track plays at once**; the lists are asked for meanwhile, in the same way as a shuffle gets more tracks.
- **ListenBrainz is optional.** It gets 10 seconds, and the server's list is enough without it.
- **Risk:** the weights are guesses. They are in one place, `internal/radio`, and listening decides.
