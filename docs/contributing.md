---
title: Contributing
nav_order: 34
tab: Inside
---

# Contributing

idelia is on [GitHub](https://github.com/nrcrast/idelia). Reports, ideas, better documentation and code are all
welcome.

## Report a problem

[Open an issue](https://github.com/nrcrast/idelia/issues/new) with:

- what you did, what you expected, and what happened
- the version: `idelia -version`
- your system and terminal, or your browser
- your music server and its version

Don't add your `config.yaml`. It gives access to your music. Look for names and addresses in pictures of the screen,
too.

**If the problem is about security,** don't open an issue, because everyone can read it.
[Report it privately](https://github.com/nrcrast/idelia/security/advisories/new) instead.

## Suggest something

Open an issue before you write code for a new feature. Say what you want to do and why idelia makes it hard.
[Planned](planned.md) has ideas that aren't in idelia.

Small corrections don't need an issue.

## Set up

You need [Go](https://go.dev), in the version in `go.mod` or later, and [mpv](https://mpv.io).

```
git clone https://github.com/nrcrast/idelia
cd idelia
make demo
```

`make demo` starts idelia with an invented library. You don't need a music server, and it doesn't touch your own
settings. It makes no sound.

| Command | What it does |
| --- | --- |
| `make build` | builds `bin/idelia` |
| `make check` | runs all tests, and checks the format and common mistakes |
| `make serve-page` | builds the web player and serves it on your computer |
| `make docs` | builds this documentation and serves it. It needs Ruby and Bundler |
| `make pictures` | draws the pictures in this documentation again |

[Components](components.md) explains the packages.

## Names

Each feature has one name. Use it in the program, the documentation, messages, tests and pull requests.

| Name | What it is | Don't write |
| --- | --- | --- |
| **Suggestions** | music that the user doesn't have, on screen `7` | recommendations, new music, discoveries |
| **This week** | the list of 25 suggested tracks | tracks of the week, weekly list |
| **New releases** | suggested releases, by artists the user likes and by similar artists | |
| **Wishlist**, **wish** | what the user wants, and one item of it | wanted music, favourites |
| **Scan for new files** | what `f` does | find new music |
| **Library** | a music server, Plex or a folder that idelia uses | source, place |
| **Music server** | a server with the Subsonic API, or Plex | the name of one product |
| **idelia server** | `idelia serve` | hub, sync server |
| **Device** | a terminal or browser with idelia | computer, client |
| **Plugin** | a program that works with the idelia server | add-on, extension |
| **Playing**, **Queue**, **Up next** | screen `6`, the list on it, and the part that the user added | play queue |
| **Radio** | music like an artist, album or track | |
| **Station** | a genre and years, saved on Home | |
| **Track** | one piece of music | song |

- A screen, its page in the documentation and its heading have the same name.
- "This computer" is right for files that are only there.
- Commands, settings in the config file, and the calls for plugins keep their names, so that nothing breaks.
  Examples are `idelia suggest`, `hand_over` and `wanted`.
- Add the name of a new feature to this table first. A test looks for some of the names to avoid.

## Change the code

- **Tests:** add one that fails without your change. Most tests in `internal/app` start the real program in a virtual
  terminal, press keys, and read the screen. They need mpv, and no music server.
- **Both players:** a change to the screens also changes the web player. Try both.
- **Dependencies:** ask in an issue before you add one.
- **Larger changes** have a short plan in `openspec/changes`: why, what the program must do, and the steps.

## Change the documentation

The pages are Markdown files in `docs`. The link "Change this page" at the end of each page opens its file on GitHub.

- Describe idelia as it is now.
- Use the [names](#names) above.
- One page is about one feature. Titles and headings have one to four words, because the sidebar shows them.
- Use short sentences and common words.
- Use ordinary Markdown, without HTML.

The pictures come from the program itself. A test fails if a screen no longer looks like its picture. Run
`make pictures` then, and look at the new pictures before you commit them.

## Send a pull request

1. Make a branch in your own copy of the repository.
2. Run `make check`.
3. Open a pull request. Say what changes for the user, and how you tested it.

GitHub runs the tests on Linux and macOS, and checks the links in the documentation.

Your contribution gets the licence of idelia, [GPL-3.0](https://github.com/nrcrast/idelia/blob/main/LICENSE).
