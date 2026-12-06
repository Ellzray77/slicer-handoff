package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeExe(t *testing.T, parts ...string) string {
	t.Helper()
	p := filepath.Join(parts...)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDetectAndDefaults(t *testing.T) {
	pf, local := t.TempDir(), t.TempDir()
	bambu := fakeExe(t, pf, "Bambu Studio", "bambu-studio.exe")
	orca := fakeExe(t, local, "Snapmaker_Orca", "snapmaker-orca.exe")

	cura59 := fakeExe(t, pf, "UltiMaker Cura 5.9.0", "UltiMaker-Cura.exe")
	cura513 := fakeExe(t, pf, "UltiMaker Cura 5.13.0", "UltiMaker-Cura.exe")
	fakeExe(t, pf, "LycheeSlicer", "LycheeSlicer.exe") // own project format: not listed
	elegoo := fakeExe(t, t.TempDir(), "elsewhere", "elegoo-slicer.exe")

	lookup := func(k knownSlicer) string {
		if k.Name == "ElegooSlicer" {
			return elegoo
		}
		return ""
	}
	found := DetectSlicers([]string{pf, local}, lookup)
	want := []Slicer{{"Bambu Studio", bambu}, {"Snapmaker Orca", orca}, {"ElegooSlicer", elegoo}, {"UltiMaker Cura", cura513}}
	if len(found) != len(want) {
		t.Fatalf("DetectSlicers = %v", found)
	}
	for i := range want {
		if found[i] != want[i] {
			t.Errorf("found[%d] = %v, want %v", i, found[i], want[i])
		}
	}
	_ = cura59

	c := DefaultConfig(found)
	if c.Default != "Bambu Studio" {
		t.Errorf("default = %q", c.Default)
	}
	// Saving-slicer rules first, then printer rules.
	var fields []string
	for _, r := range c.Rules {
		fields = append(fields, r.When)
	}
	got := strings.Join(fields, ",")
	if got != "savedBy,savedBy,savedBy,printer,printer,printer" {
		t.Errorf("rule order = %s (%+v)", got, c.Rules)
	}
	if errs := c.Validate(); len(errs) != 0 {
		t.Errorf("default config should be valid: %v", errs)
	}
}

func TestValidate(t *testing.T) {
	exe := fakeExe(t, t.TempDir(), "a.exe")
	bat := fakeExe(t, t.TempDir(), "a.bat")
	c := Config{
		Slicers: []Slicer{{"A", exe}, {"a", exe}, {"", exe}, {"B", bat}, {"C", "relative.exe"}},
		Rules: []Rule{
			{FieldPrinter, "x", "A"},
			{"color", "x", "A"},
			{FieldFilename, "  ", "A"},
			{FieldPrinter, "x", "Nope"},
		},
		Default: "",
	}
	errs := c.Validate()
	joined := ""
	for _, e := range errs {
		joined += e.Error() + "\n"
	}
	for _, want := range []string{`two slicers are named "a"`, "has no name", "not an .exe",
		"not a full path", `unknown field "color"`, "no words", `no slicer named "Nope"`, "default slicer"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing error %q in:\n%s", want, joined)
		}
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	exe := fakeExe(t, t.TempDir(), "s.exe")
	c := Config{Slicers: []Slicer{{"S", exe}}, Rules: []Rule{{FieldFilename, "U1", "S"}}, Default: "S"}
	path := filepath.Join(t.TempDir(), "sub", "config.json")
	if err := c.Save(path); err != nil {
		t.Fatal(err)
	}
	got, ok, err := LoadConfig(path)
	if err != nil || !ok || got.Default != "S" || len(got.Rules) != 1 || got.Slicers[0].Path != exe {
		t.Errorf("round trip: %+v %v %v", got, ok, err)
	}

	bad := Config{Default: "missing"}
	if err := bad.Save(path); err == nil {
		t.Error("invalid config should not save")
	}
	if got, _, _ := LoadConfig(path); got.Default != "S" {
		t.Error("failed save must leave the old file alone")
	}
	if _, ok, err := LoadConfig(filepath.Join(t.TempDir(), "none.json")); ok || err != nil {
		t.Errorf("missing file: ok=%v err=%v", ok, err)
	}
}

func TestNaturalLess(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"Cura 5.9.0", "Cura 5.13.0", true},
		{"Cura 5.13.0", "Cura 5.9.0", false},
		{"Creality Print 6.0", "Creality Print 7.3", true},
		{"a", "B", true},
		{"x10", "x010", false},
	}
	for _, c := range cases {
		if got := naturalLess(c.a, c.b); got != c.want {
			t.Errorf("naturalLess(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestKnownSlicersAreConsistent(t *testing.T) {
	names := map[string]bool{}
	for _, k := range knownSlicers {
		if names[k.Name] {
			t.Errorf("duplicate known slicer %q", k.Name)
		}
		names[k.Name] = true
		if len(k.Exes) == 0 {
			t.Errorf("%s has no program names", k.Name)
		}
		if len(k.Globs) == 0 && len(k.Uninstall) == 0 {
			t.Errorf("%s can't be detected", k.Name)
		}
		for _, r := range k.Rules {
			if r.OpenIn != k.Name {
				t.Errorf("%s has a rule for %q", k.Name, r.OpenIn)
			}
		}
	}
	if k := knownByExe("ORCA-slicer.exe"); k == nil || k.Name != "OrcaSlicer" {
		t.Errorf("knownByExe(orca-slicer) = %v", k)
	}
}

func TestFindAlias(t *testing.T) {
	dir := t.TempDir()
	alias := fakeExe(t, dir, "orca-slicer.exe")
	var orca knownSlicer
	for _, k := range knownSlicers {
		if k.Name == "OrcaSlicer" {
			orca = k
		}
	}
	if got := findAlias(orca, dir); got != alias {
		t.Errorf("findAlias = %q, want %q", got, alias)
	}
	if got := findAlias(orca, ""); got != "" {
		t.Errorf("empty alias dir should find nothing, got %q", got)
	}
	// A link (like a Store alias) that os.Stat can't follow still counts.
	link := filepath.Join(dir, "linked.exe")
	if err := os.Symlink(filepath.Join(dir, "missing-target"), link); err == nil && !isFile(link) {
		t.Error("dangling link should count as a program file")
	}
}

func TestAddAutoRules(t *testing.T) {
	c := Config{
		Slicers: []Slicer{{"Bambu Studio", "b"}, {"Creality Print", "c"}, {"UltiMaker Cura", "u"}, {"Flash Studio Desktop", "f"}},
		Rules:   []Rule{{FieldPrinter, "Bambu", "Bambu Studio"}, {FieldSavedBy, "BambuStudio", "Bambu Studio"}},
	}
	n := c.AddAutoRules([]string{"Bambu Studio", "Creality Print", "UltiMaker Cura", "Flash Studio Desktop", "Missing"})
	if n != 3 {
		t.Fatalf("added %d rules, want 3: %+v", n, c.Rules)
	}
	want := []Rule{
		{FieldPrinter, "Flashforge", "Flash Studio Desktop"}, // must come first: its files look like OrcaSlicer's
		{FieldPrinter, "Bambu", "Bambu Studio"},
		{FieldSavedBy, "BambuStudio", "Bambu Studio"}, // already there, so not added again
		{FieldSavedBy, "Creality Print", "Creality Print"},
		{FieldSavedBy, "UltiMaker Cura", "UltiMaker Cura"},
	}
	for i := range want {
		if c.Rules[i] != want[i] {
			t.Errorf("rule %d = %+v, want %+v", i, c.Rules[i], want[i])
		}
	}
}

func TestDefaultSlicer(t *testing.T) {
	cases := []struct {
		found []string
		want  string
	}{
		{[]string{"Bambu Studio", "Snapmaker Orca", "OrcaSlicer", "Creality Print"}, "OrcaSlicer"},
		{[]string{"Snapmaker Orca", "PrusaSlicer", "Bambu Studio", "anycubic slicer next"}, "anycubic slicer next"},
		{[]string{"UltiMaker Cura"}, "UltiMaker Cura"},
		{nil, ""},
	}
	for _, c := range cases {
		var found []Slicer
		for _, n := range c.found {
			found = append(found, Slicer{n, "x"})
		}
		if got := DefaultConfig(found).Default; got != c.want {
			t.Errorf("default for %v = %q, want %q", c.found, got, c.want)
		}
	}
}
