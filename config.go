package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Config is the user's routing setup, stored as JSON in
// %APPDATA%\SlicerHandoff\config.json and edited with the settings window.
type Config struct {
	Slicers []Slicer `json:"slicers"`
	Rules   []Rule   `json:"rules"`
	Default string   `json:"default"` // slicer name used when no rule matches
}

// Slicer is a program that can open .3mf files.
type Slicer struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// Rule sends a file to a slicer when a field contains some words.
type Rule struct {
	When     string `json:"when"`     // FieldPrinter or FieldFilename
	Contains string `json:"contains"` // whole words, case-insensitive
	OpenIn   string `json:"openIn"`   // a Slicer.Name
}

// knownSlicer describes a slicer we can find automatically, plus the rules
// added for it in a fresh setup.
type knownSlicer struct {
	name  string
	path  []string // relative to Program Files or %LOCALAPPDATA%\Programs
	rules []Rule
}

var knownSlicers = []knownSlicer{
	{"Bambu Studio", []string{"Bambu Studio", "bambu-studio.exe"},
		[]Rule{{FieldPrinter, "Bambu", "Bambu Studio"}}},
	{"Snapmaker Orca", []string{"Snapmaker_Orca", "snapmaker-orca.exe"},
		[]Rule{{FieldPrinter, "Snapmaker", "Snapmaker Orca"}, {FieldFilename, "U1", "Snapmaker Orca"}}},
	{"PrusaSlicer", []string{"Prusa3D", "PrusaSlicer", "prusa-slicer.exe"},
		[]Rule{{FieldPrinter, "Prusa", "PrusaSlicer"}}},
	{"OrcaSlicer", []string{"OrcaSlicer", "orca-slicer.exe"}, nil},
}

// DetectSlicers returns the known slicers installed under any of baseDirs.
func DetectSlicers(baseDirs []string) []Slicer {
	var found []Slicer
	for _, k := range knownSlicers {
		for _, base := range baseDirs {
			p := filepath.Join(append([]string{base}, k.path...)...)
			if isFile(p) {
				found = append(found, Slicer{k.name, p})
				break
			}
		}
	}
	return found
}

// DefaultConfig builds a starting setup from the slicers that were found:
// each gets its usual rules, and the first one found is the default.
func DefaultConfig(found []Slicer) Config {
	c := Config{Slicers: found}
	if len(found) > 0 {
		c.Default = found[0].Name
	}
	for _, k := range knownSlicers {
		if c.Slicer(k.name) != nil {
			c.Rules = append(c.Rules, k.rules...)
		}
	}
	return c
}

// LoadConfig reads the config file. If it doesn't exist, ok is false and the
// caller should fall back to DefaultConfig.
func LoadConfig(path string) (c Config, ok bool, err error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Config{}, false, nil
	}
	if err != nil {
		return Config{}, false, err
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return Config{}, false, fmt.Errorf("%s: %w", path, err)
	}
	return c, true, nil
}

// Save validates the config and writes it, replacing the old file only once
// the new one is fully written.
func (c *Config) Save(path string) error {
	if errs := c.Validate(); len(errs) > 0 {
		return errors.Join(errs...)
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Validate lists everything wrong with the config, in plain language.
func (c *Config) Validate() []error {
	var errs []error
	seen := map[string]bool{}
	for _, s := range c.Slicers {
		key := strings.ToLower(strings.TrimSpace(s.Name))
		switch {
		case key == "":
			errs = append(errs, errors.New("a slicer has no name"))
		case seen[key]:
			errs = append(errs, fmt.Errorf("two slicers are named %q", s.Name))
		}
		seen[key] = true
		if err := CheckProgram(s.Path); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", s.Name, err))
		}
	}
	for i, r := range c.Rules {
		if r.When != FieldPrinter && r.When != FieldFilename {
			errs = append(errs, fmt.Errorf("rule %d: unknown field %q", i+1, r.When))
		}
		if strings.TrimSpace(r.Contains) == "" {
			errs = append(errs, fmt.Errorf("rule %d: no words to look for", i+1))
		}
		if c.Slicer(r.OpenIn) == nil {
			errs = append(errs, fmt.Errorf("rule %d: no slicer named %q", i+1, r.OpenIn))
		}
	}
	if c.Slicer(c.Default) == nil {
		errs = append(errs, errors.New("choose a default slicer"))
	}
	return errs
}

// Slicer finds a slicer by name (case-insensitive), or returns nil.
func (c *Config) Slicer(name string) *Slicer {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	for i := range c.Slicers {
		if strings.EqualFold(strings.TrimSpace(c.Slicers[i].Name), name) {
			return &c.Slicers[i]
		}
	}
	return nil
}

// CheckProgram reports why path can't be used as a slicer, or nil if it can.
func CheckProgram(path string) error {
	switch {
	case strings.TrimSpace(path) == "":
		return errors.New("no program chosen")
	case !filepath.IsAbs(path):
		return fmt.Errorf("%s is not a full path", path)
	case !strings.EqualFold(filepath.Ext(path), ".exe"):
		return fmt.Errorf("%s is not an .exe", path)
	case !isFile(path):
		return fmt.Errorf("%s was not found", path)
	}
	return nil
}

func isFile(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
}
