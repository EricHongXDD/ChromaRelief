; ChromaRelief 仅安装到当前账户。移除程序时保留档案和用户项目。
Unicode true
ManifestDPIAware true
RequestExecutionLevel user
SetCompressor /SOLID lzma
!include "MUI2.nsh"
!include "x64.nsh"
!define UNINSTALL_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\ChromaRelief"
!define PRODUCT "ChromaRelief"
Name "ChromaRelief (${ARCH})"
OutFile "dist/chromarelief-windows-${ARCH}-setup.exe"
InstallDir "$LOCALAPPDATA\Programs\ChromaRelief"
InstallDirRegKey HKCU "${UNINSTALL_KEY}" "InstallLocation"
VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "ChromaRelief"
VIAddVersionKey "CompanyName" "EricHongXDD"
VIAddVersionKey "FileDescription" "ChromaRelief ${ARCH} Setup"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "Copyright © 2026 EricHongXDD"
!define MUI_ICON "packaging/icon.ico"
!define MUI_UNICON "packaging/icon.ico"
!define MUI_ABORTWARNING
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "LICENSE"
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN "$INSTDIR\ChromaRelief.exe"
!define MUI_FINISHPAGE_RUN_NOTCHECKED
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "SimpChinese"

Function .onInit
  ${IfNot} ${RunningX64}
    MessageBox MB_ICONSTOP "ChromaRelief requires 64-bit Windows."
    Abort
  ${EndIf}
  ; 用系统 API 获取本机架构，避免把 ARM64 包装在 Intel / AMD 电脑上。
  !if "${ARCH}" == "arm64"
    System::Call 'kernel32::IsWow64Process2(p -1, *i .r0, *i .r1) i.r2'
    IntOp $1 $1 & 0xFFFF
    ${If} $2 != 1
    ${OrIf} $1 != 0xaa64
      MessageBox MB_ICONSTOP "This build requires Windows on ARM64."
      Abort
    ${EndIf}
  !endif
FunctionEnd

Section
  SetShellVarContext current
  SetOutPath "$INSTDIR"
  File /oname=ChromaRelief.exe "dist/chromarelief-windows-${ARCH}.exe"
  File /oname=LICENSE.txt "LICENSE"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateShortcut "$SMPROGRAMS\ChromaRelief.lnk" "$INSTDIR\ChromaRelief.exe"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayName" "ChromaRelief (${ARCH})"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "DisplayIcon" "$INSTDIR\ChromaRelief.exe"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "Publisher" "EricHongXDD"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "URLInfoAbout" "https://github.com/EricHongXDD/ChromaRelief"
  WriteRegStr HKCU "${UNINSTALL_KEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTALL_KEY}" "NoRepair" 1
SectionEnd

Section "Uninstall"
  SetShellVarContext current
  Delete "$SMPROGRAMS\ChromaRelief.lnk"
  Delete "$INSTDIR\ChromaRelief.exe"
  Delete "$INSTDIR\LICENSE.txt"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  DeleteRegKey HKCU "${UNINSTALL_KEY}"
SectionEnd
