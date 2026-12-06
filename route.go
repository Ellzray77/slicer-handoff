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
	"unicode"
)

// Where a rule looks for its words.
const (
	FieldPrinter  = "printer"
	FieldSavedBy  = "savedBy"
	FieldFilename = "filename"
)

// Settings files inside a .3mf that name the printer.
const (
	bambuSettings  = "Metadata/project_settings.config" // Bambu Studio and the OrcaSlicer family (JSON)
	prusaSettings  = "Metadata/Slic3r_PE.config"        // PrusaSlicer and SuperSlicer ("; key = value" lines)
	modelEntry     = "3D/3dmodel.model"                 // the model; its header names the app that saved it
	sliceInfo      = "Metadata/slice_info.config"       // Bambu-family header naming the saving app
	curaVersion    = "Cura/version.ini"                 // only in files UltiMaker Cura saved
	maxSettingSize = 8 << 20                            // real files are well under 1 MB
	modelHeadSize  = 64 << 10                           // the Application tag is near the top
)

// appTag finds <metadata name="Application">BambuStudio-02.09.02.62</metadata>.
var appTag = regexp.MustCompile(`<metadata\s+name="Application"\s*>([^<]{1,200})<`)

// orcaTag is OrcaSlicer's own version tag, which Orca and its forks add next
// to Application: <metadata name="OrcaSlicer">2.5.3</metadata>.
var orcaTag = regexp.MustCompile(`<metadata\s+name="OrcaSlicer"\s*>([^<]{0,100})<`)

// sliceInfoItem finds <header_item key="X-ACNext-Client-Version" value="2.0.0.7"/>
// in Metadata/slice_info.config.
var sliceInfoItem = regexp.MustCompile(`<header_item\s+key="([^"]{1,100})"\s+value="([^"]{0,200})"`)

// Project is what Slicer Handoff learns from a .3mf.
type Project struct {
	Printer string // printer settings, joined with " | "; "" if none
	SavedBy string // the app that saved it, e.g. "BambuStudio-02.09.02.62"; "" if unknown
}

// printerKeys are the settings that identify the printer a project was set up for.
var printerKeys = []string{"printer_model", "printer_settings_id", "printer_vendor", "inherits"}

// Decide returns the name of the slicer that should open path, and why.
// Rules are checked in order and the first match wins; if none match, the
// default slicer is used.
func (c *Config) Decide(path string) (slicer, reason string) {
	p, err := ReadProject(path)
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))

	for i, r := range c.Rules {
		var text string
		switch r.When {
		case FieldPrinter:
			text = p.Printer
		case FieldSavedBy:
			text = p.SavedBy
		case FieldFilename:
			text = name
		}
		if matches(r.When, text, r.Contains) {
			return r.OpenIn, fmt.Sprintf("rule %d: %s contains %q", i+1, fieldLabel(r.When), r.Contains)
		}
	}

	why := "no rule matched"
	switch {
	case err != nil:
		why = "couldn't read the project settings (" + err.Error() + "), and no file name rule matched"
	case p.Printer == "" && p.SavedBy == "":
		why = "the file doesn't say which printer or slicer it's for, and no file name rule matched"
	}
	return c.Default, why + "; using the default"
}

// fieldLabel is the user-facing name of a rule field.
func fieldLabel(field string) string {
	switch field {
	case FieldFilename:
		return "file name"
	case FieldSavedBy:
		return "saving slicer"
	}
	return "printer"
}

// matches applies a rule's words to the text of its field. Saving-slicer
// names are written inconsistently ("BambuStudio", "Snapmaker_Orca",
// "OrcaSlicer-2.5.3"), so for that field spaces and punctuation are ignored:
// "Snapmaker Orca" matches "Snapmaker_Orca-2.4.2". Other fields match whole words.
func matches(field, text, words string) bool {
	if field == FieldSavedBy {
		w := squash(words)
		return w != "" && strings.Contains(squash(text), w)
	}
	return containsWords(text, words)
}

