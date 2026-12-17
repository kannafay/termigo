Unicode true
!include "MUI2.nsh"
!define PRODUCT_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\Termigo"
Name "Termigo"
OutFile "..\..\bin\${PREFIX}-setup.exe"
InstallDir "$LOCALAPPDATA\Programs\Termigo"
RequestExecutionLevel user
SetCompressor /SOLID lzma
VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "Termigo"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "FileDescription" "Termigo Setup"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "Termigo"
!define MUI_ICON "termigo.ico"
!define MUI_UNICON "termigo.ico"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN "$INSTDIR\Termigo.exe"
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"
!insertmacro MUI_LANGUAGE "English"
LangString RemoveFailed ${LANG_SIMPCHINESE} "无法移除 Termigo。请先从系统托盘退出程序，检查目录权限后重试。"
LangString RemoveFailed ${LANG_ENGLISH} "Could not remove Termigo. Quit it from the system tray, check folder permissions and try again."

Section "Termigo"
  SetShellVarContext current
  SetOutPath "$INSTDIR"
  File "..\..\bin\Termigo.exe"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateShortCut "$SMPROGRAMS\Termigo.lnk" "$INSTDIR\Termigo.exe"
  WriteRegStr HKCU "${PRODUCT_KEY}" "DisplayName" "Termigo"
  WriteRegStr HKCU "${PRODUCT_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${PRODUCT_KEY}" "DisplayIcon" "$INSTDIR\Termigo.exe"
  WriteRegStr HKCU "${PRODUCT_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${PRODUCT_KEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegDWORD HKCU "${PRODUCT_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${PRODUCT_KEY}" "NoRepair" 1
SectionEnd

Section "Uninstall"
  SetShellVarContext current
  ; A window closed to the tray can still hold the executable open.
  IfFileExists "$INSTDIR\Termigo.exe" 0 removed
  ClearErrors
  Delete "$INSTDIR\Termigo.exe"
  IfErrors 0 removed
  MessageBox MB_ICONSTOP|MB_OK "$(RemoveFailed)" /SD IDOK
  SetErrorLevel 2
  Abort
  removed:
  Delete "$SMPROGRAMS\Termigo.lnk"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  DeleteRegKey HKCU "${PRODUCT_KEY}"
SectionEnd
