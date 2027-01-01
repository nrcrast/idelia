---
title: Recommendations
nav_order: 6
tab: Suggestions
---

# How recommendations work

This page was the proposal, from December 2026. Since then, most of it is built:
[Using idelia](usage.md#new-music) shows what there is. The numbers come from a
trial with a real library of 3,000 albums.

## In short

1. idelia works out **what you listen to**: lately, and in the past.
2. It asks **who is similar** to those artists: Navidrome and ListenBrainz, also
   for artists you don't own.
3. It **adds up the answers**. An artist that several of yours point to wins.
4. It **sorts them** into music you own (stations, rediscover) and music you
   don't (this week).
5. The artists that pointed to a suggestion are its **reason**.
   The same artists also find **new releases**.
6. **"This week" can be tuned**, and changes while you watch.

It works best with both. ListenBrainz knows the full history and how famous an
artist is. With Navidrome alone it still works, but knows less and can't tell
famous from rare.

```mermaid
flowchart TD
    lbh["ListenBrainz<br/>listening history"] --> taste["Taste<br/>lately and past"]
    nd["Navidrome<br/>plays, last played"] -. "without ListenBrainz" .-> taste
    taste --> seeds["about 70 artists,<br/>each with a weight"]
    seeds --> sim["similar artists from<br/>Navidrome and ListenBrainz"]
    sim --> score["add up votes,<br/>keep who voted"]
    score --> own{"in the library?"}
    own -- yes --> radio["stations, rediscover"]
    own -- no --> filter["leave out: only one vote,<br/>heard often, dismissed"]
    filter --> tune["tune: your settings,<br/>number of listeners"]
    tune --> album["choose an album"]
    album --> week["This week: 10 albums<br/>with reasons"]
```

## What each service is used for

| Service | Used for | Needs | Not used for |
| --- | --- | --- | --- |
| **ListenBrainz** | listening history, similar artists, new releases, how well known an artist is | the user name; a free token only for choosing albums | its weekly list as the main source: it has gaps |
| **Navidrome** | similar artists; plays if there is no ListenBrainz | nothing new | its "similar songs" call: 6 to 17 seconds |
| **MusicBrainz** | the few missing IDs; "shares a member with" | nothing; one request a second, and it is often too busy | anything that has to be quick |
| **Last.fm** | nothing directly | reading its data needs a paid Pro account, also with a key of one's own | – |
| **Qobuz** | opening a suggestion | nothing | recommendations, or what you listened to |

**An old Last.fm history** can be imported into ListenBrainz, which bases its
recommendations on it, and so can idelia.

**Where Navidrome gets similar artists** depends on its settings; normally
Deezer and ListenBrainz. It keeps the answers. 80 artists took 2 seconds, with
about 20 similar ones each. An answer it doesn't have yet took half a second.

## Step 1: taste

There are two lists, because "lately" and "in the past" lead to different music:

- **Lately:** the 40 artists played most in the last 90 days, from the plays
  themselves. A play counts half after 30 days, a quarter after 60.
- **Past:** the 40 played most ever that aren't in the first list, and had less
  than a tenth of their plays in those 90 days.

ListenBrainz's ready-made statistics can't be used for "lately": its "quarter"
is the last full quarter, up to three months old. Navidrome only knows totals
and the last play, and usually hasn't been there as long.

Three things distort this and are left out: compilations, "Various Artists" and
**seasonal music**. In December, the artists played last were nearly all from
Christmas albums. Genres and titles give those away.

**Without ListenBrainz**, idelia uses Navidrome's totals, and writes them down
once a day: the difference between two days shows what was played when.

## Step 2: votes

Why it is done this way: [Research behind it](#research-behind-it).

Each artist votes for its similar artists, once for Navidrome's list and once
for ListenBrainz's. Artists played more have stronger votes, and so does a place
near the top of a list:

    vote = √(plays of your artist) ÷ (1 + place ÷ 10)

The sum is the score. Two rules came out of the trial:

- **At least two of your artists have to agree.** With a single vote there was
  a lot of noise: bands nobody has heard of, similar to one rarely played
  artist.
- **ListenBrainz's similarity favours big names**, so it is divided by the
  square root of the number of listeners. Used as it comes, it suggested mostly
  bands everybody knows.

In the trial, 67 artists led to 770 that weren't owned or often heard, 312 of
them with two votes or more. Asking took about 13 seconds the first time.

## Step 3: what comes out

### This week: 10 albums you don't own

- One album per artist, and at most two that owe their place to the same artist.
- It is made once a week and then stays, unless you tune it. What was in a
  finished week doesn't return for 12 weeks.

**Already known** is an artist heard 6 times or more, on any device. Not owned
doesn't mean unknown, and the history shows the difference.

**ListenBrainz's own weekly list** isn't mixed in at first. In the trial, 34 of
its 50 tracks were by artists already in the library, and several weeks were
missing. It may become a list of its own.

**Choosing the album:** the artist's most listened album on ListenBrainz. This
needs the free token. Without it, idelia shows the artist and opens the search
for the name.

### Tuning it

`t` on "This week" opens the settings next to the list. The votes are kept, so
the list changes at once, without asking Navidrome again.

```
╭─ This week ────────────────────────────╮╭─ Tune ───────────────────────╮
│ Artist – Album     like Can, Neu!      ││ Based on   lately ──●── past │
│ Artist – Album     like Kraftwerk      ││ Artists    famous ──●── rare │
│ Artist – Album     like Can, Faust     ││ How many   10                │
│                                        ││ Leave out  Country, Metal    │
╰────────────────────────────────────────╯╰──────────────────────────────╯
```

| Setting | Steps | What it does |
| --- | --- | --- |
| **Based on** lately – past | 5 | how much the votes of either list count: 100/0, 80/20, 60/40, 30/70, 0/100. Starts in the middle. |
| **Artists** famous – rare | 5 | prefers artists with about that many listeners. Starts in the middle. |
| **How many** | 5, 10, 20 | |
| **Leave out** | genres | those that are never suggested |

- What is on the wishlist, or marked, stays as it is.
- Trying settings doesn't use up suggestions: only what is left when a week ends
  counts as shown.
- Settings stay for the next weeks.

**Tried with real data:**

| Famous – rare | Aims at | Listeners of the artist in the middle of the list |
| --- | --- | --- |
| 1, famous | 300,000 | 251,000 |
| 2 | 100,000 | 150,000 |
| 3, start | 30,000 | 48,000 |
| 4 | 10,000 | 10,000 |
| 5, rare | 3,000 | 5,000 |

Each step prefers artists near its number, instead of only pushing famous ones
down; that made the steps even. The ends of "lately – past" share 2 of 10
suggestions.

ListenBrainz gave the listeners of 533 artists in 1.5 seconds. Artists that only
Navidrome named have no ID, so no number: 27 of 312. They are
treated like the artist in the middle. Looking them up at MusicBrainz can come
later.

### Weekly playlist: tracks

Real tracks instead of artists, made once a week. idelia can only play what is in
a library, so there are two kinds:

- **New to you, the main one:** 20 to 30 tracks by artists that aren't owned or
  known, one or two each, with the album they are on. It draws on more artists
  than the 10 of "This week"; tracks from new releases may follow. Tracks open in Qobuz, and play
  in idelia once they are in the library.
  To hear them before that, idelia could play Deezer's 30-second previews: no
  account or key, and 5 of 5 tracks tried had one. Its terms allow private,
  non-commercial use; they need a closer look before this is built. Deezer would
  learn which tracks are looked up, so it has to be switched on.
- **From your library, maybe later:** tracks that play at once, some not played
  for a while and some never, saved as a playlist on Navidrome.

ListenBrainz names tracks of an artist, with plays and albums, without a token:
30 in about a second. idelia asks for the fifth that is played most, and leaves
out live versions, remixes and the like. This can also choose the album for "This
week".

The list stays the same for a week, unless the settings change. Artists of the
last four weeks' lists stay away, so that each week has new ones. After that they may
return, but only with other songs: all earlier lists are kept, and no song comes twice.
Another version, such as a remaster, counts as the same song.

**ListenBrainz's own weekly playlists** can't replace this. In the trial, 18 to 27
of 50 tracks of "Weekly Exploration" were in the library, and 34 to 40 of "Weekly
Jams", which has music heard before; and weeks were missing.

### New releases

A list of its own on Home: what came out lately, and what is about to.

```
╭─ New releases ─────────────────────────────────────────────────╮
│ By artists you like                                            │
│   6 Nov    Artist – Album              played 291 times        │
│   22 Jan   Artist – Album              coming · 333 times      │
│ By similar artists                                             │
│   30 Oct   Artist – Album              like Can, Neu!          │
╰────────────────────────────────────────────────────────────────╯
```

1. ListenBrainz has a public list of all releases, with dates and artist IDs.
2. **Artists you like:** heard 20 times or more, ever. Owning them isn't needed.
   The most played come first.
3. **Similar artists:** those with at least two votes from step 2, by score. The
   reason is who voted.
4. Left out: what is in the library already, and what was dismissed.

**Tried with real data:** 24,000 releases in the 60 days before and those
announced for the 60 days after. 372 artists were liked. That left 15 releases
by them and 20 by similar artists: a list one can read.

| Setting | Choices | Start |
| --- | --- | --- |
| **Going back** | 30, 60, 90 days | 60 |
| **Coming** | on, off | on |
| **Similar artists** | on, off; follows "famous – rare" | on |
| **Kinds** | albums, EPs, singles, live, compilations | albums and EPs |

- **Singles are off at the start.** They were the largest group by far.
- **Old music in a new edition** is marked "reissue" and listed last: titles
  with "anniversary", "deluxe", "remastered", "bonus" and the like. A few get
  through, such as early recordings released now for the first time.
- `w` on something that isn't out yet puts it on the wishlist with its date. On
  that day it moves to the top of Home.
- Enter opens Qobuz, as everywhere. Something announced may not be there yet.

**Why not ListenBrainz's ready-made list for a listener?** It is quick, but only
had 13 entries, more than half of them singles, and missed 14 albums and EPs by
liked artists.

**Loading:** all of it, suggestions included, takes about 20 seconds for 90 days
back and ahead. The command keeps that for a day. idelia fetches them once in the
background, keeps only what fits, and afterwards asks once a day for the days
since. New artists in your taste are checked at the next full reading, once a
month.

### Stations: like this artist

Built (`internal/radio`), from the library and without the slow call:

1. Take the similar artists that you own, at most 40. A place on the server's list
   counts twice as much as one on ListenBrainz's, and places on both add up. The
   weight falls with the square root of the place.
2. If that is fewer than 8 artists, add those similar to the similar ones, with
   half the weight.
3. Draw an artist by weight, then an album, then one of its tracks. The same artist
   doesn't return within 5 tracks, nor a track from the last 200.
4. The first artist gets an eighth of the tracks, so the station doesn't drift.

The server's list is short but close, ListenBrainz's long and wider. In a second
trial with six artists, the server had 7 to 12 similar ones in the library and both
together 49 to 73, after about 3 seconds at most. The server's "similar songs" took
17 to 45 seconds, and a quarter to half of them were by the artist itself.

The weights are our own guesses. They may change after listening.

In the trial, 16 of 25 artists had at least 10 similar ones in the library. One
had none; there, step 2 has nothing to start from and the genre has to help.

### Rediscover: music you own

- **Forgotten:** played often, but not for 120 days.
- **Never played:** albums never played, by artists that got many votes. In the
  trial library, 2,112 of 3,000 albums had never been played. This may be the
  most useful list of all.

## Reasons

A reason is the list of artists that voted, and how much they were played:

> Similar to Can, Neu! and Faust, which you played lately.

- `i` shows all votes. Facts from MusicBrainz, such as a shared member, are
  looked up only then.
- "Similar" always means "a service says so", and `i` says where it came from.

## What you tell it

| Key | Meaning | Effect |
| --- | --- | --- |
| Enter | listen | opens Qobuz |
| `w` | wishlist | kept; goes away once the album is in the library |
| `y` | yes, I know it already | not shown again, but the artist gets a vote in step 2 |
| `x` | not interested | never shown again; artists with only the same voters count a little less |

"I know it" is for music heard elsewhere, such as on the radio or on records.

### Idea: learn from reactions

Not planned in detail yet. What happens to a suggestion says something about the
artists that led to it:

| Reaction | Could mean |
| --- | --- |
| wishlist, opened, preview heard to the end, album added | votes of the same artists count a little more |
| `x`, preview skipped | they count a little less; a skip much less so than `x` |
| nothing | nothing: it may not have been seen |

Changes have to stay small and fade with time, or a few skips would narrow the
list. `i` has to show them, and one key has to undo them all. It stays on the
computer.

## When something is missing

| Missing | What happens |
| --- | --- |
| ListenBrainz not switched on | taste and votes from Navidrome; no "famous – rare", more well-known bands |
| ListenBrainz down | last week's list stays |
| Navidrome without similar artists | only ListenBrainz's; stations the same |
| Navidrome unreachable | last week's list stays |
| Only folders, no server | no suggestions; stations by genre |

## What leaves the computer

| To | What | When |
| --- | --- | --- |
| Navidrome | IDs of your artists. It may ask its own services. | when a list is made |
| ListenBrainz | user name; IDs of your artists and of possible suggestions | only if switched on |
| MusicBrainz | about 30 artist names; IDs of two artists on `i` | only if switched on |
| Qobuz | one search text | when you open it, in the browser |

## How to find out whether it is any good

The numbers above (40 artists, two votes, 12 weeks) are first guesses. idelia counts
on the computer, and only there, how many of each source's suggestions were
opened, kept, known or dismissed. After four weeks that shows which source
deserves more weight.

A command that only prints the list comes before any screen. If the list isn't
good, no screen will help.

## Order

1. **Both lists as a command,** `idelia suggest` and `idelia suggest --new`, with
   the settings as options. *Built.* It names artists, not albums, asks again
   after a day, and doesn't yet remember what it suggested. `idelia suggest
   --tracks` prints the weekly tracks, and remembers them.
2. **Stations and rediscover** (stage 5).
3. **This week and new releases,** with tuning and the keys above. *Built,* as a
   screen of its own with some of it on Home. This week has tracks instead of
   albums. `x` and `y` only hide an artist so far; they don't change the votes.
4. **Choosing albums** with the token, and facts from MusicBrainz.
5. **Previews** of the weekly tracks, perhaps.
6. **For people without ListenBrainz:** the daily totals.

## Research behind it

What each decision rests on. **Direct** means a study tested much the same
thing; **related** means it supports the idea, but not our way of doing it.
Mostly the abstracts were read, not the full papers. All of these studies had far
more listeners than one idelia user, so they give reasons, not proof.

| Decision | What was found | Support |
| --- | --- | --- |
| **Votes add up by place in a list:** 1 ÷ (1 + place ÷ 10) | The same form as *reciprocal rank fusion*. Merging search results with it did better than two other ways of merging, and nearly always than the best single list. Its constant is 60, ours is about 10; the choice "was not critical" ([Cormack et al., 2009][rrf]). | direct, but for searching text |
| **"Lately" and "past" are two lists** | Taste has a slow part and a fast one; a model with both predicted the next track better ([Spotify, 2022][slow]). What people play departs from their usual taste with the situation and what came before ([Hansen, 2021][hansen]). | related |
| **Recent plays count more** | Taking into account when songs were played, and that taste changes, gave better recommendations ([Sánchez-Moreno et al., 2020][time]). | related |
| **"Famous – rare", and dividing by the number of listeners** | Recommenders favour mainstream music over niche music that may fit better. Working against it can also make results better ([Salganik et al., 2023][fair]). | related |
| **At most two suggestions through the same artist; artists rest for four weeks** | Listening through recommendations goes with less variety, and people whose listening became more varied relied on them less ([Anderson et al., 2020][anderson]). In an experiment, personal podcast suggestions raised listening by 29% and lowered each person's variety by 12% ([Holtz et al., 2020][holtz]). | related |
| **Every suggestion has a reason** | A survey of 55 papers counts explanations, variety and novelty among the six main challenges ([Deldjoo et al., 2021][survey]). | related |
| **Similar artists come from what people play** | This is how streaming services usually do it; it fails for new artists nobody has played yet ([Deezer, 2021][cold]). idelia has the same gap. | direct |

For ideas that aren't built:

| Idea | What was found | Support |
| --- | --- | --- |
| **Learn from skips** | Adding skips to several recommenders made all of them better, on three sets of music data ([Seshadri et al., 2024][skips]). | direct |
| **One skip isn't a verdict; suggest again after some weeks** | Interest in a new song rises with the first plays, peaks, then falls ([Deezer, 2022][exposure] and [2023][ex2vec]). | related |
| **Some known songs in the weekly playlist** | Listening sessions are often a balance of known and new tracks ([Deezer, 2025][beyond]). | related |
| **Sound as another vote** (AudioMuse-AI) | Artist similarity got better when connections between artists were combined with features of the music ([Korzeniowski et al., 2021][gnn]). | related |

**Without research behind them,** chosen by trying them out on one library: the
square root of the plays, two votes at least, 40 artists per list, the 30 days
after which a play counts half, the numbers of listeners the steps aim at, and
how long artists rest. A half-life of 14 days let a few days of listening decide
the whole list; 30 days changed 3 of 10 suggestions compared with none.

**Where idelia differs on purpose:** services mostly measure how much people
listen. [Spotify says][spotify] that commercial considerations can influence its
recommendations. idelia has nothing to sell, so it can aim at music worth
finding.

A [survey by Schedl et al.][schedl] is a good introduction to the whole field.

[rrf]: https://cormack.uwaterloo.ca/cormacksigir09-rrf.pdf
[slow]: https://research.atspotify.com/2022/02/modeling-users-according-to-their-slow-and-fast-moving-interests
[hansen]: https://arxiv.org/abs/2109.06736
[time]: https://arxiv.org/abs/2008.11432
[fair]: https://arxiv.org/abs/2308.14601
[anderson]: https://www.cs.utoronto.ca/~ashton/pubs/alg-effects-spotify-www2020.pdf
[holtz]: https://arxiv.org/abs/2003.08203
[survey]: https://arxiv.org/abs/2107.11803
[cold]: https://arxiv.org/abs/2108.01053
[skips]: https://arxiv.org/abs/2409.07367
[exposure]: https://arxiv.org/abs/2210.16226
[ex2vec]: https://arxiv.org/abs/2311.10635
[beyond]: https://arxiv.org/abs/2507.17356
[gnn]: https://arxiv.org/abs/2107.14541
[spotify]: https://www.spotify.com/uk/safetyandprivacy/understanding-recommendations
[schedl]: https://arxiv.org/abs/1710.03208

## Not known yet

- How long ListenBrainz's data stays reliable: similar artists come from a test
  server of theirs that may change without notice.
- Artists under several names, such as a singer with and without the band, may
  count as "not owned". MusicBrainz IDs help where they exist.
