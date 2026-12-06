//go:build windows

package main

// The settings window: edit routing rules and slicers, test a file, and
// register or unregister the .3mf handler. Built with plain Win32 controls.

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

// Control IDs.
const (
	idRules = 1001 + iota
	idRuleUp
	idRuleDown
	idRuleRemove
	idRuleField
	idRuleWords
	idRuleSlicer
	idRuleAdd
	idRuleUpdate
	idDefault
	idSlicers
	idSlicerRemove
	idSlicerFind
	idSlicerName
	idSlicerPath
	idSlicerBrowse
	idSlicerAdd
	idSlicerUpdate
	idStatus
	idTest
	idRegister
	idSave
	idClose
)

var fieldChoices = []string{FieldPrinter, FieldSavedBy, FieldFilename}

// Look of the settings window, matching the icon.
const headerHeight = 64 // at 96 DPI

var (
	colorSlate  = rgb(0x2b, 0x30, 0x38)
	colorOrange = rgb(0xf0, 0x7c, 0x26)
	colorMuted  = rgb(0xb8, 0xc0, 0xca)
	colorOK     = rgb(0x2e, 0x7d, 0x32) // status: all set
	colorAction = rgb(0xb3, 0x54, 0x00) // status: something to do
)

type settingsWindow struct {
	hwnd  uintptr
	font  uintptr
	bold  uintptr
	title uintptr
	icon  uintptr

	slateBrush, orangeBrush uintptr
	statusOK                bool
	dpi                     int32
	ctl                     map[int]uintptr
	cfg                     Config
	dirty                   bool

	// Guards against list-selection notifications fired while we refill lists.
	refreshing bool
}

var ui *settingsWindow

