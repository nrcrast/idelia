package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/nrcrast/idelia/internal/share"
)

func TestDecodeCleans(t *testing.T) {
	const bad = `\u001b]52;c;eA==\u0007\u009b`
	in := `{"version":1,"done":["` + bad + `"],"trouble":"é` + bad + `","shared":{"Reactions":{"No":["` + bad + `"],"Wishes":[{"Artist":"A` + bad + `","Qobuz":"` + bad + `"}]},
		"Stations":[{"Genre":"` + bad + `","From":1990}],"Suggestions":{"Without":["` + bad + `"]}},
		"made":"2026-12-30T10:00:00Z","lists":{"Note":"` + bad + `","Week":[{"Title":"T` + bad + `","Artist":"` + bad + `"}],"Artists":[{"Name":"` + bad + `","Because":[{"Name":"` + bad + `"}]}]}}`
	var a share.Reply
	if err := Decode([]byte(in), &a); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(a)
	for _, c := range []string{`\u001b`, `\u0007`, "\u009b"} {
		if strings.Contains(string(b), c) {
			t.Errorf("%q stays in %s", c, b)
		}
	}
	if a.Lists == nil || a.Lists.Week[0].Title != "T]52;c;eA==" || !strings.HasPrefix(a.Trouble, "é") || a.Made.IsZero() || a.Shared.Stations[0].From != 1990 {
		t.Errorf("%+v", a)
	}
	m := map[string]any{}
	if err := Decode([]byte(`{"k`+bad+`":["`+bad+`x",1,null]}`), &m); err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(m); string(b) != `{"k]52;c;eA==":["]52;c;eA==x",1,null]}` {
		t.Errorf("%s", b)
	}
}
