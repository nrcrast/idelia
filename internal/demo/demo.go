// Package demo has an invented library, for pictures of idelia and for trying
// it out. None of the artists exist, and the music is silence.
package demo

import (
	"fmt"
	"strings"
	"time"

	"github.com/nrcrast/idelia/internal/subsonictest"
)

// album describes an album in short: its tracks are "title m:ss", one in each
// line.
type album struct {
	id, artist, title string
	year              int
	genre             string
	added             string // a day
	plays             int
	played            string // a day
	suffix            string
	tracks            string
}

// The days are long ago, so that idelia always writes them in the same way.
var albums = []album{
	{"lanterns", "Mirrorfen", "Lanterns for the Tide", 2019, "Ambient", "2024-03-02", 412, "2025-11-20", "flac",
		"Harbour, Before Dawn 4:12|Lanterns 5:03|The Ferry Sleeps 3:47|Salt Meadow 6:20|Undertow, Slowly 4:38|All the Lights at Once 7:11"},
	{"cartography", "Mirrorfen", "Slow Cartography", 2022, "Ambient", "2024-05-11", 96, "2025-11-08", "flac",
		"Contour 3:58|Every River Has a Name 5:26|Scale 1:25000 4:44|Folded Twice 3:31|The Empty Corner 6:02"},
	{"paper", "Ottoline Vesk", "Paper Weather", 2016, "Folk", "2024-02-17", 288, "2025-10-30", "flac",
		"Kites 2:58|Paper Weather 3:41|Aunt Clover's Radio 3:12|Umbrella Year 4:05|A Small Brass Key 2:49|Thaw 3:55|Goodnight, Postman 3:20"},
	{"orchard", "Ottoline Vesk", "The Long Orchard", 2021, "Folk", "2025-01-09", 131, "2025-11-15", "flac",
		"Ladder 3:07|Wasps in October 3:44|The Long Orchard 5:12|Windfall 2:38|Cider Moon 4:19"},
	{"observatory", "Nine Quiet Machines", "Night Shift at the Observatory", 2018, "Electronic", "2024-08-21", 204, "2025-11-02", "flac",
		"Dome Opens 2:31|Night Shift 5:48|Drift Correction 4:27|Coffee at Four 3:36|Ghost in the Mirror 6:09|Dome Closes 2:12"},
	{"salt", "The Harbour Lamps", "Salt & Signal", 2014, "Indie Rock", "2024-04-04", 167, "2024-06-12", "mp3",
		"Signal Fire 3:22|Breakwater 3:51|Left at the Lighthouse 4:03|Salt 2:57|Rope and Tar 3:39|Last Bus to the Pier 4:46"},
	{"window", "The Harbour Lamps", "Every Window Lit", 2020, "Indie Rock", "2025-02-14", 58, "2025-09-27", "flac",
		"Every Window Lit 3:33|Fourth Floor 3:08|Curtains 4:14|Neighbours 2:55|Power Cut 5:21"},
	{"bright", "Pola Grint", "Bright Enough", 2023, "Pop", "2025-03-30", 75, "2025-10-11", "mp3",
		"Bright Enough 3:02|Sugar Static 2:47|Taxi Window 3:26|Say It Backwards 3:11|Glitter Tax 2:59"},
	{"rust", "Tin Orchard", "Rust Hymns", 2011, "Rock", "2024-01-20", 0, "", "flac",
		"Hymn for a Gate 4:01|Oxide 3:27|Wheelbarrow Blues 4:50|Nails 2:33|The Barn Is Listening 6:42"},
	{"sideways", "Velvet Abacus", "Counting Sideways", 2008, "Jazz", "2024-07-07", 143, "2025-10-19", "flac",
		"Seven, Almost 5:16|Sideways 4:42|Beads 3:58|Carry the One 6:31|Remainder 7:04"},
	{"north", "Ilse Marrow", "North of Sleep", 2017, "Classical", "2024-09-15", 88, "2025-11-11", "flac",
		"Prelude with Snow 3:14|North of Sleep 8:22|Little Engine 2:40|Interval 4:36|The Hour Before 6:55"},
	{"voltage", "Copper Static", "Voltage Garden", 2015, "Electronic", "2024-10-01", 119, "2025-10-05", "mp3",
		"Seedling 3:49|Voltage Garden 4:58|Greenhouse Hum 5:33|Pollen Circuit 4:07|Night Watering 6:18"},
	{"minutes", "Low Tide Bureau", "Minutes of the Sea", 2013, "Post-Rock", "2024-11-23", 64, "2025-08-16", "flac",
		"Roll Call 2:20|Item One: The Moon 9:14|Any Other Business 7:38|Adjourned 5:02"},
	{"chairs", "Juno Bracken Trio", "Three Chairs", 2010, "Jazz", "2025-04-18", 51, "2025-09-09", "flac",
		"Tuning Up 1:58|Three Chairs 5:47|Borrowed Tie 4:29|The Kettle Solo 6:13|One for the Stairs 5:05"},
	{"forecasts", "Glass Almanac", "Forecasts", 2024, "Dream Pop", "2025-05-25", 37, "2025-11-18", "flac",
		"Mild, Later Blue 4:08|Barometer 3:35|Ninety Percent Chance 4:22|Fog Lifting 5:10"},
	{"scaffold", "Kestrel Yard", "Scaffold Songs", 2012, "Hip-Hop", "2024-12-12", 46, "2025-07-21", "mp3",
		"Foundations 2:52|Hard Hat 3:18|Level Three 3:40|Crane Season 3:29|Topping Out 4:11"},
}

