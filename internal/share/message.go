package share

import (
	"time"

	"github.com/nrcrast/idelia/internal/suggest"
)

// Request is what a device sends.
type Request struct {
	Version  int      `json:"version"`
	Computer string   `json:"computer"`
	Changes  []Change `json:"changes"`
	// Weeks are the lists it made before it joined.
	Weeks []suggest.Week `json:"weeks,omitempty"`
	Have  time.Time      `json:"have,omitzero"`   // when the lists it has were made
	Again bool           `json:"again,omitempty"` // make them now
}

// Reply is the answer.
type Reply struct {
	Version int            `json:"version"`
	Server  string         `json:"server,omitempty"` // its ID
	Done    []string       `json:"done"`
	Unknown []string       `json:"unknown,omitempty"` // changes from a newer idelia
	Shared  Shared         `json:"shared"`
	Made    time.Time      `json:"made,omitzero"`
	Lists   *suggest.Lists `json:"lists,omitempty"`  // if the device has others
	Making  bool           `json:"making,omitempty"` // new lists; ask again soon
	Trouble string         `json:"trouble,omitempty"`
	// Fetched is how far programs are with what is wanted.
	Fetched []suggest.Fetched `json:"fetched,omitempty"`
}
