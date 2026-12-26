; DipDesk installer. Build from the project folder, after building dist/DipDesk-RF-Toolbox.exe:
;   makensis -DVERSION=x.y.z installer/rf-toolbox.nsi
; Installs for the current user only, so Windows does not ask for an administrator.

Target amd64-unicode
!ifndef VERSION
  !error "Pass the version: makensis -DVERSION=x.y.z installer/rf-toolbox.nsi"
!endif
!define UNINST "Software\Microsoft\Windows\CurrentVersion\Uninstall\DipDeskRFToolbox"
!define HOME "https://github.com/alvarezschanz-wq/DipDesk"

Name "DipDesk RF Toolbox"
OutFile "../dist/DipDesk-RF-Toolbox-${VERSION}-Setup.exe"
InstallDir "$LOCALAPPDATA\Programs\DipDesk RF Toolbox"
InstallDirRegKey HKCU "${UNINST}" "InstallLocation"
RequestExecutionLevel user
SetCompressor /SOLID lzma
BrandingText "DipDesk RF Toolbox ${VERSION}"
ManifestDPIAware true

VIProductVersion "0.6.0.1"
VIAddVersionKey "ProductName" "DipDesk RF Toolbox"
VIAddVersionKey "FileDescription" "DipDesk setup"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "GNU GPL v3 or later"

!include "MUI2.nsh"
!include "LogicLib.nsh"
!include "x64.nsh"
!include "WinVer.nsh"
!include "FileFunc.nsh"

!define MUI_ICON "dipdesk.ico"
!define MUI_UNICON "dipdesk.ico"
!define MUI_WELCOMEFINISHPAGE_BITMAP "welcome.bmp"
!define MUI_ABORTWARNING
!define MUI_WELCOMEPAGE_TITLE "Install DipDesk RF Toolbox ${VERSION}"
!define MUI_WELCOMEPAGE_TEXT "DipDesk RF Toolbox adds support for NanoVNA-F1 running DipStick RF Toolbox.$\r$\n$\r$\nIf DipDesk is open, close it first. Calibrations, saved results and settings from an earlier version are kept.$\r$\n$\r$\nClick Next to continue."
!insertmacro MUI_PAGE_WELCOME
!define MUI_LICENSEPAGE_BUTTON "&Next >"
!define MUI_LICENSEPAGE_TEXT_BOTTOM "DipDesk is free software. You don't have to accept the license to use it, only to share or change it."
!insertmacro MUI_PAGE_LICENSE "../LICENSE"
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN "$INSTDIR\DipDesk-RF-Toolbox.exe"
!define MUI_FINISHPAGE_RUN_TEXT "Start DipDesk RF Toolbox"
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"

; A running program cannot be replaced: wait until it is closed
!macro WAITCLOSED un
Function ${un}WaitClosed
  retry:
  ${If} ${FileExists} "$INSTDIR\DipDesk-RF-Toolbox.exe"
    ClearErrors
    FileOpen $0 "$INSTDIR\DipDesk-RF-Toolbox.exe" a
    ${If} ${Errors}
      MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "DipDesk is still open. Close it, then choose Retry." /SD IDCANCEL IDRETRY retry
      SetErrorLevel 2
      Abort "DipDesk is still open."
    ${EndIf}
    FileClose $0
  ${EndIf}
FunctionEnd
!macroend
!insertmacro WAITCLOSED ""
!insertmacro WAITCLOSED "un."

Function .onInit
  ${IfNot} ${RunningX64}
  ${OrIfNot} ${AtLeastWin10}
    MessageBox MB_OK|MB_ICONSTOP "DipDesk needs 64-bit Windows 10 or 11." /SD IDOK
    SetErrorLevel 3
    Abort
  ${EndIf}
FunctionEnd

Section "DipDesk RF Toolbox" SecMain
  SectionIn RO
  Call WaitClosed
  SetOutPath "$INSTDIR"
  File "../dist/DipDesk-RF-Toolbox.exe"
  File /oname=RF-Toolbox-LICENSE.txt "../LICENSE"
  File /oname=RF-Toolbox-README.txt "../README.md"
  File /oname=RF-Toolbox-RC1.txt "../docs/RF-Toolbox-RC1.md"
  WriteUninstaller "$INSTDIR\Uninstall-RF-Toolbox.exe"
  CreateShortcut "$SMPROGRAMS\DipDesk RF Toolbox.lnk" "$INSTDIR\DipDesk-RF-Toolbox.exe" "" "$INSTDIR\DipDesk-RF-Toolbox.exe" 0 SW_SHOWNORMAL "" "Antenna analyzer for the NanoVNA"
  WriteRegStr HKCU "${UNINST}" "DisplayName" "DipDesk RF Toolbox"
  WriteRegStr HKCU "${UNINST}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINST}" "DisplayIcon" "$INSTDIR\DipDesk-RF-Toolbox.exe"
  WriteRegStr HKCU "${UNINST}" "Publisher" "LU1WBA / DipDesk contributors"
  WriteRegStr HKCU "${UNINST}" "URLInfoAbout" "${HOME}"
  WriteRegStr HKCU "${UNINST}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINST}" "UninstallString" '"$INSTDIR\Uninstall-RF-Toolbox.exe"'
  WriteRegStr HKCU "${UNINST}" "QuietUninstallString" '"$INSTDIR\Uninstall-RF-Toolbox.exe" /S'
  WriteRegDWORD HKCU "${UNINST}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINST}" "NoRepair" 1
  ${GetSize} "$INSTDIR" "/S=0K" $0 $1 $2
  IntFmt $0 "0x%08X" $0
  WriteRegDWORD HKCU "${UNINST}" "EstimatedSize" "$0"
SectionEnd

Section "Desktop shortcut" SecDesk
  CreateShortcut "$DESKTOP\DipDesk RF Toolbox.lnk" "$INSTDIR\DipDesk-RF-Toolbox.exe" "" "$INSTDIR\DipDesk-RF-Toolbox.exe" 0 SW_SHOWNORMAL "" "Antenna analyzer for the NanoVNA"
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecMain} "The app, with a Start menu shortcut."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecDesk} "A DipDesk icon on your desktop."
!insertmacro MUI_FUNCTION_DESCRIPTION_END

Section "Uninstall"
  Call un.WaitClosed
  ; Only what was installed: never a whole folder the user may have chosen
  Delete "$INSTDIR\DipDesk-RF-Toolbox.exe"
  Delete "$INSTDIR\RF-Toolbox-LICENSE.txt"
  Delete "$INSTDIR\RF-Toolbox-README.txt"
  Delete "$INSTDIR\RF-Toolbox-RC1.txt"
  Delete "$INSTDIR\Uninstall-RF-Toolbox.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\DipDesk RF Toolbox.lnk"
  Delete "$DESKTOP\DipDesk RF Toolbox.lnk"
  DeleteRegKey HKCU "${UNINST}"
  ; Always retain the shared DD1-DD3 settings and calibration data.
SectionEnd
