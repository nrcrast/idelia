---
title: Recommendations
nav_order: 6
tab: Suggestions
---

# How recommendations work

[New music](usage.md#new-music) in idelia comes from your own plays. This page explains how idelia chooses it.

## In short

1. idelia works out **what you listen to**, lately and in the past.
2. It asks **who is similar** to those artists.
3. It **adds up the answers**. An artist that several of yours point to wins.
4. It **leaves out** what you own or know, and applies your settings.
5. The artists that pointed to a suggestion are its **reason**.

```mermaid
flowchart TD
    lbh["ListenBrainz<br/>your plays"] --> taste["Taste<br/>lately and past"]
    taste --> seeds["up to 80 artists,<br/>each with a weight"]
    seeds --> sim["similar artists from<br/>your server and ListenBrainz"]
    sim --> score["add up votes,<br/>keep who voted"]
    score --> tune["your settings,<br/>number of listeners"]
    tune --> new["This week, and<br/>New artists"]
    tune --> rel["New releases<br/>by similar artists"]
    taste --> liked["New releases<br/>by artists you like"]
```

## What each service is for

| Service | Used for |
| --- | --- |
| **ListenBrainz** | your plays, similar artists, tracks, new releases, genres, and how well known an artist is |
| **Your music server** | similar artists, and what you own |
| **Qobuz** | a page to open for a suggestion |

Suggestions need your ListenBrainz user name. If your music server knows no similar artists, ListenBrainz's are used
alone. You can import your plays from Last.fm into ListenBrainz.

## Step 1: taste

There are two lists, because "lately" and "in the past" lead to different music:

- **Lately:** the 40 artists that you played most in the last 90 days. A play counts half after 30 days, and a quarter
  after 60.
- **Past:** the 40 artists that you played most ever, without those in the first list. Less than a tenth of their
  plays are from the last 90 days.

"Various Artists" and Christmas music don't count as your recent taste.

## Step 2: votes

Each of your artists votes for its similar artists, once for the list of your server and once for the list of
ListenBrainz. An artist that you play more has a stronger vote. A place near the top of a list also counts more:

    vote = √(plays of your artist) ÷ (1 + place ÷ 10)

The sum of the votes is the score.

- **At least two of your artists have to agree.** With a single vote, one rarely played artist could bring in bands
  that have little to do with your taste.
- **Big names don't win because they are big.** ListenBrainz's similarity favours them, so idelia divides it by the
  square root of the number of listeners.

## Step 3: your settings

`t` on the New screen opens the settings. The lists change at once, because idelia keeps the votes.

| Setting | What it does |
| --- | --- |
| **Lately – past** | how much each of the two lists counts, in five steps: 100/0, 80/20, 60/40, 30/70, 0/100 |
| **Famous – rare** | prefers artists with about this many listeners, in five steps: 300,000, 100,000, 30,000, 10,000, 3,000 |
| **Genres to leave out** | no artist of these genres is suggested |

Both steps start in the middle. If the number of listeners isn't known, the artist counts as an average one.

## What comes out

### This week

25 tracks by artists that you don't own or know. You know an artist if you played them six times or more.

- Each artist has one track. The best ones have a second.
- At most two artists owe their place to the same artist of yours.
- idelia takes the tracks that most people play, and leaves out live versions, remixes and the like if it can.
- The list stays for the week, unless you change the settings. Its artists then rest for four weeks.
- No song comes twice. A remaster counts as the same song.

### New artists

The artists with the best scores that you don't own or know.

### New releases

- **Artists you like:** you played them 20 times or more. You don't have to own their music. The most played come
  first.
- **Similar artists:** those with at least two votes, the best first. The list has up to 20.
- **Left out:** what you own, live albums and compilations. Singles are off at the start.
- **Probable reissues** come last. idelia knows them by words in the title, such as "anniversary" or "deluxe".

### Radio

[Radio](usage.md#radio) plays music that you own, by artists like the one you start from.

1. idelia takes up to 40 similar artists that you own. A place on your server's list counts twice as much as one on
   ListenBrainz's list, because the server's list is shorter and closer.
2. If there are fewer than eight, it adds artists similar to the similar ones, with half the weight.
3. It draws an artist by weight, then one of their tracks. An artist doesn't return within five tracks.
4. The first artist gets an eighth of the tracks, so that the radio doesn't drift away.

### Rediscover

Home shows albums that you own, in turn from two groups:

- **Played a lot, but not in the last 90 days.** An album that you played twice as often is twice as likely.
- **Never played,** although you have had them for more than 30 days.

The choice changes every day, and has each artist once. Albums with fewer than four tracks aren't in it.

## Reasons

A reason is the list of artists that voted most, and how much you played them. `i` shows it, with a link. "Similar"
always means that a service says so.

## What you tell it

| Key | Meaning | Effect |
| --- | --- | --- |
| `w` | wishlist | idelia keeps it until you own it |
| `y` | I know this artist | the artist isn't suggested again |
| `x` | not interested | the artist, or this one release, isn't suggested again |

## When something is missing

| Missing | What happens |
| --- | --- |
| no ListenBrainz name | no suggestions; Home, radio and stations work |
| ListenBrainz can't be reached | the last lists stay |
| your server can't be reached, or knows no similar artists | only ListenBrainz's similar artists |

## What leaves your devices

| To | What | When |
| --- | --- | --- |
| Your music server | IDs of your artists. It may ask its own services. | about once a day |
| plex.tv, if you use Plex | that idelia needs new access, not what you play | every few days |
| ListenBrainz | your user name, and IDs of your artists and of possible suggestions | about once a day, and only after you give the name |
| ListenBrainz | the ID of an artist | when you start a radio |
| Qobuz | one search text | when you open a suggestion, in the browser |

## Research behind it

**Direct** means that a study tested much the same thing. **Related** means that it supports the idea, but not this
way of doing it. All of these studies had far more listeners than one idelia user, so they give reasons, not proof.
Most of the findings below come from the abstracts.

| Decision | What was found | Support |
| --- | --- | --- |
| **Votes add up by place in a list:** 1 ÷ (1 + place ÷ 10) | The same form as *reciprocal rank fusion*. Merging search results with it did better than two other ways of merging, and nearly always than the best single list. Its constant is 60, idelia's is 10; the choice "was not critical" ([Cormack et al., 2009][rrf]). | direct, but for searching text |
| **"Lately" and "past" are two lists** | Taste has a slow part and a fast one; a model with both predicted the next track better ([Spotify, 2022][slow]). What people play departs from their usual taste with the situation and what came before ([Hansen, 2021][hansen]). | related |
| **Recent plays count more** | Taking into account when songs were played, and that taste changes, gave better recommendations ([Sánchez-Moreno et al., 2020][time]). | related |
| **"Famous – rare", and dividing by the number of listeners** | Recommenders favour mainstream music over niche music that may fit better. Working against it can also make results better ([Salganik et al., 2023][fair]). | related |
| **At most two suggestions through the same artist; artists rest for four weeks** | Listening through recommendations goes with less variety, and people whose listening became more varied relied on them less ([Anderson et al., 2020][anderson]). In an experiment, personal podcast suggestions raised listening by 29% and lowered each person's variety by 12% ([Holtz et al., 2020][holtz]). | related |
| **Every suggestion has a reason** | A survey of 55 papers counts explanations, variety and novelty among the six main challenges ([Deldjoo et al., 2021][survey]). | related |
| **Similar artists come from what people play** | This is how streaming services usually do it; it fails for new artists nobody has played yet ([Deezer, 2021][cold]). idelia has the same gap. | direct |

**Chosen by trying them out,** without research behind them: the square root of the plays, two votes at least, 40
artists in each list, 30 days until a play counts half, and the numbers of listeners that the steps aim at.

**Where idelia differs on purpose:** services mostly measure how much people
listen. [Spotify says][spotify] that commercial considerations can influence its
recommendations. idelia has nothing to sell, so it can aim at music worth
finding.

A [survey by Schedl et al.][schedl] is a good introduction to the whole field.

## Limits

- ListenBrainz's similar artists come from an experimental service that can change without notice.
- Artists under several names, such as a singer with and without the band, can count as "not owned".

[rrf]: https://cormack.uwaterloo.ca/cormacksigir09-rrf.pdf
[slow]: https://research.atspotify.com/2022/02/modeling-users-according-to-their-slow-and-fast-moving-interests
[hansen]: https://arxiv.org/abs/2109.06736
[time]: https://arxiv.org/abs/2008.11432
[fair]: https://arxiv.org/abs/2308.14601
[anderson]: https://www.cs.utoronto.ca/~ashton/pubs/alg-effects-spotify-www2020.pdf
[holtz]: https://arxiv.org/abs/2003.08203
[survey]: https://arxiv.org/abs/2107.11803
[cold]: https://arxiv.org/abs/2108.01053
[spotify]: https://www.spotify.com/uk/safetyandprivacy/understanding-recommendations
[schedl]: https://arxiv.org/abs/1710.03208
