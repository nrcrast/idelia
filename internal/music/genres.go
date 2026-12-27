package music

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Genre groups that others are made of or refer to.
const (
	AnyGenre  = "Any genre"
	pop       = "Pop"
	christmas = "Christmas"
	comedy    = "Comedy"
	stage     = "Soundtrack & stage"
)

// genres says which words in a tag, as Fold gives them, put an album in which
// group. A space at the start or end is where a word starts or ends. What is
// in but is overlooked. A tag can belong to several groups.
var genres = []struct {
	name     string
	has, but []string
}{
	{"Hip-hop", []string{"hip hop", "hiphop", " rap ", " trap ", "boom bap", "nerdcore", "folkhop"}, nil},
	{"Metal", []string{"metal ", "stoner"}, nil},
	{"Punk", []string{" punk", "hardcore", " mod "}, []string{"post punk", "folk punk", "alternative punk", "hardcore hip hop"}},
	{"Post-punk & new wave", []string{"post punk", "new wave", "no wave", "minimal wave", "minimal synth", "gothic", "new romantic", "paisley", "dance punk", "synth pop", "synthpop"}, nil},
	{"Emo", []string{" emo ", "post hardcore", "math rock"}, nil},
	{"Lo-fi & slowcore", []string{"lo fi", "lofi", "slowcore", "sadcore", "bedroom", "slacker"}, nil},
	{"Shoegaze & dream pop", []string{"shoegaz", "dream pop", "noise pop", "chillwave"}, nil},
	{"Post-rock & experimental", []string{"post rock", "experimental", "avant", "kraut", "noise rock", " noise ", " abstract ", "space rock", "art music", " drone "}, []string{"noise pop", "experimental hip hop", "abstract hip hop"}},
	{"Psychedelic", []string{"psych", "acid rock", "elephant 6", "new weird"}, nil},
	{"Garage rock", []string{"garage rock", "garage punk", "garage psych", "proto punk", " surf", "pub rock"}, nil},
	{"Indie", []string{" indie", " inde ", "twee", "jangle", "chamber pop", "baroque pop", "flying nun", "sub pop", "flacindie"}, nil},
	{"Alternative & grunge", []string{" altern", " alt ", "alertnative", "altenative", "grunge", "britpop", "brit pop", "madchester"},
		[]string{"alt country", "alternative country", "alternative hip hop", "alternative rb", "alternative dance", "alternative metal"}},
	{"Classic rock", []string{"classic rock", " prog ", "progressive rock", "symphonic rock", "glam", "hard rock", "arena", "heartland", "blues rock", "british invasion", " aor ", "art rock", "soft rock"}, nil},
	{"Rock & roll and oldies", []string{"rock roll", "rock n roll", "rock and roll", "rockabilly", "oldies", "doo wop", "60s pop", "beat music"}, nil},
	{"Folk & singer-songwriter", []string{"folk", "songwriter", "acoustic", "americana", "celtic", " singer "}, []string{"folkhop"}},
	{"Country & Americana", []string{"country", "honky", "cajun", "americana", "bluegrass"}, nil},
	{"Blues", []string{"blues"}, []string{"rhythm and blues", "rhythm blues"}},
	{"Soul, R&B & funk", []string{"soul", " rb ", " rnb ", "randb", "funk", "rhythm and blues", "rhythm blues", "disco", "motown", "gospel"}, nil},
	{"Jazz & swing", []string{"jazz", "swing", "big band", "dixieland", "boogie", "crooner", "bossa", " standards "}, []string{"jazz rap"}},
	{"Electronic & dance", []string{"electro", "electonic", "elektro", " house ", "techno", "ambient", "trip hop", "downtempo", "dance", "drum bass", "drum and bass", " jungle ", "industrial", "big beat", " rave ", "uk garage", " club ", "synth pop", "synthpop", " idm "}, nil},
	{"Reggae & ska", []string{"reggae", " ska ", " dub ", "calypso"}, nil},
	{"World & Latin", []string{" world ", "latin", "african", " afro", "mexican", "ranchera", "bossa", "flamenco", "gypsy", " arab", "turkish", "cuban", "chanson", "francaise", "italian", "desert blues", "raices", "middle east", "maori", "spanish", " asian ", "ye ye"}, nil},
	{stage, []string{"soundtrack", "stage", " musical", "showtunes", "cabaret", "peliculas"}, nil},
	{comedy, []string{"comedy", "humour", "humor", "parody", "pranks"}, nil},
	{christmas, []string{"christmas", "xmas", "chirstmas", " holiday", "kerst"}, nil},
}

