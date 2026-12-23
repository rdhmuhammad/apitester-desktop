; Inno Setup Script for Apitester Desktop
; Compile with: ISCC.exe setup.iss
; Staging:      ISCC.exe /DStaging /DMyAppVersion=X.Y.Z-staging.N setup.iss
;
; The staging build is a separate app ("Apitester Staging"): its own AppId (uninstall entry),
; install folder, shortcuts, data folder, and executable names. Installing, upgrading or
; uninstalling one never stops, overwrites or deletes the other.

#ifdef Staging
  #define MyAppName "Apitester Staging"
  #define MyAppIdGuid "0EDACA60-AC5B-4C01-AAE5-284DA9027727"
  #define MyAppExeName "apitester-staging.exe"
  #define MyBackendExeName "apitester-staging-backend.exe"
  #define MyInstallerBaseName "Apitester-Staging-Setup-v"
#else
  #define MyAppName "Apitester"
  #define MyAppIdGuid "A1B2C3D4-E5F6-7890-ABCD-EF1234567890"
  #define MyAppExeName "apitester.exe"
  #define MyBackendExeName "apitester-backend.exe"
  #define MyInstallerBaseName "Apitester-Setup-v"
#endif
; Data lives in {commonappdata}\<app name>, e.g. C:\ProgramData\Apitester Staging.
#define MyDataDirName MyAppName
#ifndef MyAppVersion
  #define MyAppVersion "0.5.0"
#endif
#define MyAppPublisher "Ridho Muhammad"
#define MyAppURL "https://apitester.app"

