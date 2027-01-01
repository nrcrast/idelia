package player

import (
	"encoding/json"
	"iter"
)

// link is the connection to what plays: mpv, or in a page its stand-in, which
// understands the commands that idelia uses and says the same.
type link interface {
	// send gives a command: its name and arguments, or one map with names for
	// them. reply, if not nil, is what to do with its answer.
	send(reply func(message), command ...any)
	// load is send for a track, which plays now ("replace") or after the
	// current one ("append-play").
	// untold is what to add to a file that has no ReplayGain values, in
	// decibels.
	load(reply func(message), it *item, src, how, gain string, untold float64)
	// reply returns what to do with the answer msg, or nil.
	reply(msg message) func(message)
	// messages yields what is said until the connection ends.
	messages() iter.Seq[message]
	close()
}

// message is anything mpv says: an event, or the reply to a command.
type message struct {
	Event     string  `json:"event"`
	Entry     int64   `json:"playlist_entry_id"`
	Reason    string  `json:"reason"`
	FileError string  `json:"file_error"`
	Name      string  `json:"name"`
	Data      payload `json:"data"`
	RequestID int     `json:"request_id"`
}

// payload is a value of the kinds idelia uses; other kinds leave it empty.
type payload struct {
	Bool   *bool
	Number *float64
	Text   string
	Entry  int64 // the playlist entry a loadfile made
}

func (d *payload) UnmarshalJSON(b []byte) error {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	switch v := v.(type) {
	case bool:
		d.Bool = &v
	case float64:
		d.Number = &v
	case string:
		d.Text = v
	case map[string]any:
		if n, ok := v["playlist_entry_id"].(float64); ok {
			d.Entry = int64(n)
		}
	}
	return nil
}