// genresOf returns the groups that a tag belongs to. Pop is only for those
// without a closer one, and plain rock has none, as it says so little.
func genresOf(tag string) []string {
	text := " " + Fold(tag) + " "
	var out []string
	for _, g := range genres {
		in := text
		for _, b := range g.but {
			in = strings.ReplaceAll(in, b, "")
		}
		if slices.ContainsFunc(g.has, func(h string) bool { return strings.Contains(in, h) }) {
			out = append(out, g.name)
		}
	}
	if len(out) == 0 && strings.Contains(text, " pop ") {
		return []string{pop}
	}
	return out
}

// Genres returns the groups of each album, by its ID. An album whose tags say
// little gets those that a third of the artist's other albums have.
func Genres(as []Album) map[string][]string {
	known := map[string][]string{} // by tag
	out := make(map[string][]string, len(as))
	tagged := map[string]int{} // albums of an artist that say more
	counts := map[string]map[string]int{}
	says := func(gs []string) bool { return slices.ContainsFunc(gs, func(g string) bool { return g != pop }) }
	for _, al := range as {
		var gs []string
		for _, tag := range al.Genres {
			of, ok := known[tag]
			if !ok {
				of = genresOf(tag)
				known[tag] = of
			}
			for _, g := range of {
				if !slices.Contains(gs, g) {
					gs = append(gs, g)
				}
			}
		}
		out[al.ID] = gs
		if !says(gs) {
			continue
		}
		who := ArtistID(al.Artist)
		if tagged[who]++; counts[who] == nil {
			counts[who] = map[string]int{}
		}
		for _, g := range gs {
			counts[who][g]++
		}
	}
	for _, al := range as {
		who := ArtistID(al.Artist)
		if says(out[al.ID]) || who == ArtistID("Various Artists") {
			continue
		}
		for _, g := range genres {
			if n := counts[who][g.name]; n > 0 && n*3 >= tagged[who] && g.name != christmas && g.name != comedy && g.name != stage {
				out[al.ID] = append(slices.Clone(out[al.ID]), g.name)
			}
		}
	}
	return out
}

// GenreNames returns the names of all groups.
func GenreNames() []string {
	out := []string{pop}
	for _, g := range genres {
		out = append(out, g.name)
	}
	return out
}

// Station is music without an end: like an artist, or of a genre and years.
// The empty one is none.
type Station struct {
	Like  string `json:"like,omitempty"`  // an artist
	Genre string `json:"genre,omitempty"` // a group, or AnyGenre
	From  int    `json:"from,omitempty"`  // the first year; 0 for any
	To    int    `json:"to,omitempty"`    // the last; 0 for any
}

// Is reports whether there is a station.
func (s Station) Is() bool { return s != Station{} }

// Name says what it plays.
func (s Station) Name() string {
	if s.Like != "" {
		return "Like " + s.Like
	}
	if y := s.Years(); y != "" {
		return s.Genre + ", " + y
	}
	return s.Genre
}

// Years returns such as "1978–1986", or nothing for any.
func (s Station) Years() string {
	switch {
	case s.From == 0 && s.To == 0:
		return ""
	case s.From == s.To:
		return strconv.Itoa(s.From)
	case s.To == 0:
		return fmt.Sprintf("since %d", s.From)
	case s.From == 0:
		return fmt.Sprintf("until %d", s.To)
	}
	return fmt.Sprintf("%d–%d", s.From, s.To)
}

// Has reports whether a station of a genre plays an album that is in these
// groups. Christmas and comedy only play in their own.
func (s Station) Has(al Album, groups []string) bool {
	if s.From != 0 || s.To != 0 {
		if al.Year == 0 || al.Year < s.From || s.To != 0 && al.Year > s.To {
			return false
		}
	}
	for _, apart := range []string{christmas, comedy} {
		if s.Genre != apart && slices.Contains(groups, apart) {
			return false
		}
	}
	return s.Genre == AnyGenre || slices.Contains(groups, s.Genre)
}

// ParseYears reads such as "1978-1986", "1980s", "80s", "1991", "1990-" or
// "-1970".
func ParseYears(text string) (from, to int, ok bool) {
	text = strings.NewReplacer("–", "-", " ", "", "to", "-").Replace(strings.ToLower(text))
	year := func(s string) (int, bool) {
		n, err := strconv.Atoi(s)
		return n, err == nil && len(s) == 4 && n >= 1000
	}
	if d, is := strings.CutSuffix(text, "s"); is {
		if len(d) == 2 && d >= "30" {
			d = "19" + d
		} else if len(d) == 2 {
			d = "20" + d
		}
		n, good := year(d)
		return n, n + 9, good && n%10 == 0
	}
	a, b, span := strings.Cut(text, "-")
	if !span {
		n, good := year(a)
		return n, n, good
	}
	good, fine := true, true
	if a != "" {
		from, good = year(a)
	}
	if b != "" {
		to, fine = year(b)
	}
	return from, to, good && fine && (a != "" || b != "") && (b == "" || from <= to)
}
