package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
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

// knownSlicer is a slicer Slicer Handoff knows how to find, plus the rules
// a fresh setup gets when it's installed.
type knownSlicer struct {
	Name string
	// Globs are install locations relative to Program Files or
	// %LOCALAPPDATA%\Programs, split into path segments. Segments may use *
	// for version numbers; the newest match wins.
	Globs [][]string
	// Uninstall names how the slicer lists itself in Windows' installed apps
	// (matched as a prefix of DisplayName), used when it isn't in a default folder.
	Uninstall []string
	// RulesFirst puts this slicer's rules at the top of a fresh setup.
	RulesFirst bool
	// AutoRule is the rule Find installed offers to add. nil means
	// "saving slicer contains <Name>".
	AutoRule *Rule
	// Exes are the program's file names, used to pick the right .exe from an
	// install folder and to name a program the user browses to.
	Exes  []string
	Rules []Rule
}

func segs(s ...string) []string { return s }

func printerRule(words, slicer string) Rule { return Rule{FieldPrinter, words, slicer} }
func savedByRule(words, slicer string) Rule { return Rule{FieldSavedBy, words, slicer} }

// knownSlicers lists slicers that save projects as .3mf. Slicers with their
// own project formats (Snapmaker Luban, ideaMaker, FlashPrint, Simplify3D,
// CHITUBOX, Lychee and other resin slicers) aren't listed, since their
// projects never arrive as .3mf. They can still be added with Browse.
var knownSlicers = []knownSlicer{
	// Bambu Studio and the OrcaSlicer family: printer in project_settings.config.
	{Name: "Bambu Studio", Globs: [][]string{segs("Bambu Studio", "bambu-studio.exe")},
		Uninstall: []string{"Bambu Studio"}, Exes: []string{"bambu-studio.exe"},
		Rules: []Rule{printerRule("Bambu", "Bambu Studio"), savedByRule("Bambu Studio", "Bambu Studio")}},
	{Name: "OrcaSlicer", Globs: [][]string{segs("OrcaSlicer", "orca-slicer.exe")},
		Uninstall: []string{"OrcaSlicer"}, Exes: []string{"orca-slicer.exe"},
		Rules: []Rule{savedByRule("OrcaSlicer", "OrcaSlicer")}},
	{Name: "Snapmaker Orca", Globs: [][]string{segs("Snapmaker_Orca", "snapmaker-orca.exe")},
		Uninstall: []string{"Snapmaker Orca", "Snapmaker_Orca"}, Exes: []string{"snapmaker-orca.exe"},
		Rules: []Rule{printerRule("Snapmaker", "Snapmaker Orca"), savedByRule("Snapmaker Orca", "Snapmaker Orca")}},
	{Name: "Creality Print", Globs: [][]string{segs("Creality", "Creality Print*", "CrealityPrint.exe")},
		Uninstall: []string{"Creality Print"}, Exes: []string{"CrealityPrint.exe"},
		Rules: []Rule{printerRule("Creality", "Creality Print")}},
	{Name: "Anycubic Slicer Next", Globs: [][]string{segs("AnycubicSlicerNext", "AnycubicSlicerNext.exe")},
		Uninstall: []string{"AnycubicSlicerNext", "Anycubic Slicer Next"}, Exes: []string{"AnycubicSlicerNext.exe"},
		Rules: []Rule{printerRule("Anycubic", "Anycubic Slicer Next")}},
	{Name: "ElegooSlicer", Globs: [][]string{segs("ElegooSlicer", "elegoo-slicer.exe"), segs("ElegooSlicer", "ElegooSlicer.exe")},
		Uninstall: []string{"ElegooSlicer", "Elegoo Slicer"}, Exes: []string{"elegoo-slicer.exe", "ElegooSlicer.exe"},
		Rules: []Rule{printerRule("Elegoo", "ElegooSlicer")}},
	// QIDI's printer names ("Q1 Pro") don't include "QIDI", so match the saving slicer.
	{Name: "QIDI Studio", Globs: [][]string{segs("QIDIStudio", "qidi-studio.exe")},
		Uninstall: []string{"QIDIStudio", "QIDI Studio"}, Exes: []string{"qidi-studio.exe"},
		Rules: []Rule{savedByRule("QIDI Studio", "QIDI Studio")}},
	// Flash Studio Desktop (formerly Orca-Flashforge) labels its files as
	// OrcaSlicer's, so it can only be told apart by the printer.
	{Name: "Flash Studio Desktop", Globs: [][]string{segs("Flashforge", "Flash Studio Desktop", "flash studio.exe")},
		Uninstall: []string{"Flash Studio"}, Exes: []string{"flash studio.exe"},
		Rules:    []Rule{printerRule("Flashforge", "Flash Studio Desktop")},
		AutoRule: &Rule{FieldPrinter, "Flashforge", "Flash Studio Desktop"}, RulesFirst: true},
	{Name: "Orca-Flashforge", Globs: [][]string{segs("Orca-Flashforge", "orca-flashforge.exe"), segs("Orca-Flashforge", "Orca-Flashforge.exe")},
		Uninstall: []string{"Orca-Flashforge", "Orca Flashforge"}, Exes: []string{"orca-flashforge.exe", "Orca-Flashforge.exe"},
		Rules:    []Rule{printerRule("Flashforge", "Orca-Flashforge")},
		AutoRule: &Rule{FieldPrinter, "Flashforge", "Orca-Flashforge"}, RulesFirst: true},

	// PrusaSlicer and SuperSlicer: printer in Slic3r_PE.config.
	{Name: "PrusaSlicer", Globs: [][]string{segs("Prusa3D", "PrusaSlicer", "prusa-slicer.exe")},
		Uninstall: []string{"PrusaSlicer"}, Exes: []string{"prusa-slicer.exe"},
		Rules: []Rule{printerRule("Prusa", "PrusaSlicer"), savedByRule("PrusaSlicer", "PrusaSlicer")}},
	{Name: "SuperSlicer", Globs: [][]string{segs("SuperSlicer", "superslicer.exe")},
		Uninstall: []string{"SuperSlicer"}, Exes: []string{"superslicer.exe"}},

	// UltiMaker Cura: machine settings in its own Cura/ folder.
	{Name: "UltiMaker Cura", Globs: [][]string{segs("UltiMaker Cura *", "UltiMaker-Cura.exe"), segs("Ultimaker Cura *", "Ultimaker-Cura.exe")},
		Uninstall: []string{"UltiMaker Cura", "Ultimaker Cura"}, Exes: []string{"UltiMaker-Cura.exe", "Ultimaker-Cura.exe", "Cura.exe"},
		Rules: []Rule{savedByRule("UltiMaker Cura", "UltiMaker Cura")}},
}

