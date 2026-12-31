Unicode true
!include "MUI2.nsh"
!include "nsDialogs.nsh"
!include "LogicLib.nsh"
!include "WinMessages.nsh"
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
UninstPage custom un.ConfirmPage un.ConfirmPageLeave
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"
!insertmacro MUI_LANGUAGE "English"
LangString RemoveFailed ${LANG_SIMPCHINESE} "无法移除 Termigo。请先从系统托盘退出程序，检查目录权限后重试。"
LangString RemoveFailed ${LANG_ENGLISH} "Could not remove Termigo. Quit it from the system tray, check folder permissions and try again."
LangString InstallBusy ${LANG_SIMPCHINESE} "无法更新 Termigo.exe。请先从系统托盘退出正在运行的 Termigo，再重试安装。"
LangString InstallBusy ${LANG_ENGLISH} "Could not replace Termigo.exe. Quit Termigo from the system tray and try again."
LangString UnConfirmTitle ${LANG_SIMPCHINESE} "卸载 Termigo"
LangString UnConfirmTitle ${LANG_ENGLISH} "Uninstall Termigo"
LangString UnConfirmSubtitle ${LANG_SIMPCHINESE} "从当前计算机移除 Termigo。"
LangString UnConfirmSubtitle ${LANG_ENGLISH} "Remove Termigo from your computer."
LangString UnConfirmText ${LANG_SIMPCHINESE} "将从以下位置卸载 Termigo，点击「卸载」继续。"
LangString UnConfirmText ${LANG_ENGLISH} "Termigo will be uninstalled from the following folder. Click Uninstall to start."
LangString UnLocationLabel ${LANG_SIMPCHINESE} "卸载位置"
LangString UnLocationLabel ${LANG_ENGLISH} "Uninstall from"
LangString UnDeleteData ${LANG_SIMPCHINESE} "同时删除用户数据（%APPDATA%\Termigo，含主机、凭据与配置）"
LangString UnDeleteData ${LANG_ENGLISH} "Also remove user data (%APPDATA%\Termigo: hosts, credentials, and settings)"
LangString UnButton ${LANG_SIMPCHINESE} "卸载(&U)"
LangString UnButton ${LANG_ENGLISH} "&Uninstall"

Var DeleteUserData
Var DeleteDataCheckbox

Function un.onInit
  SetShellVarContext current
  StrCpy $DeleteUserData "0"
FunctionEnd

Function un.ConfirmPage
  !insertmacro MUI_HEADER_TEXT "$(UnConfirmTitle)" "$(UnConfirmSubtitle)"
  nsDialogs::Create 1018
  Pop $0
  ${If} $0 == error
    Abort
  ${EndIf}

  ${NSD_CreateLabel} 0 0 100% 20u "$(UnConfirmText)"
  Pop $0

  ${NSD_CreateLabel} 0 26u 100% 10u "$(UnLocationLabel)"
  Pop $0

  ${NSD_CreateText} 0 38u 100% 13u "$INSTDIR"
  Pop $0
  SendMessage $0 ${EM_SETREADONLY} 1 0

  ${NSD_CreateCheckbox} 0 62u 100% 18u "$(UnDeleteData)"
  Pop $DeleteDataCheckbox
  ${If} $DeleteUserData == ${BST_CHECKED}
    ${NSD_Check} $DeleteDataCheckbox
  ${EndIf}

  GetDlgItem $0 $HWNDPARENT 1
  SendMessage $0 ${WM_SETTEXT} 0 "STR:$(UnButton)"

  nsDialogs::Show
FunctionEnd

Function un.ConfirmPageLeave
  ${NSD_GetState} $DeleteDataCheckbox $DeleteUserData
FunctionEnd

Section "Termigo"
  SetShellVarContext current
  SetOutPath "$INSTDIR"
  IfFileExists "$INSTDIR\Termigo.exe" 0 install_exe
  ClearErrors
  Delete "$INSTDIR\Termigo.exe"
  IfErrors 0 install_exe
  MessageBox MB_ICONSTOP|MB_OK "$(InstallBusy)" /SD IDOK
  SetErrorLevel 2
  Abort
  install_exe:
  ClearErrors
  File "..\..\bin\Termigo.exe"
  IfErrors 0 installed_exe
  MessageBox MB_ICONSTOP|MB_OK "$(InstallBusy)" /SD IDOK
  SetErrorLevel 2
  Abort
  installed_exe:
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
  ${If} $DeleteUserData == ${BST_CHECKED}
  ${AndIf} $APPDATA != ""
    RMDir /r "$APPDATA\Termigo"
  ${EndIf}
SectionEnd
