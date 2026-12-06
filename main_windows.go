//go:build windows

// Slicer Handoff opens each .3mf in the slicer that matches the printer it was
// set up for, following rules you choose in its settings window.
//
// Usage:
//
//	SlicerHandoff.exe                  open the settings window
//	SlicerHandoff.exe --install        register as a .3mf handler (add --quiet to skip the popup)
//	SlicerHandoff.exe --uninstall      remove the registration (add --quiet to skip the popup)
//	SlicerHandoff.exe --which FILE     show which slicer FILE would open in, and why
//	SlicerHandoff.exe FILE...          open each FILE in its slicer
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	appTitle = "Slicer Handoff"
	progID   = "SlicerHandoff.3mf"
	classes  = `Software\Classes\`
)

// errCancelled means the user backed out; nothing needs reporting.
var errCancelled = errors.New("cancelled")

// version is set at build time with -ldflags "-X main.version=1.2.3".
var version = "dev"

const lastStepText = "Slicer Handoff is registered.\n\n" +
	"Last step (Windows requires you to do this yourself):\n" +
	"right-click any .3mf > Open with > Choose another app > Slicer Handoff > Always."

// A Win32 window only receives messages on the OS thread that created it.
// Go can move a goroutine between threads (for example after a blocking
// system call), which leaves the window unable to process messages and
// "Not responding". Pin the main goroutine to its thread before anything else.
func init() { runtime.LockOSThread() }

func main() {
	args := os.Args[1:]
	// --quiet (used by the installer) skips the success popups; errors still show.
	quiet := len(args) == 2 && args[1] == "--quiet"
	var err error
	switch {
	case len(args) == 0:
		runSettings()
	case args[0] == "--install":
		if err = register(); err == nil && !quiet {
			messageBox(0, mbIconInfo, lastStepText)
		}
	case args[0] == "--uninstall":
		if err = unregister(); err == nil && !quiet {
			messageBox(0, mbIconInfo, "Slicer Handoff has been unregistered.\n\n"+
				"Windows will ask which app to use the next time you open a .3mf.\n"+
				"Your settings were left in:\n"+filepath.Dir(configPath()))
		}
	case args[0] == "--which" && len(args) == 2:
		which(args[1])
	case strings.HasPrefix(args[0], "--"):
		messageBox(0, mbIconInfo, "How to run Slicer Handoff\n\n"+
			"SlicerHandoff.exe  (settings window)\n"+
			"SlicerHandoff.exe --install\n"+
			"SlicerHandoff.exe --uninstall\n"+
			"SlicerHandoff.exe --which FILE\n"+
			"SlicerHandoff.exe FILE...")
	default:
		openFiles(args)
	}
	if err != nil && !errors.Is(err, errCancelled) {
		messageBox(0, mbIconError, err.Error())
		os.Exit(1)
	}
}

// loadForRouting returns the saved config, or a fresh one built from the
// installed slicers if nothing has been saved yet.
func loadForRouting() Config {
	cfg, ok, err := LoadConfig(configPath())
	if err != nil {
		messageBox(0, mbIconWarn, "Your settings couldn't be read, so the built-in defaults are being used.\n\n"+
			err.Error()+"\n\nOpen Slicer Handoff from the Start menu to fix this.")
	}
	if !ok {
		cfg = DefaultConfig(DetectSlicers(programDirs(), findInstalled))
	}
	return cfg
}

// openFiles launches the right slicer for each file.
func openFiles(files []string) {
	cfg := loadForRouting()
	byName := map[string][]string{}
	var order []string
	for _, f := range files {
		name, _ := cfg.Decide(f)
		if _, seen := byName[name]; !seen {
			order = append(order, name)
		}
		byName[name] = append(byName[name], f)
	}
	for _, name := range order {
		s := cfg.Slicer(name)
		if s == nil {
			messageBox(0, mbIconError, "No slicer is set up to open:\n"+strings.Join(byName[name], "\n")+
				"\n\nOpen Slicer Handoff from the Start menu and choose a default slicer.")
			continue
		}
		if err := CheckProgram(s.Path); err != nil {
			messageBox(0, mbIconError, fmt.Sprintf("Can't open %s: %v\n\nOpen Slicer Handoff from the Start menu to fix its path.", s.Name, err))
			continue
		}
		cmd := exec.Command(s.Path, byName[name]...)
		cmd.Dir = filepath.Dir(s.Path)
		if err := cmd.Start(); err != nil {
			messageBox(0, mbIconError, fmt.Sprintf("Couldn't start %s:\n%v", s.Name, err))
			continue
		}
		cmd.Process.Release()
	}
}

// which explains the routing decision for one file without opening it.
func which(file string) {
	cfg := loadForRouting()
	name, why := cfg.Decide(file)
	prog := "(not set up)"
	if s := cfg.Slicer(name); s != nil {
		prog = s.Path
	}
	messageBox(0, mbIconInfo, fmt.Sprintf("%s\n\nOpens in: %s\nWhy: %s\nProgram: %s",
		filepath.Base(file), name, why, prog))
}

// ---- registration ----

func selfPath() (string, error) {
	p, err := os.Executable()
	if err == nil {
		p, err = filepath.EvalSymlinks(p)
	}
	if err != nil {
		return "", fmt.Errorf("finding Slicer Handoff's own location: %w", err)
	}
	return p, nil
}

// register adds the HKCU entries that list Slicer Handoff under "Open with" for .3mf files.
func register() error {
	self, err := selfPath()
	if err != nil {
		return err
	}
	if looksTemporary(self) && messageBox(0, mbYesNo|mbIconWarn, "Slicer Handoff is running from:\n"+self+
		"\n\nWindows will remember this location. If this file might be moved or deleted, "+
		"move it somewhere permanent first (for example %LOCALAPPDATA%\\Programs\\SlicerHandoff).\n\nRegister anyway?") != idYes {
		return errCancelled
	}

	exeName := filepath.Base(self)
	command := fmt.Sprintf(`"%s" "%%1"`, self)
	steps := []struct {
		key    string
		values []regValue
	}{
		{classes + progID, []regValue{{"", regSz, "3MF Project (Slicer Handoff)"}}},
		{classes + progID + `\DefaultIcon`, []regValue{{"", regSz, `"` + self + `",0`}}},
		{classes + progID + `\shell\open\command`, []regValue{{"", regSz, command}}},
		{classes + `.3mf\OpenWithProgids`, []regValue{{progID, regNone, ""}}},
		{classes + `Applications\` + exeName, []regValue{{"FriendlyAppName", regSz, appTitle}}},
		{classes + `Applications\` + exeName + `\SupportedTypes`, []regValue{{".3mf", regSz, ""}}},
		{classes + `Applications\` + exeName + `\shell\open\command`, []regValue{{"", regSz, command}}},
	}
	for _, s := range steps {
		if err := setValues(s.key, s.values...); err != nil {
			return err
		}
	}
	notifyAssocChanged()
	return nil
}

// unregister removes everything register added.
func unregister() error {
	self, err := selfPath()
	if err != nil {
		return err
	}
	err = errors.Join(
		deleteTree(classes+progID),
		deleteValue(classes+`.3mf\OpenWithProgids`, progID),
		deleteTree(classes+`Applications\`+filepath.Base(self)),
	)
	notifyAssocChanged()
	return err
}

type registration struct {
	registered bool   // our ProgID exists
	samePath   bool   // ...and points at this copy of the exe
	path       string // the command it points at
	isDefault  bool   // the user chose it as the default .3mf app
}

func currentRegistration() registration {
	var r registration
	cmd, ok := readString(classes+progID+`\shell\open\command`, "")
	if !ok {
		return r
	}
	r.registered, r.path = true, cmd
	if self, err := selfPath(); err == nil {
		r.samePath = strings.Contains(strings.ToLower(cmd), strings.ToLower(`"`+self+`"`))
	}
	choice, _ := readString(`Software\Microsoft\Windows\CurrentVersion\Explorer\FileExts\.3mf\UserChoice`, "ProgId")
	if self, err := selfPath(); err == nil {
		r.isDefault = strings.EqualFold(choice, progID) ||
			strings.EqualFold(choice, `Applications\`+filepath.Base(self))
	}
	return r
}

// ---- locations ----

// configPath is %APPDATA%\SlicerHandoff\config.json.
func configPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.Getenv("APPDATA")
	}
	return filepath.Join(dir, "SlicerHandoff", "config.json")
}

// programDirs are the folders searched for installed slicers.
func programDirs() []string {
	var dirs []string
	for _, env := range []string{"ProgramW6432", "ProgramFiles"} {
		if v := os.Getenv(env); v != "" {
			dirs = append(dirs, v)
		}
	}
	if v := os.Getenv("LOCALAPPDATA"); v != "" {
		dirs = append(dirs, filepath.Join(v, "Programs"))
	}
	if len(dirs) == 0 {
		dirs = []string{`C:\Program Files`}
	}
	return dirs
}

// looksTemporary reports whether path is in Downloads or a temp folder.
func looksTemporary(path string) bool {
	p := strings.ToLower(path)
	if strings.Contains(p, `\downloads\`) {
		return true
	}
	tmp := strings.ToLower(os.TempDir())
	return tmp != "" && strings.HasPrefix(p, tmp)
}