// DetectSlicers returns the known slicers that are installed, in knownSlicers
// order. Each is looked for under baseDirs first, then with lookup (which
// checks Windows' list of installed apps; nil skips that step).
func DetectSlicers(baseDirs []string, lookup func(knownSlicer) string) []Slicer {
	var found []Slicer
	for _, k := range knownSlicers {
		path := findInDirs(k, baseDirs)
		if path == "" && lookup != nil {
			path = lookup(k)
		}
		if path != "" {
			found = append(found, Slicer{k.Name, path})
		}
	}
	return found
}

// findInDirs returns the newest install of k under any of baseDirs.
func findInDirs(k knownSlicer, baseDirs []string) string {
	for _, base := range baseDirs {
		for _, g := range k.Globs {
			matches, _ := filepath.Glob(filepath.Join(append([]string{base}, g...)...))
			sortNewestFirst(matches)
			for _, m := range matches {
				if isFile(m) {
					return m
				}
			}
		}
	}
	return ""
}

// sortNewestFirst orders paths so higher version numbers come first
// ("Cura 5.13.0" before "Cura 5.9.0").
func sortNewestFirst(paths []string) {
	sort.SliceStable(paths, func(i, j int) bool { return naturalLess(paths[j], paths[i]) })
}

// naturalLess compares strings with runs of digits compared as numbers.
func naturalLess(a, b string) bool {
	for a != "" && b != "" {
		da, db := leadingDigits(a), leadingDigits(b)
		if da != "" && db != "" {
			na, nb := strings.TrimLeft(da, "0"), strings.TrimLeft(db, "0")
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			if na != nb {
				return na < nb
			}
			a, b = a[len(da):], b[len(db):]
			continue
		}
		ca, cb := strings.ToLower(a[:1]), strings.ToLower(b[:1])
		if ca != cb {
			return ca < cb
		}
		a, b = a[1:], b[1:]
	}
	return len(a) < len(b)
}

