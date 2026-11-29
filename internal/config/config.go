// Package config stores user settings in DataDir()/config.json.
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"findbooks/internal/platform"
)

type Config struct {
	Lang string `json:"lang,omitempty"`
	// MainDir is where new books go ("" - the default); MainVolume is the disk
	// it was on when chosen.
	MainDir    string `json:"main_dir,omitempty"`
	MainVolume string `json:"main_volume,omitempty"`
	// PhoneZip is whether FB2 goes to the phone in a zip; nil - yes.
	PhoneZip *bool `json:"phone_zip,omitempty"`
}

// ZipForPhone tells whether FB2 goes to the phone in a zip.
func (c Config) ZipForPhone() bool { return c.PhoneZip == nil || *c.PhoneZip }

var updating sync.Mutex

// Update changes the settings. Changes of one process do not overwrite each
// other.
func Update(change func(*Config)) error {
	updating.Lock()
	defer updating.Unlock()
	c, err := Load()
	if err != nil {
		return err
	}
	change(&c)
	return Save(c)
}

// Path returns the location of config.json.
func Path() (string, error) {
	dir, err := platform.DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// Load reads the settings. A missing or unreadable file yields defaults.
func Load() (Config, error) {
	p, err := Path()
	if err != nil {
		return Config{}, err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return Config{}, nil
	}
	var c Config
	if json.Unmarshal(data, &c) != nil {
		return Config{}, nil
	}
	return c, nil
}

// Save writes the settings atomically.
func Save(c Config) error {
	p, err := Path()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), "config-*.tmp")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), p); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}
