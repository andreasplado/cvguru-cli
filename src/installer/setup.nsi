; CVGuru Agent — Windows installer (per-user, no admin rights)
Unicode true
SetCompressor /SOLID lzma
RequestExecutionLevel user
ManifestDPIAware true

!define APP      "CVGuru Agent"
!define VERSION  "1.3.0"
!define UNKEY    "Software\Microsoft\Windows\CurrentVersion\Uninstall\CVGuruAgent"
!define TASK     "CVGuru Agent"

Name "${APP}"
OutFile "..\dist\CVGuru-Agent-Setup.exe"
InstallDir "$LOCALAPPDATA\Programs\CVGuru"
InstallDirRegKey HKCU "${UNKEY}" "InstallLocation"
BrandingText "cvguru.ee"
VIProductVersion "1.3.0.0"
VIAddVersionKey /LANG=1033 "ProductName" "${APP}"
VIAddVersionKey /LANG=1033 "FileDescription" "${APP} Setup"
VIAddVersionKey /LANG=1033 "CompanyName" "CVGuru"
VIAddVersionKey /LANG=1033 "FileVersion" "${VERSION}"
VIAddVersionKey /LANG=1033 "LegalCopyright" "CVGuru"

!include "MUI2.nsh"
!include "FileFunc.nsh"

!define MUI_ICON   "app.ico"
!define MUI_UNICON "app.ico"
!define MUI_WELCOMEFINISHPAGE_BITMAP   "wizard.bmp"
!define MUI_UNWELCOMEFINISHPAGE_BITMAP "wizard.bmp"
!define MUI_HEADERIMAGE
!define MUI_HEADERIMAGE_RIGHT
!define MUI_HEADERIMAGE_BITMAP   "header.bmp"
!define MUI_HEADERIMAGE_UNBITMAP "header.bmp"
!define MUI_ABORTWARNING
!define MUI_COMPONENTSPAGE_SMALLDESC
!define MUI_LANGDLL_REGISTRY_ROOT "HKCU"
!define MUI_LANGDLL_REGISTRY_KEY  "${UNKEY}"
!define MUI_LANGDLL_REGISTRY_VALUENAME "Language"
!define MUI_LANGDLL_ALLLANGUAGES

!define MUI_WELCOMEPAGE_TITLE "$(t_welcome_title)"
!define MUI_WELCOMEPAGE_TEXT  "$(t_welcome_text)"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_TITLE "$(t_finish_title)"
!define MUI_FINISHPAGE_TEXT  "$(t_finish_text)"
!define MUI_FINISHPAGE_RUN "$INSTDIR\cvguru.exe"
!define MUI_FINISHPAGE_RUN_TEXT "$(t_finish_run)"
!define MUI_FINISHPAGE_LINK "cvguru.ee"
!define MUI_FINISHPAGE_LINK_LOCATION "https://cvguru.ee"
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_WELCOME
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_UNPAGE_FINISH

!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "Estonian"

