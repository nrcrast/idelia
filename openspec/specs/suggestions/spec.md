# suggestions Specification

## Purpose

Shows lists of music that the user doesn't have, and what can be done with it.

## Requirements

### Requirement: Lists of suggestions
idelia SHALL show tracks for the week, new releases and new artists that the user doesn't have, each with the user's artists that led to it. The week's tracks SHALL stay for the week unless the settings change. If the services can't be asked, the last lists SHALL stay.

#### Scenario: Before it is switched on
- **WHEN** there is no ListenBrainz user name
- **THEN** no service is asked, and the screen says what is needed and what ListenBrainz learns

### Requirement: Answers to suggestions
The user SHALL be able to put a suggestion on a wishlist, and to say that they know the artist or aren't interested. Those SHALL not be shown again, also after a new start and by the command. The last answer SHALL be possible to take back. Wishes SHALL go away once they are in the library.

#### Scenario: A release by a liked artist
- **WHEN** the user isn't interested in one new release
- **THEN** only that release goes away, not the artist

### Requirement: Opening a suggestion
idelia SHALL open a search for the suggestion on Qobuz in the browser, and show the address if none opens. An album that is in the library by now SHALL play instead.

#### Scenario: No browser
- **WHEN** no browser can be opened
- **THEN** idelia shows the address
