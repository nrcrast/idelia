package demo

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/nrcrast/idelia/internal/music"
)

// User is the name that ListenBrainz knows.
const User = "demo"

// fresh are artists to suggest, each with the titles of two tracks and an album.
var fresh = [][4]string{
	{"Saltmarsh Choir", "Reeds", "Tidal Bell", "Low Water Hymnal"},
	{"Orrin Fell", "Snow on the Antenna", "Second Ridge", "Weather Station"},
	{"The Paper Cranes Society", "Fold Here", "A Thousand and One", "Instructions"},
	{"Marit Solbakk", "Blue Hour", "Ferry Queue", "Fjordlys"},
	{"Hollow Meridian", "Zero Longitude", "Dusk Line", "Prime"},
	{"Tamsin & the Tall Grass", "Meadow Talk", "Long Grass", "Field Notes"},
	{"Echo Carpentry", "Dovetail", "Sawdust Waltz", "Joinery"},
	{"Night Bus Atlas", "N29", "Top Deck, Front Seat", "Zones 1 to 6"},
	{"Fen & Ember", "Peat Smoke", "Will-o'-the-Wisp", "Marshlight"},
	{"Calder Voss", "Mobile No. 4", "Counterweight", "Balance"},
	{"Little Turbines", "Wind Farm Lullaby", "Blades", "Offshore"},
	{"Anselm Rook", "Castling", "Endgame, Slowly", "Black to Move"},
	{"Velour Transit", "Platform Soul", "Mind the Gap Year", "Interchange"},
	{"Ada Quill", "Inkwell", "Margin Notes", "Marginalia"},
	{"Distant Kitchens", "Steam", "Two Spoons", "Supper Club"},
	{"Roan Halloway", "Lantern Jaw", "Old Coat", "Hand-Me-Downs"},
	{"Static Herbarium", "Pressed Fern", "Specimen", "Flora in Mono"},
	{"The Lower Case", "ampersand", "comma, comma", "no capitals"},
	{"Birch Telegraph", "Dot Dash Birch", "Relay", "Morse for Trees"},
	{"Coral Minute", "Reef Time", "Snorkel", "Sixty Seconds Under"},
}

var genres = []string{"ambient", "folk", "dream pop", "electronic", "jazz", "indie rock", "post-rock"}

// Releases lists the new releases: artist, title, and how many days from now.
var Releases = []struct {
	Artist, Title string
	Days          int
}{
	{"Mirrorfen", "The Map Room", -6},
	{"Ottoline Vesk", "Letters to a Greenhouse", 21},
	{"Nine Quiet Machines", "Standby", -18},
	{"Hollow Meridian", "Antipodes", -11},
	{"Echo Carpentry", "Second Fix", 9},
}

func id(name string) string { return strings.ReplaceAll(music.Fold(name), " ", "-") }

// ListenBrainz answers like the service, for a user with the library's taste.
func ListenBrainz(now func() time.Time) http.Handler {
	type m = map[string]any
	plays := map[string]int{}
	var mine []string
	for _, a := range albums {
		if plays[a.artist] == 0 {
			mine = append(mine, a.artist)
		}
		plays[a.artist] += a.plays
	}
	slices.SortStableFunc(mine, func(a, b string) int { return plays[b] - plays[a] })
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var v any
		switch p := r.URL.Path; {
		case strings.HasSuffix(p, "/listens"):
			v = m{"payload": m{"listens": []any{m{"listened_at": 1}}}}
		case strings.HasPrefix(p, "/1/stats/user/"):
			var as []any
			for _, a := range mine {
				if plays[a] > 0 {
					as = append(as, m{"artist_mbid": id(a), "artist_name": a, "listen_count": plays[a]})
				}
			}
			v = m{"payload": m{"total_artist_count": len(as), "to_ts": now().Unix(), "artists": as}}
		case p == "/similar-artists/json":
			// Two or three of the user's artists lead to each new one.
			var q []struct {
				IDs []string `json:"artist_mbids"`
			}
			_ = json.NewDecoder(r.Body).Decode(&q)
			as := []any{}
			for i, x := range fresh {
				for n, of := range [...]int{i, i + 1, i + 4} {
					if len(q) > 0 && len(q[0].IDs) > 0 && q[0].IDs[0] == id(mine[of%len(mine)]) {
						as = append(as, m{"artist_mbid": id(x[0]), "name": x[0], "score": 100 - 30*n})
					}
				}
			}
			v = as
		case p == "/1/popularity/artist":
			var as []any
			for i, x := range fresh {
				as = append(as, m{"artist_mbid": id(x[0]), "total_user_count": 24_000 + 700*i})
			}
			v = as
		case p == "/1/metadata/artist/":
			var as []any
			for i, x := range fresh {
				as = append(as, m{"artist_mbid": id(x[0]), "tag": m{"artist": []any{m{"tag": genres[i%len(genres)], "genre_mbid": "g"}}}})
			}
			v = as
		case strings.HasPrefix(p, "/1/lb-radio/artist/"):
			a := strings.TrimPrefix(p, "/1/lb-radio/artist/")
			v = m{a: []any{m{"recording_mbid": a + "+1", "total_listen_count": 90}, m{"recording_mbid": a + "+2", "total_listen_count": 60}}}
		case p == "/1/metadata/recording/":
			out := m{}
			for i, x := range fresh {
				for n := range 2 {
					year := 2009 + i*7%16
					out[fmt.Sprintf("%s+%d", id(x[0]), n+1)] = m{"recording": m{"name": x[1+n], "first_release_date": fmt.Sprint(year, "-01-01"), "length": 180_000 + 7_000*i},
						"release": m{"name": x[3], "year": year}}
				}
			}
			v = out
		case p == "/1/explore/fresh-releases/":
			var rs []any
			for _, x := range Releases {
				rs = append(rs, m{"release_group_mbid": id(x.Title), "artist_mbids": []string{id(x.Artist)}, "artist_credit_name": x.Artist, "release_name": x.Title,
					"release_group_primary_type": "Album", "release_date": now().AddDate(0, 0, x.Days).Format(time.DateOnly)})
			}
			v = m{"payload": m{"releases": rs}}
		default:
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(v)
	})
}
