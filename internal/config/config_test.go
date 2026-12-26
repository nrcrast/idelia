package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSaveAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "idelia", "config.yaml")
	if c, err := Load(path); err != nil || len(c.Libraries) != 0 {
		t.Fatalf("missing file: %+v %v", c, err)
	}
	want := Config{Theme: "nord", Libraries: []Library{{Name: "Home: \"x\"", Type: TypeSubsonic, URL: "http://nas:4533", User: "me", Salt: "s", Token: "t"}}}
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	if got, err := Load(path); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v %v", got, err)
	}
	if i, err := os.Stat(path); err != nil || i.Mode().Perm() != 0o600 {
		t.Errorf("mode %v %v", i.Mode(), err)
	}
}

func TestFreeName(t *testing.T) {
	c := Config{Libraries: []Library{{Name: "Music"}, {Name: "Music 2"}}}
	if a, b := c.FreeName("Music"), c.FreeName("Other"); a != "Music 3" || b != "Other" {
		t.Errorf("%q %q", a, b)
	}
}

func TestBadFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.yaml")
	for body, want := range map[string]string{"libraries: [": "can't be read", "libraries: [{type: tape}]": `unknown type "tape"`,
		"libraries: [{type: folder, name: A}, {type: folder, name: A}]": "library 2 needs a name"} {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", body, err)
		}
	}
}