// squash lowercases s and drops everything but letters and digits.
func squash(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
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

// ReadProject reads the printer and saving app from a .3mf. Missing
// information is left blank; only a file that can't be opened is an error.
func ReadProject(path string) (Project, error) {
	var p Project
	z, err := zip.OpenReader(path)
	if err != nil {
		return p, err
	}
	defer z.Close()

	var (
		firstErr     error
		app, orca    string
		header       = map[string]string{}
		isCura       bool
		curaVer      string
		curaMachines []string
	)
	for _, f := range z.File {
		switch {
		case strings.EqualFold(f.Name, bambuSettings):
			data, err := readEntry(f, maxSettingSize)
			if err == nil {
				p.Printer, err = printerFromJSON(data)
			}
			if err != nil && firstErr == nil {
				firstErr = err
			}
		case strings.EqualFold(f.Name, prusaSettings) && p.Printer == "":
			if data, err := readEntry(f, maxSettingSize); err == nil {
				p.Printer = printerFromPrusa(data)
			}
		case strings.EqualFold(f.Name, modelEntry):
			if head, err := readHead(f, modelHeadSize); err == nil {
				app = firstGroup(appTag, head)
				orca = firstGroup(orcaTag, head)
			}
		case strings.EqualFold(f.Name, sliceInfo):
			if data, err := readEntry(f, maxSettingSize); err == nil {
				for _, m := range sliceInfoItem.FindAllSubmatch(data, 50) {
					header[string(m[1])] = strings.TrimSpace(string(m[2]))
				}
			}
		case strings.HasPrefix(f.Name, "Cura/"):
			isCura = true
			switch {
			case strings.EqualFold(f.Name, curaVersion):
				if data, err := readEntry(f, 64<<10); err == nil {
					curaVer = iniValue(data, "cura_version")
				}
			case strings.HasSuffix(strings.ToLower(f.Name), ".global.cfg"):
				if data, err := readEntry(f, 1<<20); err == nil {
					curaMachines = append(curaMachines, curaMachine(data)...)
				}
			}
		}
	}

	if isCura {
		p.SavedBy = joinNonEmpty("-", "UltiMaker Cura", curaVer)
		if p.Printer == "" {
			p.Printer = strings.Join(curaMachines, " | ")
		}
	} else {
		p.SavedBy = savedBy(app, orca, header)
	}
	return p, firstErr
}

// savedBy works out which app saved a Bambu-family project. Several slicers
// put "BambuStudio" in Application so Bambu Studio opens their files without
// complaint; their real identity is in slice_info.config or an OrcaSlicer tag.
func savedBy(app, orca string, header map[string]string) string {
	switch {
	case header["X-ACNext-Client-Type"] != "":
		// Anycubic Slicer Next: "2.0.0.7 20261126120133" -> "2.0.0.7"
		return joinNonEmpty("-", "AnycubicSlicerNext", strings.Fields(header["X-ACNext-Client-Version"] + " ")[0])
	case header["X-BBL-Client-Name"] != "" && !strings.HasPrefix(strings.ToLower(app), strings.ToLower(header["X-BBL-Client-Name"])):
		return joinNonEmpty("-", header["X-BBL-Client-Name"], header["X-BBL-Client-Version"])
	case strings.HasPrefix(strings.ToLower(app), "bambustudio") && orca != "" && orcaConfirmed(header):
		// OrcaSlicer (or a fork that doesn't name itself) saving for a Bambu-style printer.
		return "OrcaSlicer-" + orca
	}
	return app
}

// orcaConfirmed reports whether slice_info.config agrees that OrcaSlicer saved
// the file. OrcaSlicer marks its saves in two places: the OrcaSlicer tag in
// the model and an "OrcaSlicer-Version" header item. A model tag on its own is
// usually left over from an earlier save of the model (for example a project
// rebuilt by another tool), so it isn't trusted unless the header agrees. Files
// without slice_info.config can't be checked, so the tag stands for them.
func orcaConfirmed(header map[string]string) bool {
	if len(header) == 0 {
		return true
	}
	return header["OrcaSlicer-Version"] != ""
}

func firstGroup(re *regexp.Regexp, b []byte) string {
	if m := re.FindSubmatch(b); m != nil {
		return strings.TrimSpace(string(m[1]))
	}
	return ""
}

func joinNonEmpty(sep string, parts ...string) string {
	var keep []string
	for _, s := range parts {
		if s = strings.TrimSpace(s); s != "" {
			keep = append(keep, s)
		}
	}
	return strings.Join(keep, sep)
}

// iniValue returns the value of key in "key = value" lines.
func iniValue(data []byte, key string) string {
	for _, line := range strings.Split(string(data), "\n") {
		k, v, ok := strings.Cut(line, "=")
		if ok && strings.TrimSpace(k) == key {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// curaMachine reads a Cura machine stack: its name ("Creality Ender-3 /
// Ender-3 v2") and the printer definition it's based on ("creality_ender3").
func curaMachine(data []byte) []string {
	var out []string
	section, lastContainer := "", ""
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = line
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch {
		case section == "[general]" && k == "name" && v != "":
			out = append(out, v)
		case section == "[containers]" && v != "":
			lastContainer = v // the last container is the printer definition
		}
	}
	if lastContainer != "" {
		out = append(out, lastContainer)
	}
	return out
}

// readEntry reads a whole entry, refusing ones larger than limit.
func readEntry(f *zip.File, limit int64) ([]byte, error) {
	if f.UncompressedSize64 > uint64(limit) {
		return nil, fmt.Errorf("%s is unexpectedly large", f.Name)
	}
	return readHead(f, limit)
}

// readHead reads at most n bytes from the start of an entry.
func readHead(f *zip.File, n int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, n))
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
