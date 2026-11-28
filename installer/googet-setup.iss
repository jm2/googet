; Copyright 2026 Google Inc. All Rights Reserved.
; Licensed under the Apache License, Version 2.0 (the "License");
; you may not use this file except in compliance with the License.
; You may obtain a copy of the License at
;     http://www.apache.org/licenses/LICENSE-2.0
; Unless required by applicable law or agreed to in writing, software
; distributed under the License is distributed on an "AS IS" BASIS,
; WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
; See the License for the specific language governing permissions and
; limitations under the License.

; Inno Setup script for a GooGet bootstrap installer.
;
; The installer carries googet.exe and the googet package (.goo). On a machine
; without GooGet it runs
;   googet.exe -root <root> -noconfirm install <package>
; so GooGet installs itself the same way as on a GCE image: the package puts
; googet.exe and its licence notices in the root, and its install.ps1 sets
; GooGetRoot, PATH and the root ACL, and creates the repos folder and a
; commented googet.conf. If GooGet is already installed, nothing is changed;
; use "googet update" to upgrade it.
;
; The installer itself installs no files and registers no uninstaller.
; Remove GooGet with "googet remove googet".
;
; Build with Inno Setup 6.3 or later, for example:
;   ISCC /DAppVersion=3.5.0-rc1 /DFileVersion=3.5.0.0 /DArch=x64os
;        /DArchLabel=x64 /DPkgFile=googet.x86_64.3.5.0-rc1@0.goo
;        /DStageDir=C:\stage googet-setup.iss
; StageDir must contain googet.exe and PkgFile, built for the same
; architecture. Arch is x64os or arm64.

#if Ver < EncodeVer(6, 3, 0)
  #error Inno Setup 6.3 or later is required
#endif
#ifndef AppVersion
  #error Define AppVersion, for example /DAppVersion=3.5.0-rc1
#endif
#ifndef FileVersion
  #error Define FileVersion, for example /DFileVersion=3.5.0.0
#endif
#ifndef Arch
  #error Define Arch as x64os or arm64
#endif
#if Arch != "x64os" && Arch != "arm64"
  #error Arch must be x64os or arm64
#endif
#ifndef ArchLabel
  #error Define ArchLabel, for example /DArchLabel=x64
#endif
#ifndef PkgFile
  #error Define PkgFile, the file name of the googet package
#endif
#ifndef StageDir
  #error Define StageDir, the folder holding googet.exe and PkgFile
#endif

[Setup]
AppName=GooGet
AppVersion={#AppVersion}
AppVerName=GooGet {#AppVersion}
AppPublisherURL=https://github.com/google/googet
VersionInfoVersion={#FileVersion}
VersionInfoProductTextVersion={#AppVersion}
VersionInfoDescription=GooGet {#AppVersion} setup
ArchitecturesAllowed={#Arch}
ArchitecturesInstallIn64BitMode={#Arch}
PrivilegesRequired=admin
CreateAppDir=no
DisableProgramGroupPage=yes
Uninstallable=no
ChangesEnvironment=yes
SetupLogging=yes
WizardStyle=modern
Compression=lzma2
SolidCompression=yes
OutputBaseFilename=googet-{#AppVersion}-setup-{#ArchLabel}

[Files]
; Extracted to {tmp} by PrepareToInstall and run from there; {tmp} is
; deleted when Setup exits.
Source: "{#StageDir}\googet.exe"; DestDir: "{tmp}"; Flags: dontcopy
Source: "{#StageDir}\{#PkgFile}"; DestDir: "{tmp}"; Flags: dontcopy

[Code]
const
  EnvKey = 'SYSTEM\CurrentControlSet\Control\Session Manager\Environment';

var
  // Root of an existing GooGet install, or '' if GooGet isn't installed.
  ExistingRoot: String;

function DefaultRoot: String;
begin
  Result := ExpandConstant('{commonappdata}\GooGet');
end;

// FindExistingRoot returns the root of an existing GooGet install: the
// machine GooGetRoot if it holds googet.exe, else the default root if it
// does. It returns '' if neither does.
function FindExistingRoot: String;
var
  Root: String;
begin
  Result := '';
  if RegQueryStringValue(HKLM, EnvKey, 'GooGetRoot', Root) then begin
    Root := RemoveBackslashUnlessRoot(Trim(Root));
    if (Root <> '') and FileExists(AddBackslash(Root) + 'googet.exe') then begin
      Result := Root;
      Exit;
    end;
  end;
  if FileExists(AddBackslash(DefaultRoot) + 'googet.exe') then
    Result := DefaultRoot;
end;

function InitializeSetup: Boolean;
begin
  ExistingRoot := FindExistingRoot;
  if ExistingRoot <> '' then
    Log('GooGet is already installed in ' + ExistingRoot + '; nothing will be changed.')
  else
    Log('GooGet is not installed; it will be installed in ' + DefaultRoot + '.');
  Result := True;
end;

function UpdateReadyMemo(Space, NewLine, MemoUserInfoInfo, MemoDirInfo,
  MemoTypeInfo, MemoComponentsInfo, MemoGroupInfo, MemoTasksInfo: String): String;
begin
  if ExistingRoot <> '' then
    Result := 'GooGet is already installed in ' + ExistingRoot + '.' + NewLine +
      'Setup will not change it. Run "googet update" to upgrade it.'
  else
    Result := 'Setup will install GooGet {#AppVersion} in ' + DefaultRoot + '.';
end;

function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  Params: String;
  ResultCode: Integer;
begin
  Result := '';
  if ExistingRoot <> '' then
    Exit;
  ExtractTemporaryFile('googet.exe');
  ExtractTemporaryFile('{#PkgFile}');
  Params := '-root ' + AddQuotes(DefaultRoot) + ' -noconfirm install ' +
    AddQuotes(ExpandConstant('{tmp}\{#PkgFile}'));
  Log('Running googet.exe ' + Params);
  if not Exec(ExpandConstant('{tmp}\googet.exe'), Params, ExpandConstant('{tmp}'),
      SW_HIDE, ewWaitUntilTerminated, ResultCode) then
    Result := 'Could not run googet.exe: ' + SysErrorMessage(ResultCode)
  else if ResultCode <> 0 then
    Result := 'googet.exe failed to install the googet package (exit code ' +
      IntToStr(ResultCode) + '). See ' + AddBackslash(DefaultRoot) +
      'googet.log for details.';
  if Result <> '' then
    Log(Result);
end;

procedure CurPageChanged(CurPageID: Integer);
begin
  if (CurPageID = wpFinished) and (ExistingRoot <> '') then
    WizardForm.FinishedLabel.Caption := 'GooGet is already installed in ' +
      ExistingRoot + ', so Setup made no changes. Run "googet update" to upgrade it.';
end;
