package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strings"
)

// Where a rule looks for its words.
const (
	FieldPrinter  = "printer"
	FieldFilename = "filename"
)

// Settings files inside a .3mf that name the printer.
const (
	bambuSettings  = "Metadata/project_settings.config" // Bambu Studio, OrcaSlicer, Snapmaker Orca (JSON)
	prusaSettings  = "Metadata/Slic3r_PE.config"        // PrusaSlicer ("; key = value" lines)
	maxSettingSize = 8 << 20                            // real files are well under 1 MB
)

// printerKeys are the settings that identify the printer a project was set up for.
var printerKeys = []string{"printer_model", "printer_settings_id", "printer_vendor", "inherits"}

// Decide returns the name of the slicer that should open path, and why.
// Rules are checked in order and the first match wins; if none match, the
// default slicer is used.
func (c *Config) Decide(path string) (slicer, reason string) {
	printer, err := SavedPrinter(path)
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))

	for i, r := range c.Rules {
		var text string
		switch r.When {
		case FieldPrinter:
			text = printer
		case FieldFilename:
			text = name
		}
		if containsWords(text, r.Contains) {
			return r.OpenIn, fmt.Sprintf("rule %d: %s contains %q", i+1, fieldLabel(r.When), r.Contains)
		}
	}

	why := "no rule matched"
	switch {
	case err != nil:
		why = "couldn't read the project settings (" + err.Error() + "), and no file name rule matched"
	case printer == "":
		why = "the file has no printer settings, and no file name rule matched"
	}
	return c.Default, why + "; using the default"
}

// fieldLabel is the user-facing name of a rule field.
func fieldLabel(field string) string {
	if field == FieldFilename {
		return "file name"
	}
	return "printer"
}

// containsWords reports whether words appears in text as whole words,
// ignoring case: "U1" matches "Votive - U1 0.4" but not "U10".
func containsWords(text, words string) bool {
	words = strings.TrimSpace(words)
	if words == "" || text == "" {
		return false
	}
	re, err := regexp.Compile(`(?i)(^|[^\pL\pN])` + regexp.QuoteMeta(words) + `($|[^\pL\pN])`)
	return err == nil && re.MatchString(text)
}

// SavedPrinter returns the printer settings saved in a .3mf, joined with " | ".
// It returns "" with no error when the file has no printer settings (for
// example a plain model exported from CAD).
func SavedPrinter(path string) (string, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return "", err
	}
	defer z.Close()

	for _, f := range z.File {
		switch {
		case strings.EqualFold(f.Name, bambuSettings):
			data, err := readEntry(f)
			if err != nil {
				return "", err
			}
			return printerFromJSON(data)
		case strings.EqualFold(f.Name, prusaSettings):
			data, err := readEntry(f)
			if err != nil {
				return "", err
			}
			return printerFromPrusa(data), nil
		}
	}
	return "", nil
}

func readEntry(f *zip.File) ([]byte, error) {
	if f.UncompressedSize64 > maxSettingSize {
		return nil, fmt.Errorf("%s is unexpectedly large", f.Name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, maxSettingSize))
}

func printerFromJSON(data []byte) (string, error) {
	var settings map[string]any
	if err := json.Unmarshal(data, &settings); err != nil {
		return "", err
	}
	var parts []string
	for _, k := range printerKeys {
		if v, ok := settings[k].(string); ok && v != "" {
			parts = append(parts, v)
		}
	}
	return strings.Join(parts, " | "), nil
}

// printerFromPrusa reads PrusaSlicer's "; printer_model = MK4S" style lines.
func printerFromPrusa(data []byte) string {
	want := map[string]bool{"printer_model": true, "printer_settings_id": true, "printer_vendor": true}
	var parts []string
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(sc.Text()), ";"))
		k, v, ok := strings.Cut(line, "=")
		if ok && want[strings.TrimSpace(k)] && strings.TrimSpace(v) != "" {
			parts = append(parts, strings.TrimSpace(v))
		}
	}
	return strings.Join(parts, " | ")
}
