package suggest

// Week is the list of tracks of one week, as it is kept.
type Week struct {
	Monday string // 2026-12-21
	For    string // whom, and with which settings
	Tracks []Track
}
