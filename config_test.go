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

	found := DetectSlicers([]string{pf, local})
	if len(found) != 2 || found[0].Path != bambu || found[1].Path != orca {
		t.Fatalf("DetectSlicers = %v", found)
	}
	c := DefaultConfig(found)
	if c.Default != "Bambu Studio" || len(c.Rules) != 3 {
		t.Errorf("DefaultConfig = %+v", c)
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