[Setup]
AppId={{{#MyAppIdGuid}}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppPublisher={#MyAppPublisher}
AppCopyright=Ridho Muhammad
AppPublisherURL={#MyAppURL}
DefaultDirName=C:\Program Files\{#MyAppName}
DefaultGroupName={#MyAppName}
OutputDir=installer
OutputBaseFilename={#MyInstallerBaseName}{#MyAppVersion}
Compression=lzma
SolidCompression=yes
UninstallDisplayIcon={app}\app.ico
SetupIconFile=build\favicon.ico
PrivilegesRequired=admin
CloseApplications=force
RestartApplications=no

[Languages]
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "Create a &desktop shortcut"; GroupDescription: "Additional shortcuts:"; Flags: checkedonce

[Files]
Source: "build\*"; DestDir: "{app}"; Flags: ignoreversion recursesubdirs createallsubdirs

[Dirs]
Name: "{commonappdata}\{#MyDataDirName}"; Permissions: users-modify
Name: "{commonappdata}\{#MyDataDirName}\data"; Permissions: users-modify
Name: "{commonappdata}\{#MyDataDirName}\logs"; Permissions: users-modify

[Icons]
Name: "{group}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"; WorkingDir: "{app}"
Name: "{commondesktop}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"; WorkingDir: "{app}"; Tasks: desktopicon

[Run]
; Grant Users Modify recursively so pre-existing LocalSystem-owned DB/logs from v0.2.x-v0.5.0 stay writable by user-owned child processes.
Filename: "{sys}\icacls.exe"; Parameters: """{commonappdata}\{#MyDataDirName}"" /grant *S-1-5-32-545:(OI)(CI)M /T /C"; StatusMsg: "Updating application data permissions..."; Flags: runhidden
Filename: "{app}\{#MyAppExeName}"; Description: "Launch {#MyAppName}"; Flags: postinstall nowait skipifsilent shellexec

[UninstallDelete]
; Written by WriteEnvironmentFile rather than [Files], so the uninstaller does not track it.
Type: files; Name: "{app}\.env.prod"

[UninstallRun]
Filename: "{sys}\taskkill.exe"; Parameters: "/F /IM {#MyBackendExeName} /T"; Flags: runhidden; RunOnceId: "KillBackendProcess"

[Code]
var
  UpgradeOptionsPage: TInputOptionWizardPage;
  RemoveDataOnUninstall: Boolean;

#ifndef Staging
// The Apitester-backend Windows service only ever existed for production (v0.2.x-v0.5.0).
// Staging must never stop or delete it, so these helpers are compiled into production only.
function IsBackendServiceInstalled: Boolean;
var
  ResultCode: Integer;
begin
  Result := Exec(ExpandConstant('{sys}\sc.exe'),
    'query Apitester-backend', '', SW_HIDE, ewWaitUntilTerminated, ResultCode) and
    (ResultCode = 0);
end;

function StopExistingBackendService: Boolean;
var
  ResultCode: Integer;
begin
  Result := True;
  if not IsBackendServiceInstalled then
    exit;

  if not Exec(ExpandConstant('{sys}\sc.exe'),
    'stop Apitester-backend', '', SW_HIDE, ewWaitUntilTerminated, ResultCode) then
  begin
    Result := False;
    exit;
  end;

  Result := (ResultCode = 0) or (ResultCode = 1062);
end;

function RemoveExistingBackendService: Boolean;
var
  I: Integer;
  ResultCode: Integer;
begin
  Result := True;
  if not IsBackendServiceInstalled then
    exit;

  if not Exec(ExpandConstant('{sys}\sc.exe'),
    'delete Apitester-backend', '', SW_HIDE, ewWaitUntilTerminated, ResultCode) or
    (ResultCode <> 0) then
  begin
    Result := False;
    exit;
  end;

  for I := 1 to 20 do
  begin
    if not IsBackendServiceInstalled then
      exit;
    Sleep(500);
  end;

  Result := not IsBackendServiceInstalled;
end;

#endif

procedure StopRunningBackendProcess;
var
  ResultCode: Integer;
begin
  Exec(ExpandConstant('{sys}\taskkill.exe'),
    '/F /IM {#MyBackendExeName} /T', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
end;

function WriteEnvironmentFile: Boolean;
var
  Content: String;
  DataRoot: String;
begin
  DataRoot := ExpandConstant('{commonappdata}\{#MyDataDirName}');
  Result := ForceDirectories(ExpandConstant('{app}')) and
    ForceDirectories(DataRoot + '\data') and
    ForceDirectories(DataRoot + '\logs');
  if not Result then
    exit;

  Content :=
    'LOG_LEVEL=debug' + #13#10 +
    'LOG_PATH=' + DataRoot + '\logs\debug.log' + #13#10 +
    'BOLT_DB_PATH=' + DataRoot + '\data\collection.db' + #13#10 +
    'DEBUG=true' + #13#10;
  Result := SaveStringToFile(ExpandConstant('{app}\.env.prod'), Content, False);
end;

procedure InitializeWizard;
begin
  UpgradeOptionsPage := CreateInputOptionPage(wpSelectTasks,
    'Upgrade options', 'Choose what happens to existing data',
    'Application files will be updated and any legacy backend service removed.',
    False, False);
  UpgradeOptionsPage.Add('Clear existing {#MyAppName} user data (saved data and logs)');
  UpgradeOptionsPage.Values[0] := False;
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  Result := '';

#ifndef Staging
  if not StopExistingBackendService then
  begin
    Result := 'Unable to stop the existing Apitester backend service.';
    exit;
  end;

  if not RemoveExistingBackendService then
  begin
    Result := 'Unable to remove the existing Apitester backend service.';
    exit;
  end;
#endif

  StopRunningBackendProcess;

  if UpgradeOptionsPage.Values[0] and
    DirExists(ExpandConstant('{commonappdata}\{#MyDataDirName}')) and
    not DelTree(ExpandConstant('{commonappdata}\{#MyDataDirName}'), True, True, True) then
  begin
    Result := 'Unable to clear the existing {#MyAppName} user data.';
    exit;
  end;

  if not WriteEnvironmentFile then
    Result := 'Unable to write the backend environment configuration.';
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usUninstall then
    RemoveDataOnUninstall := (SuppressibleMsgBox(
      'Remove all {#MyAppName} application data (logs and saved data)?',
      mbConfirmation, MB_YESNO, IDNO) = IDYES);

  if (CurUninstallStep = usPostUninstall) and RemoveDataOnUninstall then
    DelTree(ExpandConstant('{commonappdata}\{#MyDataDirName}'), True, True, True);
end;
