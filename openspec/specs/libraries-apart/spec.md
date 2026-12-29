# libraries-apart Specification

## Purpose

Keeps libraries with music that the user only tries apart from their own.

## Requirements

### Requirement: One library of a server
A library in the config SHALL be able to name one of a server's libraries. Its albums, artists, search results and random tracks SHALL then come only from there. A name the server doesn't have SHALL be reported with those it has.

#### Scenario: Two from one server
- **WHEN** two libraries in the config name different libraries of one server
- **THEN** each shows only its own music

### Requirement: Libraries kept apart
Music in a library marked as apart SHALL NOT be in the mixed view, on Home, in shuffled or radio music or in stations. It SHALL NOT count as owned: suggestions, wishes and new releases ignore it. The user SHALL be able to choose the library by itself, and play and search it like any other.

#### Scenario: Shuffle everything
- **WHEN** the user shuffles everything
- **THEN** no track of a library kept apart plays

#### Scenario: A single track to try
- **WHEN** one track of an album is in a library kept apart, and the album is on the wishlist
- **THEN** the wish stays

### Requirement: Wish for an album from there
In a library kept apart, `w` SHALL put the album of the selected track or album on the wishlist, or take it off.

#### Scenario: Weeks later
- **WHEN** the user likes a track that came weeks ago and presses `w`
- **THEN** its album is on the wishlist
