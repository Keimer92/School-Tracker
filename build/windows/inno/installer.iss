; Instalador de School Tracker con Inno Setup 7 (x64, x86 y ARM64).
;
; Instalación POR USUARIO (obligatoria para el auto-actualizador): el
; `pkg/updater` de Wails crea la carpeta de staging junto al binario y lo
; reemplaza; en Program Files el usuario no tiene escritura. Por eso
; PrivilegesRequired=lowest y DefaultDirName va en LOCALAPPDATA.
;
; La arquitectura se elige con /DAppX64, /DAppX86 o /DAppArm64 (por defecto x64)
; y la versión con /DAppVersion=1.1.2. El AppId no debe cambiar nunca.

#ifndef AppVersion
  #define AppVersion "1.1.2"
#endif
#ifndef AppName
  #define AppName "School Tracker"
#endif
#ifndef AppExe
  #define AppExe "school-tracker.exe"
#endif
#ifndef AppPublisher
  #define AppPublisher "Keimer Labs"
#endif
#ifndef SourceDir
  #define SourceDir "..\..\..\bin"
#endif
#ifndef OutputDir
  #define OutputDir "..\..\..\bin"
#endif
#ifndef OutputBaseFilename
  #define OutputBaseFilename "School-Tracker-setup"
#endif

[Setup]
AppId={{B8F5D2E3-4C6A-4B9A-8D7E-2F3A4B5C6D7E}
AppName={#AppName}
AppVersion={#AppVersion}
AppVerName={#AppName} {#AppVersion}
AppPublisher={#AppPublisher}
DefaultDirName={localappdata}\Programs\{#AppName}
DefaultGroupName={#AppName}
DisableProgramGroupPage=yes
OutputDir={#OutputDir}
OutputBaseFilename={#OutputBaseFilename}
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
PrivilegesRequired=lowest
CloseApplications=force
RestartApplications=no
SetupIconFile=..\icon.ico
UninstallDisplayIcon={app}\{#AppExe}
VersionInfoVersion={#AppVersion}.0
VersionInfoProductVersion={#AppVersion}
VersionInfoCompany={#AppPublisher}
VersionInfoDescription={#AppName} Installer
VersionInfoProductName={#AppName}

#ifdef AppArm64
ArchitecturesAllowed=arm64
ArchitecturesInstallIn64BitMode=arm64
#endif
#ifdef AppX86
ArchitecturesAllowed=x86compatible
#endif
#ifndef AppArm64
#ifndef AppX86
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
#endif
#endif

[Languages]
Name: "spanish"; MessagesFile: "compiler:Languages\Spanish.isl"

[Tasks]
Name: "desktopicon"; Description: "Crear un acceso directo en el escritorio"; GroupDescription: "Accesos directos:"; Flags: unchecked

[Files]
Source: "{#SourceDir}\{#AppExe}"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#SourceDir}\resources\*"; DestDir: "{app}\resources"; Flags: ignoreversion recursesubdirs createallsubdirs skipifsourcedoesntexist
; Runtime de WebView2 (solo se ejecuta si falta en la máquina).
Source: "..\nsis\MicrosoftEdgeWebview2Setup.exe"; DestDir: "{tmp}"; Flags: deleteafterinstall skipifsourcedoesntexist; Check: NeedsWebView2

[Icons]
Name: "{group}\{#AppName}"; Filename: "{app}\{#AppExe}"
Name: "{autodesktop}\{#AppName}"; Filename: "{app}\{#AppExe}"; Tasks: desktopicon

[Run]
Filename: "{tmp}\MicrosoftEdgeWebview2Setup.exe"; Parameters: "/silent /install"; StatusMsg: "Instalando Microsoft Edge WebView2..."; Flags: waituntilterminated; Check: NeedsWebView2
Filename: "{app}\{#AppExe}"; Description: "Abrir {#AppName}"; Flags: nowait postinstall skipifsilent

[Code]
function NeedsWebView2(): Boolean;
begin
  Result := not RegKeyExists(HKLM, 'SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}')
        and not RegKeyExists(HKLM, 'SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}')
        and not RegKeyExists(HKCU, 'Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}');
end;
