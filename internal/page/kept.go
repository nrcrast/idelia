package page

import (
	"io/fs"

	"gopkg.in/yaml.v3"

	"github.com/nrcrast/idelia/internal/config"
)

// Storage keeps texts by name. An empty one is none.
type Storage interface {
	Get(name string) string
	Set(name, text string) error
}

// Kept is what a browser keeps: some of it for the tab, some for longer. Keys
// and logins stay longer only if the user wants that.
type Kept struct{ Tab, Browser Storage }

const (
	configName = "config"
	queueName  = "queue"
	sharedName = "shared" // with an idelia server
	stayName   = "stay"
)

// Stays reports whether keys and logins stay after the tab is closed.
func (k Kept) Stays() bool { return k.Browser.Get(stayName) == "yes" }

// Stay changes that.
func (k Kept) Stay(on bool) error {
	text := ""
	if on {
		text = "yes"
	}
	c, err := k.Config()
	if err != nil {
		return err
	}
	if err := k.Browser.Set(stayName, text); err != nil {
		return err
	}
	if !on {
		if err := k.Browser.Set(sharedName, ""); err != nil {
			return err
		}
	} else if err := k.Browser.Set(sharedName, k.Tab.Get(sharedName)); err != nil {
		return err
	}
	return k.Save(c)
}

func (k Kept) get(name string) string {
	if s := k.Tab.Get(name); s != "" {
		return s
	}
	return k.Browser.Get(name)
}

// Config returns the settings.
func (k Kept) Config() (c config.Config, err error) {
	return c, yaml.Unmarshal([]byte(k.get(configName)), &c)
}

// Save keeps the settings.
func (k Kept) Save(c config.Config) error {
	all, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	if err := k.Tab.Set(configName, string(all)); err != nil {
		return err
	}
	if !k.Stays() {
		c.Libraries, c.Server.Key, c.ListenBrainz, c.Suggestions = nil, "", "", config.Suggestions{}
		if all, err = yaml.Marshal(c); err != nil {
			return err
		}
	}
	return k.Browser.Set(configName, string(all))
}

// Queue returns the queue as it was saved, or nothing.
func (k Kept) Queue() []byte { return []byte(k.get(queueName)) }

// SaveQueue keeps the queue.
func (k Kept) SaveQueue(b []byte) error {
	if err := k.Tab.Set(queueName, string(b)); err != nil {
		return err
	}
	return k.Browser.Set(queueName, string(b))
}

// shared keeps the copy of what an idelia server has.
type shared struct{ Kept }

func (s shared) Load() ([]byte, error) {
	if b := s.get(sharedName); b != "" {
		return []byte(b), nil
	}
	return nil, fs.ErrNotExist
}

func (s shared) Save(b []byte) error {
	if err := s.Tab.Set(sharedName, string(b)); err != nil || !s.Stays() {
		return err
	}
	return s.Browser.Set(sharedName, string(b))
}

func (s shared) forget() error {
	if err := s.Tab.Set(sharedName, ""); err != nil {
		return err
	}
	return s.Browser.Set(sharedName, "")
}
