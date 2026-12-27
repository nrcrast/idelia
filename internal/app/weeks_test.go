package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMonday(t *testing.T) {
	for day, want := range map[string]string{"2026-12-21": "2026-12-21", "2026-12-27": "2026-12-21", "2027-01-01": "2026-12-28"} {
		d, _ := time.Parse(time.DateOnly, day)
		if got := monday(d.Add(23 * time.Hour)).Format(time.DateOnly); got != want {
			t.Errorf("%s: %s", day, got)
		}
	}
}

func TestDamagedWeeksArentOverwritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "weeks.json")
	if ws, err := loadWeeks(path, time.Now()); ws != nil || err != nil {
		t.Errorf("no file: %v %v", ws, err)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadWeeks(path, time.Now()); err == nil {
		t.Error("no error")
	}
}