// runSettings shows the settings window and returns when it's closed.
func runSettings() {
	cfg, ok, err := LoadConfig(configPath())
	if err != nil {
		messageBox(0, mbIconWarn, "Your settings couldn't be read, so Slicer Handoff is starting from a fresh setup.\n\n"+err.Error())
	}
	if !ok {
		cfg = DefaultConfig(DetectSlicers(programDirs(), findInstalled))
	}
	ui = &settingsWindow{cfg: cfg, ctl: map[int]uintptr{}, dirty: !ok}

	icc := struct{ Size, ICC uint32 }{8, 0x1} // ICC_LISTVIEW_CLASSES
	procInitCommonControlsEx.Call(uintptr(unsafe.Pointer(&icc)))

	ui.dpi = 96
	if procGetDpiForSystem.Find() == nil {
		d, _, _ := procGetDpiForSystem.Call()
		ui.dpi = int32(d)
	}

	inst, _, _ := procGetModuleHandleW.Call(0)
	icon, _, _ := procLoadIconW.Call(inst, 1) // the icon embedded at resource ID 1
	cursor, _, _ := procLoadCursorW.Call(0, 32512)
	className := wstr("SlicerHandoffSettings")
	wc := wndClassEx{
		WndProc:    syscall.NewCallback(wndProc),
		Instance:   inst,
		Icon:       icon,
		IconSm:     icon,
		Cursor:     cursor,
		Background: colorBtnFc + 1,
		ClassName:  className,
	}
	wc.Size = uint32(unsafe.Sizeof(wc))
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	style := uintptr(wsOverlapped | wsCaption | wsSysMenu | wsMinimizeBox)
	r := rect{0, 0, ui.px(720), ui.px(598 + headerHeight)}
	procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&r)), style, 0, 0)
	hwnd, _, _ := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(wstr(appTitle))), style,
		cwUseDflt, cwUseDflt, uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), 0, 0, inst, 0)
	if hwnd == 0 {
		messageBox(0, mbIconError, "Couldn't open the settings window.")
		return
	}
	ui.hwnd = hwnd
	ui.font = ui.makeFont(9, 400)
	ui.bold = ui.makeFont(9, 600)
	ui.title = ui.makeFont(15, 600)
	ui.slateBrush, _, _ = procCreateSolidBrush.Call(colorSlate)
	ui.orangeBrush, _, _ = procCreateSolidBrush.Call(colorOrange)
	ui.icon, _, _ = procLoadImageW.Call(inst, 1, 1, uintptr(ui.px(40)), uintptr(ui.px(40)), 0) // IMAGE_ICON
	useDarkTitleBar(hwnd)
	ui.build()
	ui.refreshAll()
	ui.updateTitle()
	procShowWindow.Call(hwnd, swShow)

	var m msg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if d, _, _ := procIsDialogMessageW.Call(hwnd, uintptr(unsafe.Pointer(&m))); d != 0 {
			continue
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// px scales a layout measurement designed at 96 DPI to the screen's DPI.
func (w *settingsWindow) px(v int32) int32 { return v * w.dpi / 96 }

// makeFont creates a Segoe UI font of the given point size and weight.
func (w *settingsWindow) makeFont(points, weight int32) uintptr {
	f, _, _ := procCreateFontW.Call(uintptr(-(points*w.dpi+36)/72), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0,
		uintptr(unsafe.Pointer(wstr("Segoe UI"))))
	return f
}

// add creates a control. y is measured from below the header band.
func (w *settingsWindow) add(id int, class, text string, style uint32, exStyle uint32, x, y, cx, cy int32) uintptr {
	y += headerHeight
	h, _, _ := procCreateWindowExW.Call(uintptr(exStyle), uintptr(unsafe.Pointer(wstr(class))),
		uintptr(unsafe.Pointer(wstr(text))), uintptr(wsChild|wsVisible|style),
		uintptr(w.px(x)), uintptr(w.px(y)), uintptr(w.px(cx)), uintptr(w.px(cy)), w.hwnd, uintptr(id), 0, 0)
	send(h, wmSetFont, w.font, 1)
	if id != 0 {
		w.ctl[id] = h
	}
	return h
}

func (w *settingsWindow) label(text string, x, y, cx int32) {
	w.add(0, "STATIC", text, ssLeft, 0, x, y+4, cx, 20)
}

func (w *settingsWindow) button(id int, text string, x, y, cx int32) {
	w.add(id, "BUTTON", text, wsTabStop|bsPushButton, 0, x, y, cx, 28)
}

func (w *settingsWindow) listView(id int, x, y, cx, cy int32, cols []string, widths []int32) {
	h := w.add(id, "SysListView32", "", wsTabStop|wsGroup|lvsReport|lvsSingleSel|lvsShowSelAlways|lvsNoSortHeader,
		wsExClientEdg, x, y, cx, cy)
	send(h, lvmSetExtStyle, 0, lvsExFullRowSelect|lvsExGridLines)
	for i, c := range cols {
		col := lvColumn{Mask: lvcfText | lvcfWidth, Cx: w.px(widths[i]), Text: wstr(c)}
		send(h, lvmInsertColumnW, uintptr(i), uintptr(unsafe.Pointer(&col)))
	}
}

func (w *settingsWindow) build() {
	// Rules
	h := w.add(0, "BUTTON", "Rules: checked from the top, the first match wins", bsGroupBox, 0, 10, 6, 700, 266)
	send(h, wmSetFont, w.bold, 1)
	w.listView(idRules, 22, 30, 560, 150, []string{"When the", "contains", "open in"}, []int32{100, 230, 205})
	w.button(idRuleUp, "Move up", 594, 30, 104)
	w.button(idRuleDown, "Move down", 594, 64, 104)
	w.button(idRuleRemove, "Remove", 594, 98, 104)

	w.label("When the", 22, 192, 60)
	w.add(idRuleField, "COMBOBOX", "", wsTabStop|wsGroup|wsVScroll|cbsDropDownLst, 0, 84, 192, 118, 200)
	w.label("contains", 208, 192, 55)
	w.add(idRuleWords, "EDIT", "", wsTabStop|wsGroup|esAutoHScroll, wsExClientEdg, 264, 192, 116, 24)
	w.label("open in", 386, 192, 50)
	w.add(idRuleSlicer, "COMBOBOX", "", wsTabStop|wsGroup|wsVScroll|cbsDropDownLst, 0, 438, 192, 144, 200)
	w.button(idRuleAdd, "Add rule", 594, 190, 104)
	w.button(idRuleUpdate, "Update selected", 594, 224, 104)
	w.add(0, "STATIC", "Ignores case; saving slicer also ignores spaces and punctuation. Test a file shows what a project contains.",
		ssLeft, 0, 22, 230, 560, 32)
	for _, f := range fieldChoices {
		send(w.ctl[idRuleField], cbAddString, 0, uintptr(unsafe.Pointer(wstr(fieldLabel(f)))))
	}
	send(w.ctl[idRuleField], cbSetCurSel, 0, 0)

	h = w.add(0, "STATIC", "If no rule matches, open in:", ssLeft, 0, 14, 284, 180, 20)
	send(h, wmSetFont, w.bold, 1)
	w.add(idDefault, "COMBOBOX", "", wsTabStop|wsGroup|wsVScroll|cbsDropDownLst, 0, 196, 280, 200, 200)

	// Slicers
	h = w.add(0, "BUTTON", "Slicers", bsGroupBox, 0, 10, 314, 700, 200)
	send(h, wmSetFont, w.bold, 1)
	w.listView(idSlicers, 22, 336, 560, 100, []string{"Name", "Program"}, []int32{150, 386})
	w.button(idSlicerRemove, "Remove", 594, 336, 104)
	w.button(idSlicerFind, "Find installed", 594, 370, 104)
	w.label("Name", 22, 448, 40)
	w.add(idSlicerName, "EDIT", "", wsTabStop|wsGroup|esAutoHScroll, wsExClientEdg, 64, 448, 130, 24)
	w.label("Program", 204, 448, 55)
	w.add(idSlicerPath, "EDIT", "", wsTabStop|wsGroup|esAutoHScroll, wsExClientEdg, 260, 448, 244, 24)
	w.button(idSlicerBrowse, "Browse...", 508, 446, 74)
	w.button(idSlicerAdd, "Add slicer", 594, 446, 104)
	w.button(idSlicerUpdate, "Update selected", 594, 480, 104)

	// Bottom
	w.add(idStatus, "STATIC", "", ssLeft|ssEndEllipsis, 0, 14, 522, 692, 20)
	w.button(idTest, "Test a file...", 10, 558, 120)
	w.button(idRegister, "Register", 140, 558, 190)
	w.add(idSave, "BUTTON", "Save", wsTabStop|bsDefPushBtn, 0, 500, 558, 100, 28)
	w.button(idClose, "Close", 610, 558, 100)
}

func wndProc(hwnd, m, wParam, lParam uintptr) (result uintptr) {
	// A panic inside a window callback would end the program with no message.
	// Report it instead so the problem can be fixed.
	defer func() {
		if p := recover(); p != nil {
			messageBox(hwnd, mbIconError, fmt.Sprintf("Something went wrong in Slicer Handoff:\n\n%v\n\n"+
				"Please report this at the project's GitHub Issues page.", p))
			result = 0
		}
	}()
	if ui == nil || ui.hwnd == 0 {
		r, _, _ := procDefWindowProcW.Call(hwnd, m, wParam, lParam)
		return r
	}
	switch m {
	case wmCommand:
		ui.onCommand(int(loWord(wParam)), hiWord(wParam))
		return 0
	case wmNotify:
		h := *(**nmhdr)(unsafe.Pointer(&lParam)) // lParam points at an NMHDR owned by the sender
		if h.Code == lvnItemChanged && !ui.refreshing {
			switch int(h.IDFrom) {
			case idRules:
				ui.loadRuleEditor()
			case idSlicers:
				ui.loadSlicerEditor()
			}
		}
		return 0
	case wmClose:
		if ui.confirmClose() {
			procDestroyWindow.Call(hwnd)
		}
		return 0
	case wmPaint:
		ui.paintHeader(hwnd)
		return 0
	case wmCtlColorStatic:
		if lParam == ui.ctl[idStatus] {
			c := colorAction
			if ui.statusOK {
				c = colorOK
			}
			procSetTextColor.Call(wParam, c)
			bg, _, _ := procGetSysColor.Call(colorBtnFc)
			procSetBkColor.Call(wParam, bg)
			brush, _, _ := procGetSysColorBrush.Call(colorBtnFc)
			return brush
		}
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, m, wParam, lParam)
	return r
}

func (w *settingsWindow) onCommand(id int, code uint16) {
	if id == idDefault && code == cbnSelChg {
		if i := w.comboIndex(idDefault); i >= 0 {
			w.cfg.Default = w.cfg.Slicers[i].Name
			w.changed()
		}
		return
	}
	if code != bnClicked {
		return
	}
	switch id {
	case 2: // IDCANCEL: the Esc key
		if w.confirmClose() {
			procDestroyWindow.Call(w.hwnd)
		}
	case idRuleAdd, idRuleUpdate:
		w.saveRule(id == idRuleUpdate)
	case idRuleUp, idRuleDown:
		w.moveRule(id == idRuleUp)
	case idRuleRemove:
		if i := w.selected(idRules); i >= 0 {
			w.cfg.Rules = append(w.cfg.Rules[:i], w.cfg.Rules[i+1:]...)
			w.changed()
			w.refreshRules(min(i, len(w.cfg.Rules)-1))
		}
	case idSlicerAdd, idSlicerUpdate:
		w.saveSlicer(id == idSlicerUpdate)
	case idSlicerRemove:
		w.removeSlicer()
	case idSlicerFind:
		w.findSlicers()
	case idSlicerBrowse:
		w.browseSlicer()
	case idTest:
		w.testFile()
	case idRegister:
		w.toggleRegistration()
	case idSave:
		w.save()
	case idClose:
		if w.confirmClose() {
			procDestroyWindow.Call(w.hwnd)
		}
	}
}

// ---- rules ----

func (w *settingsWindow) loadRuleEditor() {
	i := w.selected(idRules)
	if i < 0 {
		return
	}
	r := w.cfg.Rules[i]
	field := 0
	for i, f := range fieldChoices {
		if f == r.When {
			field = i
		}
	}
	send(w.ctl[idRuleField], cbSetCurSel, uintptr(field), 0)
	setText(w.ctl[idRuleWords], r.Contains)
	w.selectSlicerIn(idRuleSlicer, r.OpenIn)
}

func (w *settingsWindow) saveRule(update bool) {
	words := strings.TrimSpace(getText(w.ctl[idRuleWords]))
	si := w.comboIndex(idRuleSlicer)
	switch {
	case words == "":
		messageBox(w.hwnd, mbIconWarn, "Type the word or words to look for.")
		procSetFocus.Call(w.ctl[idRuleWords])
		return
	case si < 0:
		messageBox(w.hwnd, mbIconWarn, "Choose which slicer to open. Add one under Slicers first if the list is empty.")
		return
	}
	fi := w.comboIndex(idRuleField)
	if fi < 0 {
		fi = 0
	}
	r := Rule{When: fieldChoices[fi], Contains: words, OpenIn: w.cfg.Slicers[si].Name}

	i := w.selected(idRules)
	if update {
		if i < 0 {
			messageBox(w.hwnd, mbIconInfo, "Select a rule in the list to update, or use Add rule.")
			return
		}
		w.cfg.Rules[i] = r
	} else {
		w.cfg.Rules = append(w.cfg.Rules, r)
		i = len(w.cfg.Rules) - 1
	}
	w.changed()
	w.refreshRules(i)
}

func (w *settingsWindow) moveRule(up bool) {
	i := w.selected(idRules)
	j := i + 1
	if up {
		j = i - 1
	}
	if i < 0 || j < 0 || j >= len(w.cfg.Rules) {
		return
	}
	w.cfg.Rules[i], w.cfg.Rules[j] = w.cfg.Rules[j], w.cfg.Rules[i]
	w.changed()
	w.refreshRules(j)
}

// ---- slicers ----

func (w *settingsWindow) loadSlicerEditor() {
	if i := w.selected(idSlicers); i >= 0 {
		setText(w.ctl[idSlicerName], w.cfg.Slicers[i].Name)
		setText(w.ctl[idSlicerPath], w.cfg.Slicers[i].Path)
	}
}

func (w *settingsWindow) browseSlicer() {
	start := filepath.Dir(getText(w.ctl[idSlicerPath]))
	if start == "." {
		start = programDirs()[0]
	}
	p := pickFile(w.hwnd, "Choose the slicer program", "Programs (*.exe)\x00*.exe\x00", start)
	if p == "" {
		return
	}
	setText(w.ctl[idSlicerPath], p)
	if strings.TrimSpace(getText(w.ctl[idSlicerName])) == "" {
		setText(w.ctl[idSlicerName], guessSlicerName(p))
	}
}

// guessSlicerName names a program after the matching known slicer, or its file name.
func guessSlicerName(path string) string {
	base := filepath.Base(path)
	if k := knownByExe(base); k != nil {
		return k.Name
	}
	return strings.TrimSuffix(base, filepath.Ext(base))
}

func (w *settingsWindow) saveSlicer(update bool) {
	s := Slicer{
		Name: strings.TrimSpace(getText(w.ctl[idSlicerName])),
		Path: strings.Trim(strings.TrimSpace(getText(w.ctl[idSlicerPath])), `"`),
	}
	if s.Name == "" {
		messageBox(w.hwnd, mbIconWarn, "Give the slicer a name.")
		procSetFocus.Call(w.ctl[idSlicerName])
		return
	}
	if err := CheckProgram(s.Path); err != nil {
		messageBox(w.hwnd, mbIconWarn, "That program can't be used:\n"+err.Error())
		return
	}
	i := w.selected(idSlicers)
	if update && i < 0 {
		messageBox(w.hwnd, mbIconInfo, "Select a slicer in the list to update, or use Add slicer.")
		return
	}
	if other := w.cfg.Slicer(s.Name); other != nil && (!update || other != &w.cfg.Slicers[i]) {
		messageBox(w.hwnd, mbIconWarn, fmt.Sprintf("There's already a slicer named %q.", other.Name))
		return
	}

	if update {
		old := w.cfg.Slicers[i].Name
		w.cfg.Slicers[i] = s
		w.renameSlicerRefs(old, s.Name)
	} else {
		w.cfg.Slicers = append(w.cfg.Slicers, s)
		i = len(w.cfg.Slicers) - 1
		if w.cfg.Default == "" {
			w.cfg.Default = s.Name
		}
	}
	w.changed()
	w.refreshAll()
	w.selectRow(idSlicers, i)
}

// renameSlicerRefs keeps rules and the default pointing at a renamed slicer.
func (w *settingsWindow) renameSlicerRefs(old, name string) {
	for j := range w.cfg.Rules {
		if strings.EqualFold(w.cfg.Rules[j].OpenIn, old) {
			w.cfg.Rules[j].OpenIn = name
		}
	}
	if strings.EqualFold(w.cfg.Default, old) {
		w.cfg.Default = name
	}
}

func (w *settingsWindow) removeSlicer() {
	i := w.selected(idSlicers)
	if i < 0 {
		return
	}
	name := w.cfg.Slicers[i].Name
	var used int
	for _, r := range w.cfg.Rules {
		if strings.EqualFold(r.OpenIn, name) {
			used++
		}
	}
	if used > 0 && messageBox(w.hwnd, mbYesNo|mbIconQues,
		fmt.Sprintf("%d rule(s) open files in %s. Remove those rules too?", used, name)) != idYes {
		return
	}
	var keep []Rule
	for _, r := range w.cfg.Rules {
		if !strings.EqualFold(r.OpenIn, name) {
			keep = append(keep, r)
		}
	}
	w.cfg.Rules = keep
	w.cfg.Slicers = append(w.cfg.Slicers[:i], w.cfg.Slicers[i+1:]...)
	if strings.EqualFold(w.cfg.Default, name) {
		w.cfg.Default = ""
		if len(w.cfg.Slicers) > 0 {
			w.cfg.Default = w.cfg.Slicers[0].Name
		}
	}
	w.changed()
	w.refreshAll()
}

func (w *settingsWindow) findSlicers() {
	var added []string
	for _, s := range DetectSlicers(programDirs(), findInstalled) {
		if w.cfg.Slicer(s.Name) == nil {
			w.cfg.Slicers = append(w.cfg.Slicers, s)
			added = append(added, s.Name)
		}
	}
	if len(added) == 0 {
		messageBox(w.hwnd, mbIconInfo, "No other installed slicers were found.\n\n"+
			"Use Browse to add a slicer that's installed somewhere unusual, or one that "+
			"Slicer Handoff doesn't know about yet.")
		return
	}
	if w.cfg.Default == "" {
		w.cfg.Default = w.cfg.Slicers[0].Name
	}
	w.changed()
	w.refreshAll()
	text := "Found: " + strings.Join(added, ", ") +
		"\n\nDo you want to auto-generate rules for the detected slicers?\n" +
		"(Each rule routes files saved by that slicer back to itself ('saving slicer contains...'))"
	first := ""
	for _, name := range added {
		for _, k := range knownSlicers {
			if k.Name == name && k.RulesFirst {
				first = name
			}
		}
	}
	if first == "" {
		text += "\n\nAuto-generated rules are added to the bottom of the list."
	} else {
		text += "\n\nAuto-generated rules are added to the bottom of the list, except " + first + ". " +
			"Flashforge files look like OrcaSlicer files, so it uses the rule 'printer contains Flashforge'. " +
			"This rule works best at the top of the list."
	}
	text += "\n\nRules can be edited, reordered, or removed afterwards."
	if messageBox(w.hwnd, mbYesNo|mbIconQues, text) == idYes {
		n := w.cfg.AddAutoRules(added)
		w.refreshRules(-1)
		if n < len(added) {
			messageBox(w.hwnd, mbIconInfo, fmt.Sprintf("Added %d rule(s). The others already had one.", n))
		}
	}
}

// ---- bottom row ----

func (w *settingsWindow) testFile() {
	p := pickFile(w.hwnd, "Choose a file to test", "3MF projects (*.3mf)\x00*.3mf\x00All files\x00*.*\x00", "")
	if p == "" {
		return
	}
	name, why := w.cfg.Decide(p)
	proj, err := ReadProject(p)
	printer, savedBy := proj.Printer, proj.SavedBy
	if printer == "" {
		printer = "(none saved)"
	}
	if savedBy == "" {
		savedBy = "(unknown)"
	}
	if err != nil {
		printer += "\n(couldn't read everything: " + err.Error() + ")"
	}
	if name == "" {
		name = "(no default slicer chosen)"
	}
	note := ""
	if w.dirty {
		note = "\n\nThis uses the settings shown here, including unsaved changes."
	}
	messageBox(w.hwnd, mbIconInfo, fmt.Sprintf("%s\n\nOpens in: %s\nWhy: %s\n\nPrinter: %s\nSaving slicer: %s%s",
		filepath.Base(p), name, why, printer, savedBy, note))
}

func (w *settingsWindow) toggleRegistration() {
	st := currentRegistration()
	if st.registered && st.samePath {
		if messageBox(w.hwnd, mbYesNo|mbIconQues, "Stop using Slicer Handoff for .3mf files?") != idYes {
			return
		}
		if err := unregister(); err != nil {
			messageBox(w.hwnd, mbIconError, err.Error())
		}
	} else {
		if err := register(); err != nil {
			if !errors.Is(err, errCancelled) {
				messageBox(w.hwnd, mbIconError, err.Error())
			}
		} else if !currentRegistration().isDefault {
			messageBox(w.hwnd, mbIconInfo, lastStepText)
		}
	}
	w.refreshStatus()
}

func (w *settingsWindow) save() bool {
	if err := w.cfg.Save(configPath()); err != nil {
		messageBox(w.hwnd, mbIconWarn, "Not saved yet. Please fix:\n\n"+bulletList(err))
		return false
	}
	w.dirty = false
	w.updateTitle()
	return true
}

func (w *settingsWindow) confirmClose() bool {
	if !w.dirty {
		return true
	}
	switch messageBox(w.hwnd, mbYesNoCanc|mbIconQues, "Save your changes before closing?") {
	case idYes:
		return w.save()
	case idNo:
		return true
	}
	return false
}

// ---- refreshing ----

func (w *settingsWindow) changed() {
	w.dirty = true
	w.updateTitle()
}

func (w *settingsWindow) updateTitle() {
	t := appTitle + " " + version
	if w.dirty {
		t += "  (unsaved changes)"
	}
	setText(w.hwnd, t)
}

func (w *settingsWindow) refreshAll() {
	w.refreshSlicers()
	w.refreshRules(w.selected(idRules))
	w.refreshStatus()
}

func (w *settingsWindow) refreshRules(sel int) {
	rows := make([][]string, len(w.cfg.Rules))
	for i, r := range w.cfg.Rules {
		rows[i] = []string{fieldLabel(r.When), r.Contains, r.OpenIn}
	}
	w.fillList(idRules, rows)
	w.selectRow(idRules, sel)
}

func (w *settingsWindow) refreshSlicers() {
	sel := w.selected(idSlicers)
	rows := make([][]string, len(w.cfg.Slicers))
	for i, s := range w.cfg.Slicers {
		rows[i] = []string{s.Name, s.Path}
	}
	w.fillList(idSlicers, rows)
	w.selectRow(idSlicers, sel)

	ruleSel := w.comboIndex(idRuleSlicer)
	for _, id := range []int{idRuleSlicer, idDefault} {
		send(w.ctl[id], cbResetContent, 0, 0)
		for _, s := range w.cfg.Slicers {
			send(w.ctl[id], cbAddString, 0, uintptr(unsafe.Pointer(wstr(s.Name))))
		}
	}
	if ruleSel >= len(w.cfg.Slicers) {
		ruleSel = -1
	}
	send(w.ctl[idRuleSlicer], cbSetCurSel, uintptr(ruleSel), 0)
	w.selectSlicerIn(idDefault, w.cfg.Default)
}

func (w *settingsWindow) refreshStatus() {
	st := currentRegistration()
	var text, button string
	switch {
	case !st.registered:
		text = "Not registered. Click Register so Windows can send .3mf files to Slicer Handoff."
		button = "Register"
	case !st.samePath:
		text = "Registered from a different copy: " + st.path
		button = "Register this copy"
	case st.isDefault:
		text = "Registered, and Windows opens .3mf files with Slicer Handoff."
		button = "Unregister"
	default:
		text = "Registered. Last step: right-click a .3mf > Open with > Choose another app > Slicer Handoff > Always."
		button = "Unregister"
	}
	w.statusOK = st.registered && st.samePath && st.isDefault
	setText(w.ctl[idStatus], text)
	setText(w.ctl[idRegister], button)
	procInvalidateRect.Call(w.ctl[idStatus], 0, 1)
}

// paintHeader draws the branded band across the top: icon, name, tagline
// and an orange accent line.
func (w *settingsWindow) paintHeader(hwnd uintptr) {
	var ps paintStruct
	hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	defer procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))

	var client rect
	procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&client)))
	band := rect{0, 0, client.Right, w.px(headerHeight)}
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&band)), w.slateBrush)
	accent := rect{0, band.Bottom - w.px(3), client.Right, band.Bottom}
	procFillRect.Call(hdc, uintptr(unsafe.Pointer(&accent)), w.orangeBrush)

	if w.icon != 0 {
		procDrawIconEx.Call(hdc, uintptr(w.px(16)), uintptr(w.px(11)), w.icon, uintptr(w.px(40)), uintptr(w.px(40)), 0, 0, 3)
	}
	procSetBkMode.Call(hdc, 1) // transparent
	text := func(font, color uintptr, x, y int32, s string) {
		procSelectObject.Call(hdc, font)
		procSetTextColor.Call(hdc, color)
		u, _ := syscall.UTF16FromString(s)
		procTextOutW.Call(hdc, uintptr(w.px(x)), uintptr(w.px(y)), uintptr(unsafe.Pointer(&u[0])), uintptr(len(u)-1))
	}
	text(w.title, rgb(0xff, 0xff, 0xff), 68, 8, appTitle)
	text(w.font, colorMuted, 69, 36, "Opens every .3mf in the slicer it was made for")
}