// The first track of Lanterns for the Tide.
var words = []subsonictest.Line{
	{At: 8 * time.Second, Text: "The harbour holds its breath tonight"},
	{At: 15 * time.Second, Text: "The water and the sky are one"},
	{At: 22 * time.Second, Text: "We hang a lantern on the rail"},
	{At: 29 * time.Second, Text: "and wait for morning to be done"},
	{At: 40 * time.Second, Text: "Row out, row out, and leave no wake"},
	{At: 47 * time.Second, Text: "The gulls are sleeping on the mast"},
	{At: 54 * time.Second, Text: "Whatever drifted in the dark"},
	{At: 61 * time.Second, Text: "is coming home to us at last"},
	{At: 72 * time.Second, Text: "One light for every boat we knew"},
	{At: 79 * time.Second, Text: "One light for every name we lost"},
	{At: 86 * time.Second, Text: "And one for you, and one for you"},
	{At: 93 * time.Second, Text: "however wide the water was"},
}

// Cover returns the cover of an album, by its ID.
func Cover(id string) []byte { return cover(id) }

// Albums returns the ID of each album by its title.
func Albums() map[string]string {
	out := map[string]string{}
	for _, a := range albums {
		out[a.title] = a.id
	}
	return out
}

// Start runs a music server with the library. The caller closes it.
func Start() *subsonictest.Server {
	var as []subsonictest.Album
	for _, a := range albums {
		x := subsonictest.Album{ID: a.id, Title: a.title, Artist: a.artist, Year: a.year, Genres: []string{a.genre}, Suffix: a.suffix,
			Created: day(a.added), Plays: a.plays, Played: day(a.played), Cover: cover(a.id)}
		for t := range strings.SplitSeq(a.tracks, "|") {
			at := strings.LastIndex(t, " ")
			var m, s int
			_, _ = fmt.Sscanf(t[at:], "%d:%d", &m, &s)
			x.Tracks = append(x.Tracks, t[:at])
			x.Lengths = append(x.Lengths, time.Duration(m*60+s)*time.Second)
		}
		if a.id == "lanterns" {
			x.Lyrics = words
		}
		as = append(as, x)
	}
	s := subsonictest.Start(3*time.Minute, as...)
	s.SetPlaylists(
		subsonictest.Playlist{ID: "late", Name: "Late trains", Tracks: []string{"observatory-2", "lanterns-2", "window-5", "sideways-5", "voltage-5", "north-2"}},
		subsonictest.Playlist{ID: "sunday", Name: "Sunday kitchen", Tracks: []string{"paper-1", "chairs-4", "orchard-5", "bright-3", "paper-7", "sideways-2", "forecasts-1"}},
		subsonictest.Playlist{ID: "work", Name: "No words", Tracks: []string{"cartography-2", "north-4", "minutes-2", "observatory-3", "lanterns-4"}},
		subsonictest.Playlist{ID: "most", Name: "Most played", ReadOnly: true, Tracks: []string{"lanterns-1", "paper-2", "observatory-2", "salt-1", "sideways-1"}},
	)
	all := []string{"Mirrorfen", "Nine Quiet Machines", "Copper Static", "Ilse Marrow", "Low Tide Bureau", "Glass Almanac", "Ottoline Vesk", "The Harbour Lamps", "Juno Bracken Trio", "Velvet Abacus", "Pola Grint", "Tin Orchard"}
	for _, a := range all {
		s.SetSimilar(a, all...)
	}
	return s
}

func day(s string) time.Time {
	t, _ := time.Parse(time.DateOnly, s)
	if t.IsZero() {
		return t
	}
	return t.Add(10 * time.Hour) // the same day nearly everywhere
}
