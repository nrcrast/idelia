---
title: Contributing
nav_order: 9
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

## Change the code

- **Tests:** add one that fails without your change. Most tests in `internal/app` start the real program in a virtual
  terminal, press keys, and read the screen. They need mpv, and no music server.
- **Both players:** a change to the screens also changes the web player. Try both.
- **Music servers:** write "music server" in the program, not the name of one.
- **Dependencies:** ask in an issue before you add one.
- **Larger changes** have a short plan in `openspec/changes`: why, what the program must do, and the steps.

## Change the documentation

The pages are Markdown files in `docs`. The link "Change this page" at the end of each page opens its file on GitHub.

- Describe idelia as it is now.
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
