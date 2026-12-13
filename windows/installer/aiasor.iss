; AI’a Sor Windows kurulumu (Inno Setup 6). Yönetici izni istemez: kullanıcının kendi klasörüne kurulur.
; Derleme: iscc /DAppVersion=0.1.0 windows\installer\aiasor.iss  (önce: sh windows/build.sh 0.1.0)
; İmzasız: SmartScreen ilk açılışta "Ek bilgi › Yine de çalıştır" ister (windows/KURULUM.md).

#ifndef AppVersion
  #define AppVersion "0.1.0"
#endif
; VersionInfoVersion yalnızca sayı kabul eder: "1.2.0-beta" → "1.2.0".
#define DashPos Pos("-", AppVersion)
#if DashPos > 0
  #define NumVersion Copy(AppVersion, 1, DashPos - 1)
#else
  #define NumVersion AppVersion
#endif

[Setup]
AppId={{6F0A3C2E-5B7D-4E8A-9C1F-2D4B6A8E0C11}
AppName=AI’a Sor
AppVersion={#AppVersion}
AppVerName=AI’a Sor {#AppVersion}
AppPublisher=AI’a Sor
DefaultDirName={localappdata}\Programs\AIaSor
DefaultGroupName=AI’a Sor
DisableProgramGroupPage=yes
DisableDirPage=yes
DisableReadyPage=yes
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
MinVersion=10.0.17763
OutputDir=..\dist-kurulum
OutputBaseFilename=AI-a-Sor-{#AppVersion}-Windows-Kurulum
SetupIconFile=..\..\shared\simge\aiasor.ico
UninstallDisplayIcon={app}\AIaSor.exe
UninstallDisplayName=AI’a Sor
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
CloseApplications=yes
RestartApplications=no
VersionInfoVersion={#NumVersion}
VersionInfoProductName=AI’a Sor
VersionInfoDescription=AI’a Sor kurulumu

[Languages]
Name: "tr"; MessagesFile: "compiler:Languages\Turkish.isl"

[Tasks]
Name: "baslat"; Description: "Windows açılınca başlat (önerilir; kısayollar hep hazır olur)"
Name: "masaustu"; Description: "Masaüstüne kısayol koy"; Flags: unchecked

[Files]
Source: "..\dist\AIaSor.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\dist\aiasor-core.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\dist\yanit-kurali-mac.txt"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\dist\AIaSor.ico"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\AI’a Sor"; Filename: "{app}\AIaSor.exe"
Name: "{userdesktop}\AI’a Sor"; Filename: "{app}\AIaSor.exe"; Tasks: masaustu

[Registry]
; Uygulamadaki "Windows açılınca başlat" seçeneğiyle aynı değer.
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "AIaSor"; ValueData: """{app}\AIaSor.exe"" --arka-plan"; Flags: uninsdeletevalue; Tasks: baslat

[Run]
Filename: "{app}\AIaSor.exe"; Description: "AI’a Sor’u şimdi aç"; Flags: nowait postinstall skipifsilent

[UninstallRun]
Filename: "{sys}\taskkill.exe"; Parameters: "/F /T /IM AIaSor.exe"; Flags: runhidden; RunOnceId: "AIaSorKapat"

[UninstallDelete]
; Yalnızca model listesi, ayarlar ve sayısal ölçüm günlüğü (konuşma diske yazılmaz).
Type: filesandordirs; Name: "{localappdata}\aia-sor"