; ── texts ───────────────────────────────────────────────────────────────
LangString t_welcome_title ${LANG_ENGLISH}  "Welcome to CVGuru Agent"
LangString t_welcome_title ${LANG_ESTONIAN} "Tere tulemast — CVGuru Agent"
LangString t_welcome_text  ${LANG_ENGLISH}  "CVGuru Agent finds jobs and applies for you — or finds and invites candidates if you are hiring.$\r$\n$\r$\nThe agent works on the cvguru.ee server, so it keeps going even when this computer is off. This program lets you sign in, choose what it looks for and see what it did.$\r$\n$\r$\nNo administrator rights are needed.$\r$\n$\r$\nClick Next to continue."
LangString t_welcome_text  ${LANG_ESTONIAN} "CVGuru Agent otsib sulle tööd ja kandideerib sinu eest — või leiab ja kutsub kandidaate, kui sa värbad.$\r$\n$\r$\nAgent töötab cvguru.ee serveris, nii et see jätkab ka siis, kui arvuti on väljas. Selle programmiga logid sisse, valid, mida agent otsib, ja näed, mida ta tegi.$\r$\n$\r$\nAdministraatori õigusi pole vaja.$\r$\n$\r$\nJätkamiseks vajuta Edasi."
LangString t_finish_title  ${LANG_ENGLISH}  "CVGuru Agent is installed"
LangString t_finish_title  ${LANG_ESTONIAN} "CVGuru Agent on paigaldatud"
LangString t_finish_text   ${LANG_ENGLISH}  "Open it from the Start menu or the desktop.$\r$\n$\r$\nIn a terminal you can also type commands, for example:$\r$\n   cvguru status$\r$\n   cvguru run$\r$\n   cvguru help"
LangString t_finish_text   ${LANG_ESTONIAN} "Ava see Start-menüüst või töölaualt.$\r$\n$\r$\nTerminalis saad kasutada ka käske, näiteks:$\r$\n   cvguru status$\r$\n   cvguru run$\r$\n   cvguru help"
LangString t_finish_run    ${LANG_ENGLISH}  "Open CVGuru Agent and sign in"
LangString t_finish_run    ${LANG_ESTONIAN} "Ava CVGuru Agent ja logi sisse"
LangString t_sec_core      ${LANG_ENGLISH}  "CVGuru Agent (required)"
LangString t_sec_core      ${LANG_ESTONIAN} "CVGuru Agent (kohustuslik)"
LangString t_sec_desk      ${LANG_ENGLISH}  "Desktop shortcut"
LangString t_sec_desk      ${LANG_ESTONIAN} "Otsetee töölauale"
LangString t_sec_notify    ${LANG_ENGLISH}  "Background helper (notifications, CV sync)"
LangString t_sec_notify    ${LANG_ESTONIAN} "Taustaabiline (teated, CV sünkroon)"
LangString t_d_core        ${LANG_ENGLISH}  "The program, Start menu shortcuts and the 'cvguru' command for terminals."
LangString t_d_core        ${LANG_ESTONIAN} "Programm, Start-menüü otseteed ja käsk 'cvguru' terminali jaoks."
LangString t_d_desk        ${LANG_ENGLISH}  "Put a CVGuru Agent icon on the desktop."
LangString t_d_desk        ${LANG_ESTONIAN} "Lisa CVGuru Agendi ikoon töölauale."
LangString t_d_notify      ${LANG_ENGLISH}  "Starts with Windows: notifications for agent results, new messages and application status changes, keeps your CV file in sync. No windows, no admin rights."
LangString t_d_notify      ${LANG_ESTONIAN} "Käivitub koos Windowsiga: teated agendi tulemustest, uutest sõnumitest ja kandideerimiste muutustest, hoiab CV faili sünkroonis. Ilma akende ja administraatori õigusteta."
LangString t_sc_cli        ${LANG_ENGLISH}  "CVGuru Agent (command line)"
LangString t_sc_cli        ${LANG_ESTONIAN} "CVGuru Agent (käsurida)"

; ── PATH helpers (PowerShell keeps long PATH values intact) ──────────────
!macro PathAdd
  nsExec::Exec `powershell -NoProfile -ExecutionPolicy Bypass -WindowStyle Hidden -Command "$$d='$INSTDIR'; $$p=[Environment]::GetEnvironmentVariable('Path','User'); $$l=@($$p -split ';' | ?{ $$_ -and $$_ -ne $$d }); $$l+=$$d; [Environment]::SetEnvironmentVariable('Path', ($$l -join ';'), 'User')"`
  Pop $0
!macroend
!macro PathRemove
  nsExec::Exec `powershell -NoProfile -ExecutionPolicy Bypass -WindowStyle Hidden -Command "$$d='$INSTDIR'; $$p=[Environment]::GetEnvironmentVariable('Path','User'); $$l=@($$p -split ';' | ?{ $$_ -and $$_ -ne $$d }); [Environment]::SetEnvironmentVariable('Path', ($$l -join ';'), 'User')"`
  Pop $0
!macroend