func leadingDigits(s string) string {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return s[:i]
}

// knownByExe returns the known slicer whose program file is named base.
func knownByExe(base string) *knownSlicer {
	for i := range knownSlicers {
		for _, e := range knownSlicers[i].Exes {
			if strings.EqualFold(e, base) {
				return &knownSlicers[i]
			}
		}
	}
	return nil
}

// AddAutoRules adds a rule for each named slicer, skipping ones that already
// have it. The rule is "saving slicer contains <name>" unless the slicer needs
// something else (see knownSlicer.AutoRule). Rules go at the bottom of the
// list, except for slicers marked RulesFirst, whose rules go at the top so
// nothing earlier can catch their files first. It returns how many were added.
func (c *Config) AddAutoRules(slicers []string) int {
	added := 0
	for _, name := range slicers {
		s := c.Slicer(name)
		if s == nil {
			continue
		}
		r := Rule{FieldSavedBy, s.Name, s.Name}
		top := false
		for _, k := range knownSlicers {
			if strings.EqualFold(k.Name, s.Name) {
				top = k.RulesFirst
				if k.AutoRule != nil {
					r = *k.AutoRule
					r.OpenIn = s.Name
				}
			}
		}
		exists := false
		for _, old := range c.Rules {
			if old.When == r.When && strings.EqualFold(old.OpenIn, r.OpenIn) && squash(old.Contains) == squash(r.Contains) {
				exists = true
			}
		}
		if !exists {
			if top {
				c.Rules = append([]Rule{r}, c.Rules...)
			} else {
				c.Rules = append(c.Rules, r)
			}
			added++
		}
	}
	return added
}

// preferredDefault is the default slicer for a fresh setup when it's
// installed: OrcaSlicer, because it's open source and supports printers from
// most brands.
const preferredDefault = "OrcaSlicer"

// defaultSlicer picks the default for a fresh setup: OrcaSlicer if it was
// found, otherwise the first found slicer in alphabetical order.
func defaultSlicer(found []Slicer) string {
	best := ""
	for _, s := range found {
		if strings.EqualFold(s.Name, preferredDefault) {
			return s.Name
		}
		if best == "" || strings.ToLower(s.Name) < strings.ToLower(best) {
			best = s.Name
		}
	}
	return best
}

// DefaultConfig builds a starting setup from the slicers that were found.
// Saving-slicer rules come first, so a project goes back to the slicer that
// saved it; printer rules then catch files from slicers that aren't
// installed. Flashforge's slicer comes before everything, because its files
// look like OrcaSlicer's. The default slicer is chosen by defaultSlicer.
func DefaultConfig(found []Slicer) Config {
	c := Config{Slicers: found, Default: defaultSlicer(found)}
	for _, first := range []bool{true, false} {
		for _, field := range []string{FieldSavedBy, FieldPrinter, FieldFilename} {
			for _, k := range knownSlicers {
				if k.RulesFirst != first || c.Slicer(k.Name) == nil {
					continue
				}
				for _, r := range k.Rules {
					if r.When == field {
						c.Rules = append(c.Rules, r)
					}
				}
			}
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
		if r.When != FieldPrinter && r.When != FieldSavedBy && r.When != FieldFilename {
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

// isFile reports whether p is a program file we can start. Microsoft Store
// apps are started through "app execution aliases" in
// %LOCALAPPDATA%\Microsoft\WindowsApps. These are special links that Go
// reports as irregular files (or can't follow at all), so anything that
// exists and isn't a folder counts.
func isFile(p string) bool {
	fi, err := os.Stat(p)
	if err != nil {
		fi, err = os.Lstat(p)
	}
	return err == nil && !fi.IsDir()
}

// findAlias returns the Microsoft Store app execution alias for k in
// aliasDir (%LOCALAPPDATA%\Microsoft\WindowsApps), or "" if it has none.
func findAlias(k knownSlicer, aliasDir string) string {
	if aliasDir == "" {
		return ""
	}
	for _, e := range k.Exes {
		if p := filepath.Join(aliasDir, e); isFile(p) {
			return p
		}
	}
	return ""
}