// ---- list and combo helpers ----

func (w *settingsWindow) fillList(id int, rows [][]string) {
	h := w.ctl[id]
	w.refreshing = true
	defer func() { w.refreshing = false }()
	send(h, lvmDeleteAllItems, 0, 0)
	for i, row := range rows {
		it := lvItem{Mask: lvifText, Item: int32(i), Text: wstr(row[0])}
		send(h, lvmInsertItemW, 0, uintptr(unsafe.Pointer(&it)))
		for c := 1; c < len(row); c++ {
			sub := lvItem{SubItem: int32(c), Text: wstr(row[c])}
			send(h, lvmSetItemTextW, uintptr(i), uintptr(unsafe.Pointer(&sub)))
		}
	}
}

func (w *settingsWindow) selected(id int) int {
	r := send(w.ctl[id], lvmGetNextItem, ^uintptr(0), lvniSelected)
	return int(int32(r))
}

func (w *settingsWindow) selectRow(id, i int) {
	if i < 0 {
		return
	}
	it := lvItem{StateMask: lvisSelected | lvisFocused, State: lvisSelected | lvisFocused}
	send(w.ctl[id], lvmSetItemState, uintptr(i), uintptr(unsafe.Pointer(&it)))
	send(w.ctl[id], lvmEnsureVisible, uintptr(i), 0)
}

func (w *settingsWindow) comboIndex(id int) int {
	return int(int32(send(w.ctl[id], cbGetCurSel, 0, 0)))
}

func (w *settingsWindow) selectSlicerIn(id int, name string) {
	idx := -1
	for i, s := range w.cfg.Slicers {
		if strings.EqualFold(s.Name, name) {
			idx = i
		}
	}
	send(w.ctl[id], cbSetCurSel, uintptr(idx), 0)
}

func bulletList(err error) string {
	var b strings.Builder
	for _, line := range strings.Split(err.Error(), "\n") {
		b.WriteString("- " + line + "\n")
	}
	return b.String()
}