; ── sections ────────────────────────────────────────────────────────────
Section "$(t_sec_core)" SecCore
  SectionIn RO
  nsExec::Exec 'taskkill /f /im cvguruw.exe'
  Pop $0
  SetOutPath "$INSTDIR"
  File "..\build\cvguru.exe"
  File "..\build\cvguruw.exe"
  File "app.ico"
  File "..\README.md"
  WriteUninstaller "$INSTDIR\Uninstall.exe"

  CreateDirectory "$SMPROGRAMS\CVGuru"
  CreateShortcut "$SMPROGRAMS\CVGuru\CVGuru Agent.lnk" "$INSTDIR\cvguru.exe" "" "$INSTDIR\app.ico" 0
  CreateShortcut "$SMPROGRAMS\CVGuru\$(t_sc_cli).lnk" "$SYSDIR\cmd.exe" '/k "cd /d %USERPROFILE% && set "PATH=%PATH%;$INSTDIR" && cvguru help"' "$INSTDIR\app.ico" 0
  CreateShortcut "$SMPROGRAMS\CVGuru\cvguru.ee.lnk" "https://cvguru.ee"

  !insertmacro PathAdd

  WriteRegStr   HKCU "${UNKEY}" "DisplayName" "${APP}"
  WriteRegStr   HKCU "${UNKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr   HKCU "${UNKEY}" "Publisher" "CVGuru"
  WriteRegStr   HKCU "${UNKEY}" "URLInfoAbout" "https://cvguru.ee"
  WriteRegStr   HKCU "${UNKEY}" "DisplayIcon" "$INSTDIR\app.ico"
  WriteRegStr   HKCU "${UNKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr   HKCU "${UNKEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr   HKCU "${UNKEY}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNKEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNKEY}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  IntFmt $0 "0x%08X" $0
  WriteRegDWORD HKCU "${UNKEY}" "EstimatedSize" "$0"
SectionEnd

Section "$(t_sec_desk)" SecDesk
  CreateShortcut "$DESKTOP\CVGuru Agent.lnk" "$INSTDIR\cvguru.exe" "" "$INSTDIR\app.ico" 0
SectionEnd

Section "$(t_sec_notify)" SecNotify
  ; background helper: starts at every login, waits quietly until the user signs in
  nsExec::Exec `schtasks /delete /f /tn "${TASK}"`
  Pop $0
  nsExec::Exec `schtasks /create /f /sc onlogon /rl limited /tn "${TASK} helper" /tr "\"$INSTDIR\cvguruw.exe\" helper"`
  Pop $0
  Exec '"$INSTDIR\cvguruw.exe" helper'
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecCore}   "$(t_d_core)"
  !insertmacro MUI_DESCRIPTION_TEXT ${SecDesk}   "$(t_d_desk)"
  !insertmacro MUI_DESCRIPTION_TEXT ${SecNotify} "$(t_d_notify)"
!insertmacro MUI_FUNCTION_DESCRIPTION_END

Function .onInit
  !insertmacro MUI_LANGDLL_DISPLAY
FunctionEnd

; ── uninstall ───────────────────────────────────────────────────────────
Function un.onInit
  !insertmacro MUI_UNGETLANGUAGE
FunctionEnd

Section "Uninstall"
  nsExec::Exec `schtasks /delete /f /tn "${TASK} helper"`
  Pop $0
  nsExec::Exec `schtasks /delete /f /tn "${TASK}"`
  Pop $0
  nsExec::Exec 'taskkill /f /im cvguruw.exe'
  Pop $0
  nsExec::Exec '"$INSTDIR\cvguru.exe" logout'
  Pop $0
  !insertmacro PathRemove

  Delete "$DESKTOP\CVGuru Agent.lnk"
  RMDir /r "$SMPROGRAMS\CVGuru"
  Delete "$INSTDIR\cvguru.exe"
  Delete "$INSTDIR\cvguruw.exe"
  Delete "$INSTDIR\app.ico"
  Delete "$INSTDIR\README.md"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  RMDir /r "$APPDATA\cvguru"
  DeleteRegKey HKCU "${UNKEY}"
SectionEnd
