; Slicer Handoff installer (NSIS 3).
;
; Installs for the current Windows user only: no admin prompt, nothing
; system-wide. Build from the repository root after building the exe:
;
;   makensis -DVERSION=1.1.0 -DVERSION4=1.1.0.0 installer/SlicerHandoff.nsi
;
; Output: dist/SlicerHandoff-Setup.exe

Unicode true
ManifestDPIAware true
RequestExecutionLevel user
SetCompressor /SOLID lzma

!ifndef VERSION
  !define VERSION "0.0.0-dev"
!endif
!ifndef VERSION4
  !define VERSION4 "0.0.0.0"
!endif

!define APP       "Slicer Handoff"
!define EXE       "SlicerHandoff.exe"
!define PUBLISHER "Ellzray77"
!define URL       "https://github.com/Ellzray77/slicer-handoff"
!define UNINSTKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\SlicerHandoff"
!define SETTINGS  "Software\SlicerHandoff"

Name "${APP}"
OutFile "../dist/SlicerHandoff-Setup.exe"
InstallDir "$LOCALAPPDATA\Programs\SlicerHandoff"
InstallDirRegKey HKCU "${SETTINGS}" "InstallDir"
BrandingText "${APP} ${VERSION}"

; Version info shown under Properties > Details for the installer itself.
VIProductVersion "${VERSION4}"
VIAddVersionKey "ProductName"     "${APP}"
VIAddVersionKey "FileDescription" "${APP} Setup"
VIAddVersionKey "FileVersion"     "${VERSION}"
VIAddVersionKey "ProductVersion"  "${VERSION}"
VIAddVersionKey "LegalCopyright"  "Copyright (c) 2026 Ellzray77. MIT License."

!include "MUI2.nsh"

!define MUI_ICON   "../dist/SlicerHandoff.ico"
!define MUI_UNICON "../dist/SlicerHandoff.ico"
!define MUI_ABORTWARNING

; Artwork from tools/make_installer_art.py
!define MUI_WELCOMEFINISHPAGE_BITMAP   "../dist/installer-sidebar.bmp"
!define MUI_UNWELCOMEFINISHPAGE_BITMAP "../dist/installer-sidebar.bmp"
!define MUI_HEADERIMAGE
!define MUI_HEADERIMAGE_RIGHT
!define MUI_HEADERIMAGE_BITMAP         "../dist/installer-header.bmp"
!define MUI_HEADERIMAGE_UNBITMAP       "../dist/installer-header.bmp"

!define MUI_WELCOMEPAGE_TEXT "This will install ${APP} ${VERSION} for your Windows account.$\r$\n$\r$\n${APP} opens each .3mf file in the slicer it was set up for.$\r$\n$\r$\nNo administrator rights are needed, and nothing is changed for other users."
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "../LICENSE"
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES

!define MUI_FINISHPAGE_TEXT "${APP} is installed.$\r$\n$\r$\nIf you registered it for .3mf files, there's one last step Windows makes you do yourself: right-click any .3mf > Open with > Choose another app > ${APP} > Always."
!define MUI_FINISHPAGE_RUN "$INSTDIR\${EXE}"
!define MUI_FINISHPAGE_RUN_TEXT "Open ${APP} settings"
!define MUI_FINISHPAGE_LINK "Project page and help"
!define MUI_FINISHPAGE_LINK_LOCATION "${URL}"
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "English"

Function .onInit
  SetShellVarContext current
FunctionEnd

Function un.onInit
  SetShellVarContext current
FunctionEnd

Section "${APP} (required)" SecApp
  SectionIn RO
  SetOutPath "$INSTDIR"
  File "../dist/${EXE}"
  WriteUninstaller "$INSTDIR\uninstall.exe"

  WriteRegStr HKCU "${SETTINGS}" "InstallDir" "$INSTDIR"

  ; Listing in Settings > Apps > Installed apps.
  WriteRegStr   HKCU "${UNINSTKEY}" "DisplayName"          "${APP}"
  WriteRegStr   HKCU "${UNINSTKEY}" "DisplayVersion"       "${VERSION}"
  WriteRegStr   HKCU "${UNINSTKEY}" "Publisher"            "${PUBLISHER}"
  WriteRegStr   HKCU "${UNINSTKEY}" "URLInfoAbout"         "${URL}"
  WriteRegStr   HKCU "${UNINSTKEY}" "DisplayIcon"          '"$INSTDIR\${EXE}",0'
  WriteRegStr   HKCU "${UNINSTKEY}" "InstallLocation"      "$INSTDIR"
  WriteRegStr   HKCU "${UNINSTKEY}" "UninstallString"      '"$INSTDIR\uninstall.exe"'
  WriteRegStr   HKCU "${UNINSTKEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINSTKEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTKEY}" "NoRepair" 1
  WriteRegDWORD HKCU "${UNINSTKEY}" "EstimatedSize" 3500
SectionEnd

Section "Start menu shortcut" SecStartMenu
  CreateShortcut "$SMPROGRAMS\${APP}.lnk" "$INSTDIR\${EXE}" "" "$INSTDIR\${EXE}" 0
SectionEnd

Section "Register for .3mf files" SecRegister
  ExecWait '"$INSTDIR\${EXE}" --install --quiet' $0
  StrCmp $0 "0" +2
    DetailPrint "Registration didn't complete (code $0). You can register later from the settings window."
SectionEnd

LangString DESC_App      ${LANG_ENGLISH} "The ${APP} program."
LangString DESC_Start    ${LANG_ENGLISH} "Add ${APP} to the Start menu so you can reach its settings."
LangString DESC_Register ${LANG_ENGLISH} "Let Windows send .3mf files to ${APP}. You'll still choose it once under Open with > Always."
!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecApp}       $(DESC_App)
  !insertmacro MUI_DESCRIPTION_TEXT ${SecStartMenu} $(DESC_Start)
  !insertmacro MUI_DESCRIPTION_TEXT ${SecRegister}  $(DESC_Register)
!insertmacro MUI_FUNCTION_DESCRIPTION_END

Section "Uninstall"
  ; Remove the .3mf registration first, while the program is still here.
  IfFileExists "$INSTDIR\${EXE}" 0 +2
    ExecWait '"$INSTDIR\${EXE}" --uninstall --quiet'

  Delete "$SMPROGRAMS\${APP}.lnk"
  Delete "$INSTDIR\${EXE}"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"

  DeleteRegKey HKCU "${UNINSTKEY}"
  DeleteRegKey HKCU "${SETTINGS}"

  ; Rules and slicer paths live in %APPDATA%\SlicerHandoff. Keep them unless asked.
  IfFileExists "$APPDATA\SlicerHandoff\*.*" 0 done
    MessageBox MB_YESNO|MB_ICONQUESTION "Also delete your ${APP} settings (rules and slicer list)?" /SD IDNO IDNO done
    RMDir /r "$APPDATA\SlicerHandoff"
  done:
SectionEnd
