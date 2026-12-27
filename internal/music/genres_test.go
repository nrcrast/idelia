package music

import (
	"fmt"
	"slices"
	"testing"
)

func TestGenresOf(t *testing.T) {
	for tag, want := range map[string]string{
		"Hip Hop": "[Hip-hop]", "rap": "[Hip-hop]", "Hip-Hop": "[Hip-hop]", "Rock": "[]", "Pop": "[Pop]", "Power Pop": "[Pop]",
		"Indie Pop": "[Indie]", "Post-Punk": "[Post-punk & new wave]", "Folk Punk": "[Folk & singer-songwriter]", "Pop Punk": "[Punk]",
		"Alternative & Punk": "[Alternative & grunge]", "Alternatif et Indé": "[Indie Alternative & grunge]", "R&B": "[Soul, R&B & funk]",
		"Rhythm And Blues": "[Soul, R&B & funk]", "Rock 'n' Roll": "[Rock & roll and oldies]", "Rock & Roll": "[Rock & roll and oldies]",
		"Alt. Country": "[Country & Americana]", "Post-Hardcore": "[Punk Emo]", "Trap": "[Hip-hop]", "Uk Garage": "[Electronic & dance]",
		"Lo-Fi": "[Lo-fi & slowcore]", "Hardcore Hip Hop": "[Hip-hop]", "Unknown": "[]", "": "[]", "Modern Classical": "[]", "Christmas Music": "[Christmas]",
	} {
		if got := fmt.Sprint(genresOf(tag)); got != want {
			t.Errorf("%q is in %s, want %s", tag, got, want)
		}
	}
}

func TestGenresFromOtherAlbums(t *testing.T) {
	al := func(id, artist string, tags ...string) Album { return Album{ID: id, Artist: artist, Genres: tags} }
	g := Genres([]Album{al("1", "A", "Shoegaze"), al("2", "A", "Shoegaze", "Rock"), al("3", "A", "Shoegaze", "Emo"), al("4", "A", "Shoegaze"),
		al("5", "A", "Rock"), al("6", "A"), al("7", "A", "Christmas"), al("8", "Various Artists", "Blues"), al("9", "Various Artists"), al("10", "B", "Pop")})
	for id, want := range map[string]string{"5": "[Shoegaze & dream pop]", "6": "[Shoegaze & dream pop]", "7": "[Christmas]", "9": "[]", "10": "[Pop]"} {
		if got := fmt.Sprint(g[id]); got != want {
			t.Errorf("album %s is in %s, want %s", id, got, want)
		}
	}
}

func TestStation(t *testing.T) {
	al := Album{Year: 1980}
	for _, c := range []struct {
		s      Station
		groups []string
		want   bool
		name   string
	}{
		{Station{Genre: "Punk", From: 1978, To: 1986}, []string{"Punk"}, true, "Punk, 1978–1986"},
		{Station{Genre: "Punk", From: 1981}, []string{"Punk"}, false, "Punk, since 1981"},
		{Station{Genre: "Punk", To: 1980}, []string{"Emo"}, false, "Punk, until 1980"},
		{Station{Genre: AnyGenre, From: 1980, To: 1980}, nil, true, "Any genre, 1980"},
		{Station{Genre: AnyGenre}, []string{christmas}, false, "Any genre"},
		{Station{Genre: christmas}, []string{"Folk", christmas}, true, "Christmas"},
	} {
		if got := c.s.Has(al, c.groups); got != c.want || c.s.Name() != c.name {
			t.Errorf("%s: %v, want %v", c.s.Name(), got, c.want)
		}
	}
	if (Station{Genre: "Punk", To: 1990}).Has(Album{}, []string{"Punk"}) {
		t.Error("an album without a year is in a station with years")
	}
	if !slices.Contains(GenreNames(), christmas) {
		t.Error("no Christmas")
	}
}

func TestParseYears(t *testing.T) {
	for text, want := range map[string]string{
		"1978-1986": "1978 1986 true", "1978 – 1986": "1978 1986 true", "1980s": "1980 1989 true", "80s": "1980 1989 true", "00s": "2000 2009 true",
		"1991": "1991 1991 true", "1990-": "1990 0 true", "-1970": "0 1970 true",
	} {
		if from, to, ok := ParseYears(text); fmt.Sprint(from, to, ok) != want {
			t.Errorf("%q: %d %d %v, want %s", text, from, to, ok, want)
		}
	}
	for _, text := range []string{"", "-", "1986-1978", "86", "1985s", "abc", "1978-1986-1990"} {
		if from, to, ok := ParseYears(text); ok {
			t.Errorf("%q is %d to %d", text, from, to)
		}
	}
}
