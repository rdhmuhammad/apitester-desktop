; Inno Setup Script for Apitester Desktop
; Compile with: ISCC.exe setup.iss

#define MyAppName "Apitester"
#ifndef MyAppVersion
  #define MyAppVersion "0.5.0"
#endif
#define MyAppPublisher "Ridho Muhammad"
#define MyAppURL "https://apitester.app"

[Setup]
AppId={{A1B2C3D4-E5F6-7890-ABCD-EF1234567890}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppPublisher={#MyAppPublisher}
AppCopyright=Ridho Muhammad
AppPublisherURL={#MyAppURL}
DefaultDirName=C:\Program Files\{#MyAppName}
DefaultGroupName={#MyAppName}
OutputDir=installer
OutputBaseFilename=Apitester-Setup-v{#MyAppVersion}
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
Name: "{commonappdata}\Apitester"; Permissions: users-modify
Name: "{commonappdata}\Apitester\data"; Permissions: users-modify
Name: "{commonappdata}\Apitester\logs"; Permissions: users-modify

[Icons]
Name: "{group}\{#MyAppName}"; Filename: "{app}\apitester.exe"; WorkingDir: "{app}"
Name: "{commondesktop}\{#MyAppName}"; Filename: "{app}\apitester.exe"; WorkingDir: "{app}"; Tasks: desktopicon

[Run]
; Grant Users Modify recursively so pre-existing LocalSystem-owned DB/logs from v0.2.x-v0.5.0 stay writable by user-owned child processes.
Filename: "{sys}\icacls.exe"; Parameters: """{commonappdata}\Apitester"" /grant *S-1-5-32-545:(OI)(CI)M /T /C"; StatusMsg: "Updating application data permissions..."; Flags: runhidden
Filename: "{app}\apitester.exe"; Description: "Launch {#MyAppName}"; Flags: postinstall nowait skipifsilent shellexec

[UninstallRun]
Filename: "{sys}\taskkill.exe"; Parameters: "/F /IM apitester-backend.exe /T"; Flags: runhidden; RunOnceId: "KillBackendProcess"

[Code]
var
  UpgradeOptionsPage: TInputOptionWizardPage;
  RemoveDataOnUninstall: Boolean;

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

procedure StopRunningBackendProcess;
var
  ResultCode: Integer;
begin
  Exec(ExpandConstant('{sys}\taskkill.exe'),
    '/F /IM apitester-backend.exe /T', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
end;

function WriteEnvironmentFile: Boolean;
var
  Content: String;
  DataRoot: String;
begin
  DataRoot := ExpandConstant('{commonappdata}\Apitester');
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
  UpgradeOptionsPage.Add('Clear existing Apitester user data (saved data and logs)');
  UpgradeOptionsPage.Values[0] := False;
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  Result := '';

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

  StopRunningBackendProcess;

  if UpgradeOptionsPage.Values[0] and
    DirExists(ExpandConstant('{commonappdata}\Apitester')) and
    not DelTree(ExpandConstant('{commonappdata}\Apitester'), True, True, True) then
  begin
    Result := 'Unable to clear the existing Apitester user data.';
    exit;
  end;

  if not WriteEnvironmentFile then
    Result := 'Unable to write the backend environment configuration.';
end;

procedure CurUninstallStepChanged(CurUninstallStep: TUninstallStep);
begin
  if CurUninstallStep = usUninstall then
    RemoveDataOnUninstall := (SuppressibleMsgBox(
      'Remove all Apitester application data (logs and saved data)?',
      mbConfirmation, MB_YESNO, IDNO) = IDYES);

  if (CurUninstallStep = usPostUninstall) and RemoveDataOnUninstall then
    DelTree(ExpandConstant('{commonappdata}\Apitester'), True, True, True);
end;
